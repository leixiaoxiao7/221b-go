package main

import (
	"flag"
	"log/slog"
	"os"

	"github.com/leixiaoxiao7/221b-go/internal/biz/adler"
	"github.com/leixiaoxiao7/221b-go/internal/biz/casefeed"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/observation"
	"github.com/leixiaoxiao7/221b-go/internal/biz/radix"
	"github.com/leixiaoxiao7/221b-go/internal/conf"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/data/memory"
	"github.com/leixiaoxiao7/221b-go/internal/server"
	"github.com/leixiaoxiao7/221b-go/internal/service"

	"github.com/go-kratos/kratos/contrib/otel/v3/tracing"
	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/log"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/go-kratos/kratos/v3/transport/grpc"
	"github.com/go-kratos/kratos/v3/transport/http"

	_ "go.uber.org/automaxprocs"
)

// go build -ldflags "-X main.Version=x.y.z"
var (
	// Name is the name of the compiled software.
	Name string
	// Version is the version of the compiled software.
	Version string
	// flagconf is the config flag.
	flagconf string

	id, _ = os.Hostname()
)

func init() {
	flag.StringVar(&flagconf, "conf", "../../configs", "config path, eg: -conf config.yaml")
}

func newApp(logger *slog.Logger, servers ...transport.Server) *kratos.App {
	kratosLogger := log.NewLogger(logger)
	return kratos.New(
		kratos.ID(id),
		kratos.Name(Name),
		kratos.Version(Version),
		kratos.Metadata(map[string]string{}),
		kratos.Logger(kratosLogger),
		kratos.Server(servers...),
	)
}

func newServers(logger *slog.Logger, bc *conf.Bootstrap) (*grpc.Server, *http.Server) {
	gs, hs, _ := newStack(logger, bc)
	return gs, hs
}

func newStack(logger *slog.Logger, bc *conf.Bootstrap) (*grpc.Server, *http.Server, *adler.Usecase) {
	st := memory.NewStore()
	clock := model.SystemClock{}
	ids := model.UUIDGen{}
	obs := observation.New(st, st, st, st, clock)
	rad := radix.New(data.LoadRadixFixture(), st, st, st, clock, ids)
	adl := adler.New(st, st, st, st.Alerts(), st, obs, clock, ids)
	verifier := casefeed.NewAuditVerifier(st)
	svc := service.NewInvestigationService(adl, obs, rad, verifier)
	secret, audience := "", ""
	if bc != nil && bc.Auth != nil {
		secret = bc.Auth.DevSecret
		audience = bc.Auth.UserAudience
	}
	var serverConf *conf.Server
	if bc != nil {
		serverConf = bc.Server
	}
	return server.NewGRPCServer(logger, serverConf, secret, audience, svc), server.NewHTTPServer(logger, serverConf, secret, audience, svc), adl
}

func main() {
	flag.Parse()

	// Determine log level from config or env
	logLevel := slog.LevelInfo
	if envLevel := os.Getenv("LOG_LEVEL"); envLevel != "" {
		switch envLevel {
		case "debug":
			logLevel = slog.LevelDebug
		case "info":
			logLevel = slog.LevelInfo
		case "warn":
			logLevel = slog.LevelWarn
		case "error":
			logLevel = slog.LevelError
		}
	}

	// Determine log format from config or env (default to JSON)
	logFormat := os.Getenv("LOG_FORMAT")
	if logFormat == "" {
		logFormat = "json"
	}

	// Create slog handler based on format
	var handler slog.Handler
	handlerOpts := &slog.HandlerOptions{
		AddSource: true,
		Level:     logLevel,
	}

	if logFormat == "text" {
		handler = slog.NewTextHandler(os.Stdout, handlerOpts)
	} else {
		handler = slog.NewJSONHandler(os.Stdout, handlerOpts)
	}

	// Create base slog logger
	baseLogger := slog.New(handler).With(
		slog.String("service.id", id),
		slog.String("service.name", Name),
		slog.String("service.version", Version),
	)

	// Create Kratos logger wrapper for framework logging
	kratosLogger := log.NewLogger(handler, log.WithExtractor(tracing.TraceAttrs)).With(
		slog.String("service.id", id),
		slog.String("service.name", Name),
		slog.String("service.version", Version),
	)
	log.SetDefault(kratosLogger)

	bc, cleanup, err := conf.Load(flagconf)
	if err != nil {
		panic(err)
	}
	defer cleanup()

	// Override log level from config if present
	if bc != nil && bc.Log != nil && bc.Log.Level != "" {
		switch bc.Log.Level {
		case "debug":
			logLevel = slog.LevelDebug
		case "info":
			logLevel = slog.LevelInfo
		case "warn":
			logLevel = slog.LevelWarn
		case "error":
			logLevel = slog.LevelError
		}
		// Recreate logger with config level
		handlerOpts.Level = logLevel
		if bc.Log.Format == "text" {
			handler = slog.NewTextHandler(os.Stdout, handlerOpts)
		} else {
			handler = slog.NewJSONHandler(os.Stdout, handlerOpts)
		}
		baseLogger = slog.New(handler).With(
			slog.String("service.id", id),
			slog.String("service.name", Name),
			slog.String("service.version", Version),
		)
	}

	baseLogger.Info("starting service",
		slog.String("log_level", logLevel.String()),
		slog.String("log_format", logFormat),
	)

	gs, hs, adl := newStack(baseLogger, bc)
	servers := []transport.Server{gs, hs}
	if bc != nil && bc.Kafka != nil && bc.Kafka.GetEnabled() {
		ing, err := server.NewIngest(server.IngestConfig{
			Brokers:    bc.Kafka.GetBrokers(),
			Group:      bc.Kafka.GetGroup(),
			AlertTopic: bc.Kafka.GetAlertTopic(),
			DLQTopic:   bc.Kafka.GetDlqTopic(),
			MaxRetries: int(bc.Kafka.GetMaxRetries()),
		}, adl)
		if err != nil {
			panic(err)
		}
		servers = append(servers, ing)
	}
	app := newApp(baseLogger, servers...)
	if err := app.Run(); err != nil {
		panic(err)
	}
}
