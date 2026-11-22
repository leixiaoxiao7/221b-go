package memory

import (
	"context"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

// InTx runs fn while holding the write lock. Repo methods see the tx and do not
// lock again. On error, undo runs in reverse and buffered events are dropped.
// On success, the lock is released before events are published.
func (s *Store) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if txFrom(ctx) != nil {
		return fn(ctx)
	}
	s.mu.Lock()
	t := &tx{}
	ctx = context.WithValue(ctx, txKey{}, t)
	err := fn(ctx)
	if err != nil {
		for i := len(t.undo) - 1; i >= 0; i-- {
			t.undo[i]()
		}
		s.mu.Unlock()
		return err
	}
	pending := append([]model.Event(nil), t.pending...)
	s.mu.Unlock()
	for _, ev := range pending {
		s.hub.Publish(ev)
	}
	return nil
}
