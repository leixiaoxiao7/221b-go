package server_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/server"
	"github.com/leixiaoxiao7/221b-go/internal/testkit"

	"github.com/twmb/franz-go/pkg/kfake"
	"github.com/twmb/franz-go/pkg/kgo"
)

const (
	alertTopic = "alerts.v1"
	dlqTopic   = "alerts.dlq.v1"
)

func TestIngest_ConsumesAndCommits(t *testing.T) {
	brokers := newCluster(t, 1, true)
	sc := testkit.LoadScenario(t)
	end := produceAlerts(t, brokers, sc.Alerts, false)
	h := &countHandler{}
	ing := newIngest(t, brokers, "t2-01", h)
	launch(t, ing)
	waitCount(t, &h.n, int32(len(sc.Alerts)))
	stopIngest(t, ing)
	assertCommitted(t, brokers, "t2-01", end)
}

func TestIngest_OrderingPerKey(t *testing.T) {
	brokers := newCluster(t, 3, true)
	probe := &testkit.ConcurrencyProbe{}
	ing := newIngest(t, brokers, "t2-02", probe)
	launch(t, ing)
	want := produceKeyed(t, brokers, false)
	waitProbe(t, probe, 30)
	stopIngest(t, ing)
	for key, ids := range want {
		if got := probe.Order(key); !sameStrings(got, ids) {
			t.Fatalf("key %s order %v, want %v", key, got, ids)
		}
	}
}

func TestIngest_NoConcurrentSameKey(t *testing.T) {
	brokers := newCluster(t, 3, true)
	probe := &testkit.ConcurrencyProbe{Next: sleepHandler{5 * time.Millisecond}}
	ing := newIngest(t, brokers, "t2-03", probe)
	launch(t, ing)
	want := produceKeyed(t, brokers, false)
	waitProbe(t, probe, 30)
	stopIngest(t, ing)
	if probe.Peak() <= 1 {
		t.Fatalf("peak concurrency = %d, want > 1", probe.Peak())
	}
	for key := range want {
		if n := probe.MaxInFlight(key); n != 1 {
			t.Fatalf("key %s max in-flight = %d, want 1", key, n)
		}
	}
}

func TestIngest_PoisonToDLQ(t *testing.T) {
	brokers := newCluster(t, 1, true)
	sc := testkit.LoadScenario(t)
	if len(sc.Poison) == 0 {
		t.Fatal("fixture has no poison")
	}
	poison := sc.Poison[0]
	produceRaw(t, brokers, alertTopic, []byte("bank-hk-01:HK001"), []byte(poison), -1)
	h := &countHandler{}
	ing := newIngest(t, brokers, "t2-04", h)
	launch(t, ing)
	recs := waitTopic(t, brokers, dlqTopic, 1, 10*time.Second)
	stopIngest(t, ing)
	if h.n.Load() != 0 {
		t.Fatalf("handler calls = %d, want 0", h.n.Load())
	}
	if len(recs) != 1 {
		t.Fatalf("dlq records = %d, want 1", len(recs))
	}
	if string(recs[0].Value) != poison {
		t.Fatalf("dlq value = %q", recs[0].Value)
	}
	if got := header(recs[0], "reason"); got != errs.ReasonInvalidAlert {
		t.Fatalf("reason = %q", got)
	}
	if got := header(recs[0], "orig_topic"); got != alertTopic {
		t.Fatalf("orig_topic = %q", got)
	}
	if header(recs[0], "orig_partition") == "" || header(recs[0], "orig_offset") == "" {
		t.Fatalf("missing orig headers: %+v", recs[0].Headers)
	}
}

func TestIngest_RetryThenSuccess(t *testing.T) {
	brokers := newCluster(t, 1, true)
	h := &testkit.FlakyHandler{FailTimes: 2}
	ing := newIngest(t, brokers, "t2-05", h)
	launch(t, ing)
	produceAlerts(t, brokers, []model.Alert{miniAlert("AL-1", "HK001")}, false)
	waitCalls(t, h.Calls, 3)
	stopIngest(t, ing)
	if got := readTopic(t, brokers, dlqTopic, 0, 400*time.Millisecond); len(got) != 0 {
		t.Fatalf("dlq records = %d, want 0", len(got))
	}
}

