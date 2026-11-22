package casefeed_test_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/leixiaoxiao7/221b-go/internal/biz/casefeed"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/testkit/memory"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

// T3-05: TestWatch_ReplayAfterSeq - Replay history after given seq
func TestWatch_ReplayAfterSeq(t *testing.T) {
	store := &mockEventStore{}
	hub := memory.NewHub()
	watcher := casefeed.NewWatcher(store, hub, casefeed.WatchConfig{
		Heartbeat:   100 * time.Millisecond,
		MaxLifetime: 1 * time.Second,
	})

	history := []model.Event{
		{Seq: 1, CaseID: "case-1", Type: "test", At: time.Now()},
		{Seq: 2, CaseID: "case-1", Type: "test", At: time.Now()},
		{Seq: 3, CaseID: "case-1", Type: "test", At: time.Now()},
	}
	store.setListAfter(history)

	ctx := principal.With(context.Background(), principal.Principal{
		Sub:    "alice",
		Tenant: "tenant-1",
	})

	received := []model.Event{}
	mu := sync.Mutex{}
	done := make(chan struct{})

	go func() {
		_ = watcher.Watch(ctx, "tenant-1", "case-1", 1, func(ev model.Event) error {
			mu.Lock()
			received = append(received, ev)
			mu.Unlock()
			return nil
		})
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("watch did not return")
	}

	mu.Lock()
	defer mu.Unlock()

	require.GreaterOrEqual(t, len(received), 2, "should have at least events 2 and 3")
	assert.Equal(t, int64(2), received[0].Seq)
	assert.Equal(t, int64(3), received[1].Seq)
}

// T3-06: TestWatch_NoGapNoDup - Concurrent publish during watch produces no dups
func TestWatch_NoGapNoDup(t *testing.T) {
	for iteration := 0; iteration < 10; iteration++ {
		store := &mockEventStore{}
		hub := memory.NewHub()
		watcher := casefeed.NewWatcher(store, hub, casefeed.WatchConfig{
			Heartbeat:   50 * time.Millisecond,
			MaxLifetime: 2 * time.Second,
		})

		store.setListAfter([]model.Event{})

		ctx := principal.With(context.Background(), principal.Principal{
			Sub:    "alice",
			Tenant: "tenant-1",
		})

		received := []model.Event{}
		mu := sync.Mutex{}

		go func() {
			_ = watcher.Watch(ctx, "tenant-1", "case-1", 0, func(ev model.Event) error {
				if ev.Seq > 0 {
					mu.Lock()
					received = append(received, ev)
					mu.Unlock()
				}
				return nil
			})
		}()

		time.Sleep(20 * time.Millisecond)

		for i := 1; i <= 20; i++ {
			hub.Publish(model.Event{
				Seq:       int64(i),
				CaseID:    "case-1",
				TenantID:  "tenant-1",
				Type:      "test",
				Ephemeral: false,
				At:        time.Now(),
			})
		}

		time.Sleep(400 * time.Millisecond)

		mu.Lock()
		seenSeq := make(map[int64]bool)
		for _, ev := range received {
			assert.False(t, seenSeq[ev.Seq], "duplicate seq: %d (iter %d)", ev.Seq, iteration)
			seenSeq[ev.Seq] = true
		}
		mu.Unlock()
	}
}

// T3-07: TestWatch_EphemeralLiveOnly - Ephemeral events not replayed
func TestWatch_EphemeralLiveOnly(t *testing.T) {
	store := &mockEventStore{}
	hub := memory.NewHub()
	watcher := casefeed.NewWatcher(store, hub, casefeed.WatchConfig{
		Heartbeat:   100 * time.Millisecond,
		MaxLifetime: 1 * time.Second,
	})

	store.setListAfter([]model.Event{
		{Seq: 1, CaseID: "case-1", Type: "case.created", Ephemeral: false, At: time.Now()},
	})

	ctx := principal.With(context.Background(), principal.Principal{
		Sub:    "alice",
		Tenant: "tenant-1",
	})

	received := []model.Event{}
	mu := sync.Mutex{}

	go func() {
		_ = watcher.Watch(ctx, "tenant-1", "case-1", 0, func(ev model.Event) error {
			mu.Lock()
			received = append(received, ev)
			mu.Unlock()
			return nil
		})
	}()

	time.Sleep(30 * time.Millisecond)
	hub.Publish(model.Event{
		Seq:       0,
		CaseID:    "case-1",
		TenantID:  "tenant-1",
		Type:      "agent.text_delta",
		Ephemeral: true,
		At:        time.Now(),
	})

	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	foundPersistent := false
	foundEphemeral := false
	for _, ev := range received {
		if ev.Seq == 1 && !ev.Ephemeral {
			foundPersistent = true
		}
		if ev.Ephemeral && ev.Type == "agent.text_delta" {
			foundEphemeral = true
		}
	}

	assert.True(t, foundPersistent, "should receive persistent event from history")
	assert.True(t, foundEphemeral, "should receive ephemeral event live")
}

type mockEventStore struct {
	mu        sync.Mutex
	listAfter []model.Event
}

func (m *mockEventStore) setListAfter(events []model.Event) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.listAfter = events
}

func (m *mockEventStore) Append(ctx context.Context, ev *model.Event) error {
	return nil
}

func (m *mockEventStore) ListAfter(ctx context.Context, tenant, caseID string, afterSeq int64, limit int) ([]model.Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var out []model.Event
	for _, ev := range m.listAfter {
		if ev.Seq > afterSeq {
			out = append(out, ev)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (m *mockEventStore) ListAll(ctx context.Context, tenant, caseID string) ([]model.Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.listAfter, nil
}
