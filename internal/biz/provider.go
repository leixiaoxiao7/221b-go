package biz

import (
	"context"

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

// caseReader is the intersection observation.New needs: per-tenant Get plus
// cross-tenant FindByID. Neither adler.CaseRepo nor adler.CaseFinder alone
// satisfies it; the concrete repos do.
type caseReader interface {
	Get(ctx context.Context, tenant, caseID string) (*model.Case, error)
	FindByID(ctx context.Context, caseID string) (*model.Case, error)
}

// subjectGraph is the intersection observation.New needs: the graph repo
// plus cross-case Subjects listing. The concrete repos satisfy it.
type subjectGraph interface {
	observation.GraphRepo
	Subjects(ctx context.Context, tenant string) ([]model.Node, error)
}

// ProvideObservationUsecase provides the observation usecase.
func ProvideObservationUsecase(
	tx adler.TxManager, // reuse adler.TxManager interface
	cases caseReader,
	graph subjectGraph,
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

// radixCaseFinder is the intersection radix.New needs: cross-tenant
// FindByID plus versioned Save. The concrete case repos satisfy it.
type radixCaseFinder interface {
	FindByID(ctx context.Context, caseID string) (*model.Case, error)
	Save(ctx context.Context, c *model.Case, expectedVersion int64) error
}

// ProvideRadixUsecase provides the radix usecase.
func ProvideRadixUsecase(
	src radix.Source,
	tx adler.TxManager, // reuse adler.TxManager
	cases radixCaseFinder,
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
