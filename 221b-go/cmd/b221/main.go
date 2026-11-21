package main

import (
	"flag"
	"log/slog"
	"os"

	"github.com/yourname/b221/internal/biz/adler"
	"github.com/yourname/b221/internal/biz/model"
	"github.com/yourname/b221/internal/biz/observation"
	"github.com/yourname/b221/internal/biz/radix"
	"github.com/yourname/b221/internal/conf"
	"github.com/yourname/b221/internal/data"
	"github.com/yourname/b221/internal/data/memory"
	"github.com/yourname/b221/internal/server"
	"github.com/yourname/b221/internal/service"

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
	return kratos.New(
		kratos.ID(id),
		kratos.Name(Name),
		kratos.Version(Version),
		kratos.Metadata(map[string]string{}),
		kratos.Logger(logger),
		kratos.Server(servers...),
	)
}

func newServers(bc *conf.Bootstrap) (*grpc.Server, *http.Server) {
	gs, hs, _ := newStack(bc)
	return gs, hs
}

func newStack(bc *conf.Bootstrap) (*grpc.Server, *http.Server, *adler.Usecase) {
	st := memory.NewStore()
	clock := model.SystemClock{}
	ids := model.UUIDGen{}
	obs := observation.New(st, st, st, st, clock)
	rad := radix.New(data.LoadRadixFixture(), st, st, st, clock, ids)
	adl := adler.New(st, st, st, st.Alerts(), st, obs, clock, ids)
	svc := service.NewInvestigationService(adl, obs, rad)
	secret, audience := "", ""
	if bc != nil && bc.Auth != nil {
		secret = bc.Auth.DevSecret
		audience = bc.Auth.UserAudience
	}
	var serverConf *conf.Server
	if bc != nil {
		serverConf = bc.Server
	}
	return server.NewGRPCServer(serverConf, secret, audience, svc), server.NewHTTPServer(serverConf, secret, audience, svc), adl
}

func main() {
	flag.Parse()
	logger := log.NewLogger(
		slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			AddSource: true,
			Level:     slog.LevelInfo,
		}),
		log.WithExtractor(tracing.TraceAttrs),
	).With(
		slog.String("service.id", id),
		slog.String("service.name", Name),
		slog.String("service.version", Version),
	)
	log.SetDefault(logger)

	bc, cleanup, err := conf.Load(flagconf)
	if err != nil {
		panic(err)
	}
	defer cleanup()

	gs, hs, adl := newStack(bc)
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
	app := newApp(logger, servers...)
	if err := app.Run(); err != nil {
		panic(err)
	}
}
