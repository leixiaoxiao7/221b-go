package testkit

import (
	"path/filepath"
	"testing"

	"github.com/yourname/b221/internal/biz/adler"
	"github.com/yourname/b221/internal/biz/model"
	"github.com/yourname/b221/internal/biz/observation"
	"github.com/yourname/b221/internal/biz/radix"
	"github.com/yourname/b221/internal/data"
	"github.com/yourname/b221/internal/data/memory"
)

// Biz is an in-memory stack with no network.
type Biz struct {
	Store *memory.Store
	Adler *adler.Usecase
	Obs   *observation.Usecase
	Radix *radix.Usecase
	IDs   *SeqIDGen
	Clock model.Clock
	Sc    *Scenario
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
	return &Biz{Store: st, Adler: adl, Obs: obs, Radix: rad, IDs: ids, Clock: clock, Sc: sc}
}
