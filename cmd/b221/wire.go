//go:build wireinject
// +build wireinject

package main

import (
	"log/slog"

	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"

	"github.com/leixiaoxiao7/221b-go/internal/biz/adler"
	"github.com/leixiaoxiao7/221b-go/internal/biz/casefeed"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/observation"
	"github.com/leixiaoxiao7/221b-go/internal/biz/radix"
	"github.com/leixiaoxiao7/221b-go/internal/conf"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/data/repo"
	"github.com/leixiaoxiao7/221b-go/internal/server"
	"github.com/leixiaoxiao7/221b-go/internal/service"
)

// wireApp creates the application with all dependencies injected.
func wireApp(*conf.Bootstrap, *slog.Logger) (*kratos.App, func(), error) {
	wire.Build(
		// Data layer
		provideDataConfig,
		data.ProviderSet,
		repo.ProviderSet,

		// Biz layer - inline to avoid import cycle
		provideClock,
		provideIDGen,
		provideAdlerUsecase,
		provideObservationUsecase,
		provideRadixUsecase,
		provideAuditVerifier,

		// Service layer
		service.ProviderSet,

		// Server layer
		server.ProviderSet,

		// App
		newApp,
	)
	return nil, nil, nil
}

// provideDataConfig extracts data config from bootstrap.
func provideDataConfig(bc *conf.Bootstrap) *data.Config {
	if bc == nil || bc.Data == nil || bc.Data.Database == nil {
		// Return default config from env
		cfg := data.ConfigFromEnv()
		app := cfg.AppConfig()
		return &app
	}

	return &data.Config{
		Host:            bc.Data.Database.Host,
		Port:            int(bc.Data.Database.Port),
		Database:        bc.Data.Database.Database,
		Username:        bc.Data.Database.Username,
		Password:        bc.Data.Database.Password,
		MaxOpenConns:    int(bc.Data.Database.MaxOpenConns),
		MaxIdleConns:    int(bc.Data.Database.MaxIdleConns),
		ConnMaxLifetime: bc.Data.Database.ConnMaxLifetime.AsDuration(),
	}
}

// Biz layer providers
func provideClock() model.Clock {
	return model.SystemClock{}
}

func provideIDGen() model.IDGen {
	return model.UUIDGen{}
}

func provideAdlerUsecase(
	tx adler.TxManager,
	cases adler.CaseRepo,
	finder adler.CaseFinder,
	seen adler.AlertSeenRepo,
	feed casefeed.EventStore,
	obs *observation.Usecase,
	clock model.Clock,
	idGen model.IDGen,
) *adler.Usecase {
	projector := adler.Projector(obs)
	return adler.New(tx, cases, finder, seen, feed, projector, clock, idGen)
}

func provideObservationUsecase(
	tx adler.TxManager,
	cases adler.CaseFinder,
	graph observation.GraphRepo,
	feed casefeed.EventStore,
	clock model.Clock,
) *observation.Usecase {
	return observation.New(tx, cases, graph, feed, clock)
}

func provideRadixUsecase(
	src radix.Source,
	tx adler.TxManager,
	cases adler.CaseFinder,
	feed casefeed.EventStore,
	clock model.Clock,
	idGen model.IDGen,
) *radix.Usecase {
	return radix.New(src, tx, cases, feed, clock, idGen)
}

func provideAuditVerifier(events casefeed.EventStore) *casefeed.AuditVerifier {
	return casefeed.NewAuditVerifier(events)
}
