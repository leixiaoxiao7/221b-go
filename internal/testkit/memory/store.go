package memory

import (
	"context"
	"sync"

	"github.com/leixiaoxiao7/221b-go/internal/biz/adler"
	"github.com/leixiaoxiao7/221b-go/internal/biz/casefeed"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/observation"
)

// Store is the in-memory database. One mutex guards every map.
type Store struct {
	mu sync.RWMutex

	cases     map[string]*model.Case
	openByKey map[string]string
	seen      map[string]model.CaseAck

	nodes    map[string]model.Node
	edges    map[string]model.Edge
	txnIndex map[string]string
	outIndex map[string][]string
	inIndex  map[string][]string
	members  map[string]map[string]struct{}
	nodeCase map[string]map[string]struct{}

	events  map[string][]model.Event
	nextSeq map[string]int64

	runs     map[string]*model.AgentRun
	caseRuns map[string]*model.AgentRun

	hub *Hub
}

type txKey struct{}

type tx struct {
	undo    []func()
	pending []model.Event
}

// NewStore returns an empty store.
func NewStore() *Store {
	return &Store{
		cases:     map[string]*model.Case{},
		openByKey: map[string]string{},
		seen:      map[string]model.CaseAck{},
		nodes:     map[string]model.Node{},
		edges:     map[string]model.Edge{},
		txnIndex:  map[string]string{},
		outIndex:  map[string][]string{},
		inIndex:   map[string][]string{},
		members:   map[string]map[string]struct{}{},
		nodeCase:  map[string]map[string]struct{}{},
		events:    map[string][]model.Event{},
		nextSeq:   map[string]int64{},
		runs:      map[string]*model.AgentRun{},
		caseRuns:  map[string]*model.AgentRun{},
		hub:       NewHub(),
	}
}

// Hub returns the publish bus.
func (s *Store) Hub() *Hub { return s.hub }

func txFrom(ctx context.Context) *tx {
	t, _ := ctx.Value(txKey{}).(*tx)
	return t
}

func (s *Store) lock(ctx context.Context, write bool) func() {
	if txFrom(ctx) != nil {
		return func() {}
	}
	if write {
		s.mu.Lock()
		return s.mu.Unlock
	}
	s.mu.RLock()
	return s.mu.RUnlock
}

func caseKey(tenant, id string) string      { return tenant + "\x00" + id }
func openKey(tenant, caseKey string) string { return tenant + "\x00" + caseKey }
func seenKey(tenant, source, id string) string {
	return tenant + "\x00" + source + "\x00" + id
}
func nodeKey(tenant, id string) string { return tenant + "\x00" + id }
func edgeKey(tenant, id string) string { return tenant + "\x00" + id }
func eventKey(tenant, caseID string) string {
	return tenant + "\x00" + caseID
}

func (s *Store) pushUndo(ctx context.Context, fn func()) {
	if t := txFrom(ctx); t != nil {
		t.undo = append(t.undo, fn)
	}
}

var (
	_ adler.TxManager       = (*Store)(nil)
	_ adler.CaseRepo        = (*Store)(nil)
	_ adler.AlertSeenRepo   = (*Seen)(nil)
	_ casefeed.EventStore   = (*Store)(nil)
	_ casefeed.Hub          = (*Hub)(nil)
	_ observation.GraphRepo = (*Store)(nil)
)
