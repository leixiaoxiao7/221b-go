package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/conf"
	"github.com/leixiaoxiao7/221b-go/internal/data"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/transport"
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

func main() {
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	bc, cleanup, err := conf.Load(flagconf)
	if err != nil {
		logger.Error("load config", "err", err)
		os.Exit(1)
	}
	defer cleanup()

	// Ensure database role exists
	cfg := data.ConfigFromEnv()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := data.EnsureAppRole(ctx, cfg); err != nil {
		logger.Error("prepare postgres role", "err", err)
		os.Exit(1)
	}

	// Wire all dependencies
	app, appCleanup, err := wireAppManual(bc, logger)
	if err != nil {
		logger.Error("wire app", "err", err)
		os.Exit(1)
	}
	defer appCleanup()

	// Run application
	if err := app.Run(); err != nil {
		logger.Error("server exit", "err", err)
		os.Exit(1)
	}
}
