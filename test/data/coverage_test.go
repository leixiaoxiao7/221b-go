package data_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/radix"
	"github.com/leixiaoxiao7/221b-go/internal/data"
)

func TestConfigFromEnvOverrides(t *testing.T) {
	t.Setenv("B221_PG_HOST", "db.example")
	t.Setenv("B221_PG_PORT", "5433")
	t.Setenv("B221_PG_DATABASE", "custom")
	t.Setenv("B221_PG_MAX_OPEN_CONNS", "7")
	cfg := data.ConfigFromEnv()
	if cfg.Host != "db.example" || cfg.Port != 5433 || cfg.Database != "custom" || cfg.MaxOpenConns != 7 {
		t.Fatalf("config = %+v", cfg)
	}
	t.Setenv("B221_PG_PORT", "nope")
	t.Setenv("B221_PG_MAX_OPEN_CONNS", "bad")
	cfg = data.ConfigFromEnv()
	if cfg.Port != 5432 || cfg.MaxOpenConns != 50 {
		t.Fatalf("bad int fallback = %+v", cfg)
	}
}

func TestRadixFixtureSearch(t *testing.T) {
	fx := data.LoadRadixFixture()
	hits, err := fx.Search(context.Background(), radix.SearchQuery{Name: "Lucky Star Trading Ltd"})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 {
		t.Fatal("expected a fixture hit")
	}
	got, ok, err := fx.Get(context.Background(), hits[0].HitID)
	if err != nil || !ok || got.HitID == "" {
		t.Fatalf("get hit = %+v ok=%v err=%v", got, ok, err)
	}
	if _, ok, _ := fx.Get(context.Background(), "missing"); ok {
		t.Fatal("missing hit was found")
	}
	if _, err := fx.Search(context.Background(), radix.SearchQuery{Name: "UNAVAILABLE_TRIGGER"}); err == nil {
		t.Fatal("expected unavailable")
	}
	if _, err := data.LoadFixture("does-not-exist.json"); err == nil {
		t.Fatal("expected read error")
	}
}

func TestAgentClientStart(t *testing.T) {
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/runs" {
			t.Errorf("path = %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer okSrv.Close()
	client := data.NewAgentClient(okSrv.URL, "http://mcp", "http://events/%s", 0).(*data.AgentClient)
	err := client.Start(context.Background(), model.AgentRun{RunID: "run-1", ThreadID: "case-1", CaseID: "case-1"}, "tok", "q")
	if err != nil {
		t.Fatal(err)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer bad.Close()
	client = data.NewAgentClient(bad.URL, "http://mcp", "http://events/%s", 0).(*data.AgentClient)
	if err := client.Start(context.Background(), model.AgentRun{RunID: "run-1"}, "tok", "q"); err == nil {
		t.Fatal("expected status error")
	}

	client = data.NewAgentClient("http://127.0.0.1:1", "http://mcp", "http://events/%s", 0).(*data.AgentClient)
	if err := client.Start(context.Background(), model.AgentRun{RunID: "run-1"}, "tok", "q"); err == nil {
		t.Fatal("expected dial error")
	}
}
