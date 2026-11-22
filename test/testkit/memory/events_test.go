package memory_test_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/leixiaoxiao7/221b-go/internal/biz/casefeed"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/testkit/memory"
	"github.com/leixiaoxiao7/221b-go/internal/testkit"
)

// T3-01: TestFeed_MonotonicSeq - 50 concurrent Append calls produce monotonic seq
func TestFeed_MonotonicSeq(t *testing.T) {
	s := memory.NewStore()
	clock := testkit.FixedClock(testkit.LoadScenario(t).Now)
	ctx := context.Background()

	const concurrency = 50
	var wg sync.WaitGroup
	seqs := make([]int64, concurrency)
	seqsMu := sync.Mutex{}

	wg.Add(concurrency)
	for i := 0; i < concurrency; i++ {
		go func(idx int) {
			defer wg.Done()

			ev := &model.Event{
				TenantID:  "bank-hk-01",
				CaseID:    "case-1",
				Type:      "test.event",
				ActorSub:  "alice",
				ActorAct:  "",
				Payload:   map[string]any{"index": idx},
				Ephemeral: false,
				At:        clock.Now(),
			}

			err := s.InTx(ctx, func(ctx context.Context) error {
				return s.Append(ctx, ev)
			})
			require.NoError(t, err)

			seqsMu.Lock()
			seqs[idx] = ev.Seq
			seqsMu.Unlock()
		}(i)
	}

	wg.Wait()

	seen := make(map[int64]bool)
	for _, seq := range seqs {
		assert.False(t, seen[seq], "duplicate seq: %d", seq)
		seen[seq] = true
	}
	assert.Equal(t, concurrency, len(seen), "not all seqs unique")

	for i := 1; i <= concurrency; i++ {
		assert.True(t, seen[int64(i)], "missing seq: %d", i)
	}
}

// T3-02: TestFeed_HashChainValid - Hash chain is valid after loading scenario
func TestFeed_HashChainValid(t *testing.T) {
	app := testkit.NewBiz(t)
	ctx := context.Background()
	sc := app.Sc

	for _, a := range sc.Seed {
		_, err := app.Adler.OpenOrAppend(ctx, a)
		require.NoError(t, err)
	}
	for _, a := range sc.Alerts {
		_, err := app.Adler.OpenOrAppend(ctx, a)
		require.NoError(t, err)
	}

	verifier := casefeed.NewAuditVerifier(app.Store)
	ok, eventCount, brokenAt, err := verifier.Verify(ctx, "bank-hk-01", "case-2")
	require.NoError(t, err)

	assert.True(t, ok, "hash chain should be valid")
	assert.Greater(t, eventCount, int64(0), "should have events")
	assert.Equal(t, int64(0), brokenAt, "no event should be broken")
}

// T3-03: TestFeed_TamperDetected - Tampering is detected
func TestFeed_TamperDetected(t *testing.T) {
	app := testkit.NewBiz(t)
	ctx := context.Background()
	sc := app.Sc

	for _, a := range sc.Seed {
		_, _ = app.Adler.OpenOrAppend(ctx, a)
	}
	for _, a := range sc.Alerts {
		_, _ = app.Adler.OpenOrAppend(ctx, a)
	}

	events, err := app.Store.ListAll(ctx, "bank-hk-01", "case-2")
	require.NoError(t, err)
	require.Greater(t, len(events), 2)

	thirdSeq := events[2].Seq
	err = app.Store.TamperEventPayloadForTest("bank-hk-01", "case-2", thirdSeq, "tampered", true)
	require.NoError(t, err)

	verifier := casefeed.NewAuditVerifier(app.Store)
	ok, _, brokenAt, err := verifier.Verify(ctx, "bank-hk-01", "case-2")
	require.NoError(t, err)

	assert.False(t, ok, "hash chain should be broken")
	assert.Equal(t, thirdSeq, brokenAt, "broken at tampered event")
}

// T3-04: TestFeed_RollbackNoEvent - Rollback removes events
func TestFeed_RollbackNoEvent(t *testing.T) {
	s := memory.NewStore()
	clock := testkit.FixedClock(testkit.LoadScenario(t).Now)
	ctx := context.Background()
	ch, unsub := s.Hub().Subscribe("bank-hk-01", "case-1")
	defer unsub()

	ev1 := &model.Event{
		TenantID:  "bank-hk-01",
		CaseID:    "case-1",
		Type:      "test.event",
		ActorSub:  "alice",
		Payload:   map[string]any{},
		Ephemeral: false,
		At:        clock.Now(),
	}
	err := s.InTx(ctx, func(ctx context.Context) error {
		return s.Append(ctx, ev1)
	})
	require.NoError(t, err)
	seq1 := ev1.Seq

	events, err := s.ListAll(ctx, "bank-hk-01", "case-1")
	require.NoError(t, err)
	require.Len(t, events, 1)

	ev2 := &model.Event{
		TenantID:  "bank-hk-01",
		CaseID:    "case-1",
		Type:      "test.event2",
		ActorSub:  "bob",
		Payload:   map[string]any{},
		Ephemeral: false,
		At:        clock.Now(),
	}
	err = s.InTx(ctx, func(ctx context.Context) error {
		if err := s.Append(ctx, ev2); err != nil {
			return err
		}
		return errors.New("rollback")
	})
	require.Error(t, err)

	events, err = s.ListAll(ctx, "bank-hk-01", "case-1")
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, seq1, events[0].Seq)

	hubCount := 0
	for {
		select {
		case ev := <-ch:
			if ev.Type == "test.event2" {
				t.Fatal("rolled-back event should not be published")
			}
			hubCount++
		default:
			goto doneHub
		}
	}
doneHub:
	assert.Equal(t, 1, hubCount, "only committed event should reach hub")
}