func TestIngest_RetryExhaustedToDLQ(t *testing.T) {
	brokers := newCluster(t, 1, true)
	h := &selectiveHandler{}
	ing := newIngest(t, brokers, "t2-06", h)
	launch(t, ing)
	bad := miniAlert("bad", "HK001")
	good := miniAlert("good", "HK001")
	end := produceAlerts(t, brokers, []model.Alert{bad, good}, true)
	waitFlag(t, &h.good)
	if calls := h.bad.Load(); calls != 4 {
		t.Fatalf("bad calls = %d, want 4", calls)
	}
	stopIngest(t, ing)
	recs := readTopic(t, brokers, dlqTopic, 1, time.Second)
	if len(recs) != 1 {
		t.Fatalf("dlq records = %d, want 1", len(recs))
	}
	assertCommitted(t, brokers, "t2-06", end)
}

func TestIngest_RedeliveryIdempotent(t *testing.T) {
	brokers := newCluster(t, 1, true)
	b := testkit.NewBiz(t)
	h := &countHandler{next: b.Adler}
	ing := newIngest(t, brokers, "t2-07", h, server.WithSkipCommit())
	launch(t, ing)
	produceAlerts(t, brokers, b.Sc.Alerts, false)
	waitCount(t, &h.n, int32(len(b.Sc.Alerts)))
	stopIngest(t, ing)
	cases1, ev1 := caseEvidence(t, b)
	if cases1 != 1 || ev1 != 3 {
		t.Fatalf("after first pass cases=%d evidence=%d, want 1 and 3", cases1, ev1)
	}

	ing2 := newIngest(t, brokers, "t2-07", h)
	launch(t, ing2)
	waitCount(t, &h.n, int32(len(b.Sc.Alerts)*2))
	stopIngest(t, ing2)
	cases2, ev2 := caseEvidence(t, b)
	if cases2 != cases1 || ev2 != ev1 {
		t.Fatalf("after redelivery cases=%d evidence=%d, want %d and %d", cases2, ev2, cases1, ev1)
	}
}

func TestIngest_GracefulStop(t *testing.T) {
	brokers := newCluster(t, 1, true)
	entered := make(chan struct{})
	release := make(chan struct{})
	var finished atomic.Bool
	h := handlerFunc(func(ctx context.Context, a model.Alert) (model.CaseAck, error) {
		close(entered)
		<-release
		finished.Store(true)
		return model.CaseAck{}, nil
	})
	ing := newIngest(t, brokers, "t2-08", h)
	errCh := launch(t, ing)
	produceAlerts(t, brokers, []model.Alert{miniAlert("AL-1", "HK001")}, false)
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("handler did not start")
	}
	stopErr := make(chan error, 1)
	started := time.Now()
	go func() { stopErr <- ing.Stop(context.Background()) }()
	close(release)
	select {
	case err := <-stopErr:
		if err != nil {
			t.Fatal(err)
		}
		if time.Since(started) > 10*time.Second {
			t.Fatalf("stop took %s", time.Since(started))
		}
	case <-time.After(10 * time.Second):
		t.Fatal("stop did not return")
	}
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("start: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("start did not return")
	}
	if !finished.Load() {
		t.Fatal("batch did not finish")
	}
}

func TestIngest_DLQWriteFailNoCommit(t *testing.T) {
	brokers := newCluster(t, 1, false)
	h := &countHandler{}
	ing := mustIngest(t, server.IngestConfig{
		Brokers:               brokers,
		Group:                 "t2-09",
		AlertTopic:            alertTopic,
		DLQTopic:              dlqTopic,
		MaxRetries:            3,
		RecordDeliveryTimeout: 2 * time.Second,
	}, h)
	errCh := launch(t, ing)
	produceRaw(t, brokers, alertTopic, []byte("bank-hk-01:HK001"), []byte("{not json"), -1)
	var startErr error
	select {
	case startErr = <-errCh:
	case <-time.After(15 * time.Second):
		t.Fatal("start did not return")
	}
	if startErr == nil {
		t.Fatal("start returned nil, want dlq write error")
	}
	stopIngest(t, ing)
	if n := consumeGroup(t, brokers, "t2-09", alertTopic, 5*time.Second); n < 1 {
		t.Fatalf("redelivered %d records, want the uncommitted alert", n)
	}
}

type sleepHandler struct{ d time.Duration }

func (h sleepHandler) OpenOrAppend(context.Context, model.Alert) (model.CaseAck, error) {
	time.Sleep(h.d)
	return model.CaseAck{}, nil
}

type handlerFunc func(context.Context, model.Alert) (model.CaseAck, error)

func (f handlerFunc) OpenOrAppend(ctx context.Context, a model.Alert) (model.CaseAck, error) {
	return f(ctx, a)
}

