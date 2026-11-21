package testkit

import (
	"context"
	"errors"
	"sync"

	"github.com/leixiaoxiao7/221b-go/internal/biz/adler"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

// Handler opens or appends one alert. The method set matches server.AlertHandler.
type Handler interface {
	OpenOrAppend(ctx context.Context, a model.Alert) (model.CaseAck, error)
}

// FailingProjector fails the first FailTimes calls, then delegates.
type FailingProjector struct {
	FailTimes int
	Next      adler.Projector

	mu sync.Mutex
	n  int
}

// Project implements adler.Projector.
func (f *FailingProjector) Project(ctx context.Context, a model.Alert, caseID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.n < f.FailTimes {
		f.n++
		return errProject
	}
	if f.Next == nil {
		return nil
	}
	return f.Next.Project(ctx, a, caseID)
}

type projectError string

func (e projectError) Error() string { return string(e) }

const errProject projectError = "project failed"

// FlakyHandler fails the first FailTimes calls, then delegates.
type FlakyHandler struct {
	FailTimes int
	Next      Handler

	mu    sync.Mutex
	calls int
}

// Calls is how many times OpenOrAppend has been entered.
func (f *FlakyHandler) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// OpenOrAppend implements Handler.
func (f *FlakyHandler) OpenOrAppend(ctx context.Context, a model.Alert) (model.CaseAck, error) {
	f.mu.Lock()
	f.calls++
	n := f.calls
	failN := f.FailTimes
	next := f.Next
	f.mu.Unlock()
	if n <= failN {
		return model.CaseAck{}, errors.New("flaky")
	}
	if next == nil {
		return model.CaseAck{CaseID: "case-1", Outcome: "created"}, nil
	}
	return next.OpenOrAppend(ctx, a)
}

// ConcurrencyProbe records per-key order and in-flight counts around Next.
type ConcurrencyProbe struct {
	Next Handler

	mu       sync.Mutex
	order    map[string][]string
	inflight map[string]int
	max      map[string]int
	global   int
	peak     int
}

func (p *ConcurrencyProbe) key(a model.Alert) string {
	return a.TenantID + ":" + a.CaseKey
}

// OpenOrAppend implements Handler.
func (p *ConcurrencyProbe) OpenOrAppend(ctx context.Context, a model.Alert) (model.CaseAck, error) {
	key := p.key(a)
	p.mu.Lock()
	if p.order == nil {
		p.order = map[string][]string{}
		p.inflight = map[string]int{}
		p.max = map[string]int{}
	}
	p.order[key] = append(p.order[key], a.AlertID)
	p.inflight[key]++
	if p.inflight[key] > p.max[key] {
		p.max[key] = p.inflight[key]
	}
	p.global++
	if p.global > p.peak {
		p.peak = p.global
	}
	next := p.Next
	p.mu.Unlock()

	var ack model.CaseAck
	var err error
	if next != nil {
		ack, err = next.OpenOrAppend(ctx, a)
	} else {
		ack = model.CaseAck{CaseID: "case-1", Outcome: "created"}
	}

	p.mu.Lock()
	p.inflight[key]--
	p.global--
	p.mu.Unlock()
	return ack, err
}

// Order returns the alert ids seen for key, in start order.
func (p *ConcurrencyProbe) Order(key string) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.order[key]...)
}

// MaxInFlight is the highest concurrent calls for key.
func (p *ConcurrencyProbe) MaxInFlight(key string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.max[key]
}

// Peak is the highest concurrent calls across keys.
func (p *ConcurrencyProbe) Peak() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.peak
}

// Count is the number of calls started.
func (p *ConcurrencyProbe) Count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, ids := range p.order {
		n += len(ids)
	}
	return n
}
