package kafka

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	v1 "github.com/leixiaoxiao7/221b-go/api/b221/v1"
	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"

	"github.com/go-kratos/kratos/v3/transport"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	handlerFailedReason    = "HANDLER_FAILED"
	defaultDeliveryTimeout = 10 * time.Second
	stopTimeout            = 10 * time.Second
)

// AlertHandler opens or appends one decoded alert.
// *adler.Usecase implements it.
type AlertHandler interface {
	OpenOrAppend(ctx context.Context, a model.Alert) (model.CaseAck, error)
}

// Config is the Kafka consumer configuration.
type Config struct {
	Brokers               []string
	Group                 string
	AlertTopic            string
	DLQTopic              string
	MaxRetries            int
	RecordDeliveryTimeout time.Duration
}

// Option configures a Consumer.
type Option func(*Consumer)

// WithSkipCommit processes a batch and leaves the offsets uncommitted.
// Tests use it to simulate a crash before commit.
func WithSkipCommit() Option {
	return func(s *Consumer) { s.skipCommit = true }
}

// Consumer is a Kratos server that consumes alerts and writes poison to the DLQ.
type Consumer struct {
	cl         *kgo.Client
	handler    AlertHandler
	cfg        Config
	maxRetries int
	skipCommit bool

	pollCtx context.Context
	cancel  context.CancelFunc

	startOnce sync.Once
	closeOnce sync.Once
	started   chan struct{}
	done      chan struct{}
}

var _ transport.Server = (*Consumer)(nil)

// NewConsumer builds a consumer that does not poll until Start.
func NewConsumer(cfg Config, h AlertHandler, opts ...Option) (*Consumer, error) {
	if h == nil {
		return nil, errors.New("ingest: nil handler")
	}
	if len(cfg.Brokers) == 0 || cfg.Group == "" || cfg.AlertTopic == "" || cfg.DLQTopic == "" {
		return nil, errors.New("ingest: brokers, group, alert topic, and dlq topic are required")
	}
	delivery := cfg.RecordDeliveryTimeout
	if delivery <= 0 {
		delivery = defaultDeliveryTimeout
	}
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(cfg.Brokers...),
		kgo.ConsumerGroup(cfg.Group),
		kgo.ConsumeTopics(cfg.AlertTopic),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
		kgo.ConsumeStartOffset(kgo.NewOffset().AtStart()),
		kgo.RecordDeliveryTimeout(delivery),
	)
	if err != nil {
		return nil, err
	}
	retries := cfg.MaxRetries
	if retries < 0 {
		retries = 0
	}
	pollCtx, cancel := context.WithCancel(context.Background())
	s := &Consumer{
		cl:         cl,
		handler:    h,
		cfg:        cfg,
		maxRetries: retries,
		pollCtx:    pollCtx,
		cancel:     cancel,
		started:    make(chan struct{}),
		done:       make(chan struct{}),
	}
	for _, opt := range opts {
		opt(s)
	}
	return s, nil
}

// Start polls until Stop or a DLQ write fails.
func (s *Consumer) Start(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	s.startOnce.Do(func() { close(s.started) })
	defer close(s.done)
	go func() {
		select {
		case <-ctx.Done():
			s.cancel()
		case <-s.done:
		}
	}()

	for {
		if err := s.pollCtx.Err(); err != nil {
			s.cl.AllowRebalance()
			return nil
		}
		fetches := s.cl.PollFetches(s.pollCtx)
		if fetches.IsClientClosed() || pollCanceled(fetches) {
			s.cl.AllowRebalance()
			return nil
		}
		if err := fatalFetchErr(fetches); err != nil {
			s.cl.AllowRebalance()
			return fmt.Errorf("ingest fetch: %w", err)
		}
		if len(fetches.Records()) == 0 {
			s.cl.AllowRebalance()
			continue
		}
		if err := s.process(fetches); err != nil {
			// Do not commit. AllowRebalance so Close does not hang.
			s.cl.AllowRebalance()
			return err
		}
		if !s.skipCommit {
			if err := s.cl.CommitUncommittedOffsets(context.Background()); err != nil {
				s.cl.AllowRebalance()
				return fmt.Errorf("ingest commit: %w", err)
			}
		}
		s.cl.AllowRebalance()
	}
}

// Stop cancels the poll, waits for the current batch, then closes the client.
func (s *Consumer) Stop(ctx context.Context) error {
	if s.cancel != nil {
		s.cancel()
	}
	select {
	case <-s.started:
	default:
		s.closeClient()
		return nil
	}
	timer := time.NewTimer(stopTimeout)
	defer timer.Stop()
	select {
	case <-s.done:
		s.closeClient()
		return nil
	case <-timer.C:
		s.closeClient()
		return errors.New("ingest stop timed out")
	case <-ctx.Done():
		s.closeClient()
		return ctx.Err()
	}
}

func (s *Consumer) closeClient() {
	s.closeOnce.Do(func() {
		s.cl.CloseAllowingRebalance()
	})
}

func (s *Consumer) process(fetches kgo.Fetches) error {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var first error
	fail := func(err error) {
		if err == nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if first == nil {
			first = err
		}
	}
	fetches.EachPartition(func(p kgo.FetchTopicPartition) {
		if p.Err != nil {
			if !errors.Is(p.Err, context.Canceled) && !errors.Is(p.Err, context.DeadlineExceeded) {
				fail(p.Err)
			}
			return
		}
		if len(p.Records) == 0 {
			return
		}
		records := p.Records
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, rec := range records {
				if err := s.handle(rec); err != nil {
					fail(err)
					return
				}
			}
		}()
	})
	wg.Wait()
	return first
}

