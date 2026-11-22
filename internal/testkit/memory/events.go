package memory

import (
	"context"

	"github.com/leixiaoxiao7/221b-go/internal/biz/casefeed"
	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

// Append assigns the next per-case sequence, hashes the event, and buffers it until commit.
func (s *Store) Append(ctx context.Context, ev *model.Event) error {
	if ev == nil || ev.CaseID == "" || ev.TenantID == "" || ev.Type == "" {
		return errs.InvalidArgument("event")
	}
	if txFrom(ctx) == nil {
		return errs.Internal()
	}
	key := eventKey(ev.TenantID, ev.CaseID)
	s.nextSeq[key]++
	ev.Seq = s.nextSeq[key]
	ev.At = ev.At.UTC()
	if n := len(s.events[key]); n > 0 {
		ev.PrevHash = append([]byte(nil), s.events[key][n-1].Hash...)
	} else {
		ev.PrevHash = nil
	}
	sum, err := casefeed.ComputeHash(ev)
	if err != nil {
		s.nextSeq[key]--
		return err
	}
	ev.Hash = sum
	stored := cloneEvent(*ev)
	s.events[key] = append(s.events[key], stored)
	seq := ev.Seq
	s.pushUndo(ctx, func() {
		evs := s.events[key]
		if len(evs) > 0 && evs[len(evs)-1].Seq == seq {
			s.events[key] = evs[:len(evs)-1]
		}
		if s.nextSeq[key] == seq {
			s.nextSeq[key]--
		}
	})
	if t := txFrom(ctx); t != nil {
		t.pending = append(t.pending, stored)
	}
	return nil
}

// ListAfter returns events with Seq greater than afterSeq.
func (s *Store) ListAfter(ctx context.Context, tenant, caseID string, afterSeq int64, limit int) ([]model.Event, error) {
	unlock := s.lock(ctx, false)
	defer unlock()
	var out []model.Event
	for _, ev := range s.events[eventKey(tenant, caseID)] {
		if ev.Seq <= afterSeq {
			continue
		}
		out = append(out, cloneEvent(ev))
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

// ListAll returns every persisted event for the case, in sequence order.
func (s *Store) ListAll(ctx context.Context, tenant, caseID string) ([]model.Event, error) {
	return s.ListAfter(ctx, tenant, caseID, 0, 0)
}

// TamperEventPayloadForTest changes one stored payload and leaves the hash stale.
func (s *Store) TamperEventPayloadForTest(tenant, caseID string, seq int64, key string, value any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	evs := s.events[eventKey(tenant, caseID)]
	for i := range evs {
		if evs[i].Seq != seq {
			continue
		}
		if evs[i].Payload == nil {
			evs[i].Payload = map[string]any{}
		}
		evs[i].Payload[key] = value
		return nil
	}
	return errs.Internal()
}

// NewEventStore returns an event store backed by the store.
func NewEventStore(s *Store) *Store {
	return s
}