type countHandler struct {
	n    atomic.Int32
	next server.AlertHandler
}

func (h *countHandler) OpenOrAppend(ctx context.Context, a model.Alert) (model.CaseAck, error) {
	var ack model.CaseAck
	var err error
	if h.next != nil {
		ack, err = h.next.OpenOrAppend(ctx, a)
	}
	h.n.Add(1)
	return ack, err
}

type selectiveHandler struct {
	bad  atomic.Int32
	good atomic.Bool
}

func (h *selectiveHandler) OpenOrAppend(_ context.Context, a model.Alert) (model.CaseAck, error) {
	if a.AlertID == "bad" {
		h.bad.Add(1)
		return model.CaseAck{}, errors.New("nope")
	}
	h.good.Store(true)
	return model.CaseAck{Outcome: "created"}, nil
}

func newCluster(t *testing.T, parts int32, withDLQ bool) []string {
	t.Helper()
	opts := []kfake.Opt{kfake.NumBrokers(1), kfake.SeedTopics(parts, alertTopic)}
	if withDLQ {
		opts = append(opts, kfake.SeedTopics(1, dlqTopic))
	}
	c, err := kfake.NewCluster(opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c.ListenAddrs()
}

func newIngest(t *testing.T, brokers []string, group string, h server.AlertHandler, opts ...server.Option) *server.Ingest {
	t.Helper()
	ing, err := server.NewIngest(server.IngestConfig{
		Brokers:    brokers,
		Group:      group,
		AlertTopic: alertTopic,
		DLQTopic:   dlqTopic,
		MaxRetries: 3,
	}, h, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return ing
}

func mustIngest(t *testing.T, cfg server.IngestConfig, h server.AlertHandler, opts ...server.Option) *server.Ingest {
	t.Helper()
	ing, err := server.NewIngest(cfg, h, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return ing
}

func launch(t *testing.T, ing *server.Ingest) <-chan error {
	t.Helper()
	ch := make(chan error, 1)
	go func() { ch <- ing.Start(context.Background()) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = ing.Stop(ctx)
	})
	return ch
}

func stopIngest(t *testing.T, ing *server.Ingest) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := ing.Stop(ctx); err != nil {
		t.Fatal(err)
	}
}

func waitCount(t *testing.T, n *atomic.Int32, want int32) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for n.Load() < want {
		if time.Now().After(deadline) {
			t.Fatalf("handled %d, want %d", n.Load(), want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitCalls(t *testing.T, calls func() int, want int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for calls() < want {
		if time.Now().After(deadline) {
			t.Fatalf("calls %d, want %d", calls(), want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitProbe(t *testing.T, p *testkit.ConcurrencyProbe, want int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for p.Count() < want {
		if time.Now().After(deadline) {
			t.Fatalf("probe count %d, want %d", p.Count(), want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitFlag(t *testing.T, f *atomic.Bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !f.Load() {
		if time.Now().After(deadline) {
			t.Fatal("flag was not set")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func produceAlerts(t *testing.T, brokers []string, alerts []model.Alert, manual bool) map[int32]int64 {
	t.Helper()
	recs := make([]*kgo.Record, 0, len(alerts))
	for _, a := range alerts {
		b, err := server.MarshalAlert(a)
		if err != nil {
			t.Fatal(err)
		}
		rec := &kgo.Record{Topic: alertTopic, Key: []byte(a.TenantID + ":" + a.CaseKey), Value: b}
		if manual {
			rec.Partition = 0
		}
		recs = append(recs, rec)
	}
	return produce(t, brokers, manual, recs...)
}

func produceKeyed(t *testing.T, brokers []string, _ bool) map[string][]string {
	t.Helper()
	want := map[string][]string{}
	var recs []*kgo.Record
	for i := 0; i < 10; i++ {
		for k := 0; k < 3; k++ {
			caseKey := fmt.Sprintf("k%d", k)
			id := fmt.Sprintf("%s-%02d", caseKey, i)
			a := miniAlert(id, caseKey)
			kafkaKey := a.TenantID + ":" + a.CaseKey
			want[kafkaKey] = append(want[kafkaKey], id)
			b, err := server.MarshalAlert(a)
			if err != nil {
				t.Fatal(err)
			}
			recs = append(recs, &kgo.Record{
				Topic: alertTopic, Key: []byte(kafkaKey), Value: b, Partition: int32(k),
			})
		}
	}
	produce(t, brokers, true, recs...)
	return want
}

func produceRaw(t *testing.T, brokers []string, topic string, key, value []byte, partition int32) {
	t.Helper()
	rec := &kgo.Record{Topic: topic, Key: key, Value: value}
	manual := false
	if partition >= 0 {
		rec.Partition = partition
		manual = true
	}
	produce(t, brokers, manual, rec)
}

func produce(t *testing.T, brokers []string, manual bool, recs ...*kgo.Record) map[int32]int64 {
	t.Helper()
	opts := []kgo.Opt{kgo.SeedBrokers(brokers...)}
	if manual {
		opts = append(opts, kgo.RecordPartitioner(kgo.ManualPartitioner()))
	}
	cl, err := kgo.NewClient(opts...)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res := cl.ProduceSync(ctx, recs...)
	if err := res.FirstErr(); err != nil {
		t.Fatal(err)
	}
	end := map[int32]int64{}
	for _, r := range res {
		next := r.Record.Offset + 1
		if next > end[r.Record.Partition] {
			end[r.Record.Partition] = next
		}
	}
	return end
}

func assertCommitted(t *testing.T, brokers []string, group string, end map[int32]int64) {
	t.Helper()
	got := committedOffsets(t, brokers, group, alertTopic)
	if len(got) != len(end) {
		t.Fatalf("committed partitions %v, want %v", got, end)
	}
	for p, off := range end {
		if got[p] != off {
			t.Fatalf("partition %d committed %d, end %d", p, got[p], off)
		}
	}
}

func committedOffsets(t *testing.T, brokers []string, group, topic string) map[int32]int64 {
	t.Helper()
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(topic),
		kgo.DisableAutoCommit(),
		kgo.ConsumeStartOffset(kgo.NewOffset().AtStart()),
		kgo.FetchMaxWait(200*time.Millisecond),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	deadline := time.Now().Add(8 * time.Second)
	var last map[string]map[int32]kgo.EpochOffset
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = cl.PollFetches(ctx)
		cancel()
		last = cl.CommittedOffsets()
		if len(last[topic]) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	out := map[int32]int64{}
	for p, eo := range last[topic] {
		out[p] = eo.Offset
	}
	return out
}

func waitTopic(t *testing.T, brokers []string, topic string, n int, wait time.Duration) []*kgo.Record {
	t.Helper()
	recs := readTopic(t, brokers, topic, n, wait)
	if len(recs) < n {
		t.Fatalf("topic %s has %d records, want %d", topic, len(recs), n)
	}
	return recs
}

func readTopic(t *testing.T, brokers []string, topic string, want int, wait time.Duration) []*kgo.Record {
	t.Helper()
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumeTopics(topic),
		kgo.ConsumeStartOffset(kgo.NewOffset().AtStart()),
		kgo.FetchMaxWait(100*time.Millisecond),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	var out []*kgo.Record
	for {
		fetches := cl.PollFetches(ctx)
		out = append(out, fetches.Records()...)
		if (want > 0 && len(out) >= want) || ctx.Err() != nil || fetches.IsClientClosed() {
			return out
		}
	}
}

func consumeGroup(t *testing.T, brokers []string, group, topic string, wait time.Duration) int {
	t.Helper()
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(topic),
		kgo.DisableAutoCommit(),
		kgo.ConsumeStartOffset(kgo.NewOffset().AtStart()),
		kgo.FetchMaxWait(200*time.Millisecond),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	fetches := cl.PollFetches(ctx)
	return len(fetches.Records())
}

func header(r *kgo.Record, key string) string {
	for _, h := range r.Headers {
		if h.Key == key {
			return string(h.Value)
		}
	}
	return ""
}

func miniAlert(id, caseKey string) model.Alert {
	return model.Alert{
		AlertID: id, TenantID: "bank-hk-01", Source: "core", CaseKey: caseKey,
		OccurredAt: time.Date(2026, 3, 15, 2, 0, 0, 0, time.UTC),
	}
}

func caseEvidence(t *testing.T, b *testkit.Biz) (int, int) {
	t.Helper()
	cases, _, err := b.Store.List(context.Background(), b.Sc.Tenant, "", 50, "")
	if err != nil {
		t.Fatal(err)
	}
	ev := 0
	for _, c := range cases {
		ev += len(c.Evidence)
	}
	return len(cases), ev
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

var (
	_ server.AlertHandler = (*testkit.FlakyHandler)(nil)
	_ server.AlertHandler = (*testkit.ConcurrencyProbe)(nil)
)
