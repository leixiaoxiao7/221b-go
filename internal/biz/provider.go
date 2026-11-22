package biz

import (
	"github.com/google/wire"

	"github.com/leixiaoxiao7/221b-go/internal/biz/adler"
	"github.com/leixiaoxiao7/221b-go/internal/biz/casefeed"
	"github.com/leixiaoxiao7/221b-go/internal/biz/copilot"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/observation"
	"github.com/leixiaoxiao7/221b-go/internal/biz/radix"
)

// ProviderSet is the Wire provider set for business logic layer.
var ProviderSet = wire.NewSet(
	ProvideAdlerUsecase,
	ProvideObservationUsecase,
	ProvideCopilot,
	ProvideRadixUsecase,
	ProvideClock,
	ProvideIDGen,
)

// ProvideAdlerUsecase provides the adler usecase.
func ProvideAdlerUsecase(
	tx adler.TxManager,
	cases adler.CaseRepo,
	finder adler.CaseFinder,
	seen adler.AlertSeenRepo,
	feed casefeed.EventStore,
	obs *observation.Usecase, // observation.Usecase implements Projector
	clock model.Clock,
	idGen model.IDGen,
) *adler.Usecase {
	// observation.Usecase.Project implements adler.Projector interface
	projector := adler.Projector(obs)
	return adler.New(tx, cases, finder, seen, feed, projector, clock, idGen)
}

// ProvideObservationUsecase provides the observation usecase.
func ProvideObservationUsecase(
	tx adler.TxManager, // reuse adler.TxManager interface
	cases adler.CaseFinder, // reuse adler.CaseFinder interface
	graph observation.GraphRepo,
	feed casefeed.EventStore,
	clock model.Clock,
) *observation.Usecase {
	return observation.New(tx, cases, graph, feed, clock)
}

// ProvideCopilot provides the copilot usecase.
func ProvideCopilot(
	caseRepo copilot.CaseRepo,
	runRepo copilot.RunRepo,
	runner copilot.AgentRunner,
	eventStore copilot.EventStore,
	txm copilot.TxManager,
	clock model.Clock,
	idgen model.IDGen,
	issueToken copilot.TokenIssuer,
) *copilot.Copilot {
	return copilot.NewCopilot(caseRepo, runRepo, runner, eventStore, txm, clock, idgen, issueToken)
}

// ProvideRadixUsecase provides the radix usecase.
func ProvideRadixUsecase(
	src radix.Source,
	tx adler.TxManager, // reuse adler.TxManager
	cases adler.CaseFinder, // reuse adler.CaseFinder
	feed casefeed.EventStore,
	clock model.Clock,
	idGen model.IDGen,
) *radix.Usecase {
	return radix.New(src, tx, cases, feed, clock, idGen)
}

// ProvideClock provides the system clock.
func ProvideClock() model.Clock {
	return model.SystemClock{}
}

// ProvideIDGen provides the ID generator.
func ProvideIDGen() model.IDGen {
	return model.UUIDGen{}
}
