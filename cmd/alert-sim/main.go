package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	v1 "github.com/leixiaoxiao7/221b-go/api/b221/v1"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func main() {
	brokers := flag.String("brokers", "127.0.0.1:19092", "comma-separated Kafka brokers")
	topic := flag.String("topic", "alerts.v1", "alert topic")
	fixture := flag.String("fixture", "testdata/scenario_mule.json", "scenario fixture")
	flag.Parse()
	if err := run(*brokers, *topic, *fixture); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(brokersCSV, topic, fixture string) error {
	var seeds []string
	for _, b := range strings.Split(brokersCSV, ",") {
		b = strings.TrimSpace(b)
		if b != "" {
			seeds = append(seeds, b)
		}
	}
	if len(seeds) == 0 {
		return fmt.Errorf("alert-sim: no brokers")
	}
	alerts, err := loadAlerts(fixture)
	if err != nil {
		return err
	}
	cl, err := kgo.NewClient(kgo.SeedBrokers(seeds...))
	if err != nil {
		return err
	}
	defer cl.Close()
	recs := make([]*kgo.Record, 0, len(alerts))
	for _, a := range alerts {
		body, err := protojson.Marshal(a.alert)
		if err != nil {
			return err
		}
		recs = append(recs, &kgo.Record{
			Topic: topic,
			Key:   []byte(a.alert.GetTenantId() + ":" + a.alert.GetCaseKey()),
			Value: body,
		})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return cl.ProduceSync(ctx, recs...).FirstErr()
}

type keyedAlert struct {
	alert *v1.Alert
}

func loadAlerts(path string) ([]keyedAlert, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw struct {
		Alerts []rawAlert `json:"alerts"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	out := make([]keyedAlert, 0, len(raw.Alerts))
	for _, a := range raw.Alerts {
		out = append(out, keyedAlert{alert: a.proto()})
	}
	return out, nil
}

type rawAlert struct {
	AlertID    string       `json:"alert_id"`
	TenantID   string       `json:"tenant_id"`
	Source     string       `json:"source"`
	CaseKey    string       `json:"case_key"`
	OccurredAt string       `json:"occurred_at"`
	Subjects   []rawSubject `json:"subjects"`
	Txns       []rawTxn     `json:"txns"`
	Documents  []rawDoc     `json:"documents"`
}

type rawSubject struct {
	Names    []rawName `json:"names"`
	IDNoHash string    `json:"id_no_hash"`
	Accounts []string  `json:"accounts"`
}

type rawName struct {
	Text string `json:"text"`
	Lang string `json:"lang"`
}

type rawTxn struct {
	TxnID       string `json:"txn_id"`
	From        string `json:"from_account"`
	To          string `json:"to_account"`
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
	BookedAt    string `json:"booked_at"`
}

type rawDoc struct {
	DocID     string   `json:"doc_id"`
	Languages []string `json:"languages"`
}

func (a rawAlert) proto() *v1.Alert {
	out := &v1.Alert{
		AlertId:    a.AlertID,
		TenantId:   a.TenantID,
		Source:     a.Source,
		CaseKey:    a.CaseKey,
		OccurredAt: protoTime(a.OccurredAt),
	}
	for _, sub := range a.Subjects {
		ps := &v1.Subject{IdNoHash: sub.IDNoHash, Accounts: append([]string(nil), sub.Accounts...)}
		for _, n := range sub.Names {
			ps.Names = append(ps.Names, &v1.Name{Text: n.Text, Lang: n.Lang})
		}
		out.Subjects = append(out.Subjects, ps)
	}
	for _, txn := range a.Txns {
		out.Txns = append(out.Txns, &v1.Txn{
			TxnId: txn.TxnID, FromAccount: txn.From, ToAccount: txn.To,
			AmountMinor: txn.AmountMinor, Currency: txn.Currency, BookedAt: protoTime(txn.BookedAt),
		})
	}
	for _, doc := range a.Documents {
		out.Documents = append(out.Documents, &v1.Document{DocId: doc.DocID, Languages: append([]string(nil), doc.Languages...)})
	}
	return out
}

func protoTime(s string) *timestamppb.Timestamp {
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil
	}
	return timestamppb.New(t)
}
