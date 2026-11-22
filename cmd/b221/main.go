package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/phase1"
	"github.com/leixiaoxiao7/221b-go/internal/conf"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/data/postgres"
	"github.com/leixiaoxiao7/221b-go/internal/data/repo"
	"github.com/leixiaoxiao7/221b-go/internal/authn"
	"github.com/leixiaoxiao7/221b-go/internal/server"
	"github.com/leixiaoxiao7/221b-go/internal/server/kafka"
	"github.com/leixiaoxiao7/221b-go/internal/service"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/go-kratos/kratos/v3/transport/grpc"
	"github.com/go-kratos/kratos/v3/transport/http"
)

var (
	Name     string
	Version  string
	flagconf string
	id, _    = os.Hostname()
)

func init() {
	flag.StringVar(&flagconf, "conf", defaultConfPath(), "config path, eg: -conf ./configs")
}

// defaultConfPath finds configs when the process is started from the module root
// (`go run ./cmd/b221`) and when it is started from cmd/b221.
func defaultConfPath() string {
	for _, p := range []string{"configs", "../../configs"} {
		info, err := os.Stat(p)
		if err == nil && info.IsDir() {
			return p
		}
	}
	return "configs"
}

func newApp(logger *slog.Logger, servers ...transport.Server) *kratos.App {
	return kratos.New(
		kratos.ID(id),
		kratos.Name(Name),
		kratos.Version(Version),
		kratos.Logger(logger),
		kratos.Server(servers...),
	)
}

// newServers starts health endpoints without a database so TestHealthz stays local.
func newServers(logger *slog.Logger, bc *conf.Bootstrap) (*grpc.Server, *http.Server) {
	secret, audience := authFrom(bc)
	var serverConf *conf.Server
	if bc != nil {
		serverConf = bc.Server
	}
	svc := service.NewInvestigationService(nil, nil, nil, nil)
	return server.NewGRPCServer(logger, serverConf, secret, audience, svc),
		server.NewHTTPServer(logger, serverConf, secret, audience, svc)
}

func authFrom(bc *conf.Bootstrap) (string, string) {
	if bc == nil || bc.Auth == nil {
		return "", ""
	}
	return bc.Auth.DevSecret, bc.Auth.UserAudience
}

func main() {
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	bc, cleanup, err := conf.Load(flagconf)
	if err != nil {
		logger.Error("load config", "err", err)
		os.Exit(1)
	}
	defer cleanup()

	cfg := data.ConfigFromEnv()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := data.EnsureAppRole(ctx, cfg); err != nil {
		logger.Error("prepare postgres role", "err", err)
		os.Exit(1)
	}
	appCfg := cfg.AppConfig()
	d, closeDB, err := data.NewData(&appCfg, logger)
	if err != nil {
		logger.Error("connect postgres", "err", err, "database", appCfg.Database, "user", appCfg.Username)
		os.Exit(1)
	}
	defer closeDB()

	txMgr := postgres.NewTxManager(d.DB())
	cases := repo.NewCaseRepo(d, txMgr)
	svc := service.NewPostgresInvestigationService(cases)
	secret, audience := authFrom(bc)
	gs := server.NewGRPCServer(logger, bc.Server, secret, audience, svc)
	hs := server.NewHTTPServer(logger, bc.Server, secret, audience, svc)
	logger.Info("postgres case store ready", "database", appCfg.Database, "user", appCfg.Username)

	// Phase 1: Kafka ingester
	var kafkaIngest *kafka.Consumer
	var publisher phase1.Publisher = phase1.NoopPublisher{}
	var rabbitWorker *phase1.Worker

	// Phase 2: RabbitMQ publisher (integrated with Phase 1 Kafka ingester)
	rabbitURL := os.Getenv("B221_RABBIT_URL")
	if rabbitURL == "" {
		rabbitURL = "amqp://guest:guest@127.0.0.1:5672/"
	}
	rabbitEnabled := os.Getenv("B221_RABBIT_ENABLED") == "1"

	if rabbitEnabled {
		rabbitPub, err := phase1.NewRabbitPublisher(rabbitURL, "investigation.start")
		if err != nil {
			logger.Warn("failed to connect to RabbitMQ, using noop publisher", "err", err, "url", rabbitURL)
		} else {
			publisher = rabbitPub
			defer rabbitPub.Close()
			logger.Info("rabbitmq publisher connected", "queue", "investigation.start")

			// Start RabbitMQ worker
			secret, _ := authFrom(bc)
			issuer := authn.NewDelegationTokenIssuer(secret)
			msgHandler := phase1.NewMessageHandler(d, cases, txMgr, issuer, logger)
			rabbitWorker, err = phase1.NewWorker(rabbitURL, "investigation.start", msgHandler, logger)
			if err != nil {
				logger.Error("create rabbitmq worker", "err", err)
				os.Exit(1)
			}
			defer rabbitWorker.Stop()

			// Start worker in background
			go func() {
				if err := rabbitWorker.Start(context.Background()); err != nil {
					logger.Error("rabbitmq worker stopped", "err", err)
				}
			}()
			logger.Info("rabbitmq worker started", "queue", "investigation.start")
		}
	}

	if bc.Kafka != nil && bc.Kafka.Enabled {
		redisCfg := data.RedisConfig{
			Addr:     "127.0.0.1:6379",
			Password: "",
			DB:       0,
		}
		redisClient, err := data.NewRedisClient(redisCfg)
		if err != nil {
			logger.Error("connect redis", "err", err)
			os.Exit(1)
		}
		defer redisClient.Close()

		graph := phase1.NewPgGraphProjector(d, txMgr)
		ingester := phase1.NewIngester(d, txMgr, cases, redisClient, graph, publisher, model.UUIDGen{}, model.SystemClock{})

		kafkaIngest, err = kafka.NewConsumer(kafka.Config{
			Brokers:    bc.Kafka.Brokers,
			Group:      bc.Kafka.Group,
			AlertTopic: bc.Kafka.AlertTopic,
			DLQTopic:   bc.Kafka.DlqTopic,
			MaxRetries: int(bc.Kafka.MaxRetries),
		}, ingester)
		if err != nil {
			logger.Error("create kafka ingest", "err", err)
			os.Exit(1)
		}
		logger.Info("kafka ingest enabled", "brokers", bc.Kafka.Brokers, "group", bc.Kafka.Group)
	}

	servers := []transport.Server{gs, hs}
	if kafkaIngest != nil {
		servers = append(servers, kafkaIngest)
	}

	if err := newApp(logger, servers...).Run(); err != nil {
		logger.Error("server exit", "err", err)
		os.Exit(1)
	}
}