func (s *Consumer) handle(rec *kgo.Record) error {
	alert, err := decodeAlert(rec.Value)
	if err != nil {
		return s.writeDLQ(rec, errs.ReasonInvalidAlert)
	}
	attempts := s.maxRetries + 1
	var last error
	for i := 0; i < attempts; i++ {
		if i > 0 {
			time.Sleep(retryDelay(i - 1))
		}
		_, last = s.handler.OpenOrAppend(context.Background(), alert)
		if last == nil {
			return nil
		}
		if errs.Reason(last) == errs.ReasonInvalidAlert {
			return s.writeDLQ(rec, errs.ReasonInvalidAlert)
		}
	}
	return s.writeDLQ(rec, handlerFailedReason)
}

func retryDelay(n int) time.Duration {
	return 100 * time.Millisecond * time.Duration(uint(1)<<uint(n))
}

func (s *Consumer) writeDLQ(rec *kgo.Record, reason string) error {
	out := &kgo.Record{
		Topic: s.cfg.DLQTopic,
		Key:   append([]byte(nil), rec.Key...),
		Value: append([]byte(nil), rec.Value...),
		Headers: []kgo.RecordHeader{
			{Key: "reason", Value: []byte(reason)},
			{Key: "orig_topic", Value: []byte(rec.Topic)},
			{Key: "orig_partition", Value: []byte(strconv.Itoa(int(rec.Partition)))},
			{Key: "orig_offset", Value: []byte(strconv.FormatInt(rec.Offset, 10))},
		},
	}
	if err := s.cl.ProduceSync(context.Background(), out).FirstErr(); err != nil {
		return fmt.Errorf("ingest dlq: %w", err)
	}
	return nil
}

func pollCanceled(fetches kgo.Fetches) bool {
	err := fetches.Err0()
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func fatalFetchErr(fetches kgo.Fetches) error {
	for _, fe := range fetches.Errors() {
		if errors.Is(fe.Err, context.Canceled) || errors.Is(fe.Err, context.DeadlineExceeded) || errors.Is(fe.Err, kgo.ErrClientClosed) {
			continue
		}
		return fe.Err
	}
	return nil
}

// MarshalAlert encodes an alert as protojson for the alert topic.
func MarshalAlert(a model.Alert) ([]byte, error) {
	msg := alertToProto(a)
	return protojson.Marshal(msg)
}

func decodeAlert(b []byte) (model.Alert, error) {
	var msg v1.Alert
	if err := protojson.Unmarshal(b, &msg); err != nil {
		return model.Alert{}, err
	}
	return alertFromProto(&msg), nil
}

func alertToProto(a model.Alert) *v1.Alert {
	out := &v1.Alert{
		AlertId:  a.AlertID,
		TenantId: a.TenantID,
		Source:   a.Source,
		CaseKey:  a.CaseKey,
	}
	if !a.OccurredAt.IsZero() {
		out.OccurredAt = timestamppb.New(a.OccurredAt)
	}
	for _, sub := range a.Subjects {
		ps := &v1.Subject{IdNoHash: sub.IDNoHash, Accounts: append([]string(nil), sub.Accounts...)}
		for _, n := range sub.Names {
			ps.Names = append(ps.Names, &v1.Name{Text: n.Text, Lang: n.Lang})
		}
		out.Subjects = append(out.Subjects, ps)
	}
	for _, txn := range a.Txns {
		pt := &v1.Txn{
			TxnId: txn.TxnID, FromAccount: txn.From, ToAccount: txn.To,
			AmountMinor: txn.AmountMinor, Currency: txn.Currency,
		}
		if !txn.BookedAt.IsZero() {
			pt.BookedAt = timestamppb.New(txn.BookedAt)
		}
		out.Txns = append(out.Txns, pt)
	}
	for _, doc := range a.Documents {
		out.Documents = append(out.Documents, &v1.Document{
			DocId: doc.DocID, Languages: append([]string(nil), doc.Languages...),
		})
	}
	return out
}

func alertFromProto(a *v1.Alert) model.Alert {
	if a == nil {
		return model.Alert{}
	}
	out := model.Alert{
		AlertID:    a.GetAlertId(),
		TenantID:   a.GetTenantId(),
		Source:     a.GetSource(),
		CaseKey:    a.GetCaseKey(),
		OccurredAt: tsTime(a.GetOccurredAt()),
	}
	for _, sub := range a.GetSubjects() {
		ms := model.Subject{IDNoHash: sub.GetIdNoHash(), Accounts: append([]string(nil), sub.GetAccounts()...)}
		for _, n := range sub.GetNames() {
			ms.Names = append(ms.Names, model.Name{Text: n.GetText(), Lang: n.GetLang()})
		}
		out.Subjects = append(out.Subjects, ms)
	}
	for _, txn := range a.GetTxns() {
		out.Txns = append(out.Txns, model.Txn{
			TxnID: txn.GetTxnId(), From: txn.GetFromAccount(), To: txn.GetToAccount(),
			AmountMinor: txn.GetAmountMinor(), Currency: txn.GetCurrency(), BookedAt: tsTime(txn.GetBookedAt()),
		})
	}
	for _, doc := range a.GetDocuments() {
		out.Documents = append(out.Documents, model.Document{DocID: doc.GetDocId(), Languages: append([]string(nil), doc.GetLanguages()...)})
	}
	return out
}

func tsTime(t *timestamppb.Timestamp) time.Time {
	if t == nil {
		return time.Time{}
	}
	return t.AsTime()
}
