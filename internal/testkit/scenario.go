package testkit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

// Scenario is the frozen mule fixture.
type Scenario struct {
	Tenant string
	Now    time.Time
	Seed   []model.Alert
	Alerts []model.Alert
	Poison []string
}

// LoadScenario reads testdata/scenario_mule.json.
func LoadScenario(t *testing.T) *Scenario {
	t.Helper()
	path := filepath.Join(repoRoot(t), "testdata", "scenario_mule.json")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var raw scenarioFile
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	now, err := time.Parse(time.RFC3339, raw.Now)
	if err != nil {
		t.Fatal(err)
	}
	return &Scenario{
		Tenant: raw.Tenant,
		Now:    now,
		Seed:   alertsFrom(raw.Seed),
		Alerts: alertsFrom(raw.Alerts),
		Poison: append([]string(nil), raw.Poison...),
	}
}

// Alert returns the first alert with this id, searching seed then alerts.
func (s *Scenario) Alert(id string) model.Alert {
	for _, a := range s.Seed {
		if a.AlertID == id {
			return a
		}
	}
	for _, a := range s.Alerts {
		if a.AlertID == id {
			return a
		}
	}
	panic("alert " + id + " not in scenario")
}

// All returns seed alerts followed by the alerts array.
func (s *Scenario) All() []model.Alert {
	out := make([]model.Alert, 0, len(s.Seed)+len(s.Alerts))
	out = append(out, s.Seed...)
	out = append(out, s.Alerts...)
	return out
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "testdata", "scenario_mule.json")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("testdata/scenario_mule.json not found")
		}
		dir = parent
	}
}

type scenarioFile struct {
	Tenant string     `json:"tenant"`
	Now    string     `json:"now"`
	Seed   []rawAlert `json:"seed_alerts"`
	Alerts []rawAlert `json:"alerts"`
	Poison []string   `json:"poison"`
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

func alertsFrom(in []rawAlert) []model.Alert {
	out := make([]model.Alert, 0, len(in))
	for _, a := range in {
		out = append(out, alertFrom(a))
	}
	return out
}

func alertFrom(a rawAlert) model.Alert {
	out := model.Alert{
		AlertID:    a.AlertID,
		TenantID:   a.TenantID,
		Source:     a.Source,
		CaseKey:    a.CaseKey,
		OccurredAt: parseTime(a.OccurredAt),
	}
	for _, sub := range a.Subjects {
		ms := model.Subject{IDNoHash: sub.IDNoHash, Accounts: append([]string(nil), sub.Accounts...)}
		for _, n := range sub.Names {
			ms.Names = append(ms.Names, model.Name{Text: n.Text, Lang: n.Lang})
		}
		out.Subjects = append(out.Subjects, ms)
	}
	for _, txn := range a.Txns {
		out.Txns = append(out.Txns, model.Txn{
			TxnID: txn.TxnID, From: txn.From, To: txn.To,
			AmountMinor: txn.AmountMinor, Currency: txn.Currency, BookedAt: parseTime(txn.BookedAt),
		})
	}
	for _, doc := range a.Documents {
		out.Documents = append(out.Documents, model.Document{DocID: doc.DocID, Languages: append([]string(nil), doc.Languages...)})
	}
	return out
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}
