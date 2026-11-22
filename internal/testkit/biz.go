package testkit

import (
	"path/filepath"
	"testing"

	"github.com/leixiaoxiao7/221b-go/internal/biz/adler"
	"github.com/leixiaoxiao7/221b-go/internal/biz/casefeed"
	"github.com/leixiaoxiao7/221b-go/internal/biz/copilot"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/observation"
	"github.com/leixiaoxiao7/221b-go/internal/biz/radix"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/testkit/memory"
)

// Biz is an in-memory stack with no network.
type Biz struct {
	Store     *memory.Store
	TxManager adler.TxManager
	CaseRepo  adler.CaseRepo
	Cases     adler.CaseRepo // alias for backward compat
	Graph     observation.GraphRepo
	Events    copilot.EventStore
	Runs      copilot.RunRepo
	Adler     *adler.Usecase
	Obs       *observation.Usecase
	Radix     *radix.Usecase
	Gate      *copilot.Gate
	Feed      *casefeed.AuditVerifier
	IDs       *SeqIDGen
	Clock     model.Clock
	Sc        *Scenario
}

type bizOpts struct{ fail int }

// Option configures NewBiz.
type Option func(*bizOpts)

// WithFailingProjector makes the first n projections fail after the case commits.
func WithFailingProjector(n int) Option {
	return func(o *bizOpts) { o.fail = n }
}

// NewBiz assembles memory usecases around the mule scenario clock.
func NewBiz(t *testing.T, opts ...Option) *Biz {
	t.Helper()
	var cfg bizOpts
	for _, opt := range opts {
		opt(&cfg)
	}
	sc := LoadScenario(t)
	clock := FixedClock(sc.Now.UTC())
	ids := NewSeqIDGen()
	st := memory.NewStore()

	// Repos
	cases := memory.NewCaseRepo(st)
	graph := memory.NewGraphRepo(st)
	events := memory.NewEventStore(st)
	runs := memory.NewRunRepo(st)

	obs := observation.New(st, st, st, st, clock)
	var proj adler.Projector = obs
	if cfg.fail > 0 {
		proj = &FailingProjector{FailTimes: cfg.fail, Next: obs}
	}
	fx, err := data.LoadFixture(filepath.Join(repoRoot(t), "testdata", "scenario_mule.json"))
	if err != nil {
		t.Fatal(err)
	}
	rad := radix.New(fx, st, st, st, clock, ids)
	adl := adler.New(st, st, st, st.Alerts(), st, proj, clock, ids)

	// Copilot components
	gate := copilot.NewGate(cases, graph, events, st, clock)
	verifier := casefeed.NewAuditVerifier(events)

	return &Biz{
		Store:     st,
		TxManager: st,
		CaseRepo:  cases,
		Cases:     cases,
		Graph:     graph,
		Events:    events,
		Runs:      runs,
		Adler:     adl,
		Obs:       obs,
		Radix:     rad,
		Gate:      gate,
		Feed:      verifier,
		IDs:       ids,
		Clock:     clock,
		Sc:        sc,
	}
}
