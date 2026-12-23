package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/authn"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
	"github.com/leixiaoxiao7/221b-go/internal/testkit"
)

func TestHealthz(t *testing.T) {
	app := testkit.NewInProcApp(t)
	resp, err := http.Get(app.HTTP + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want 200", resp.StatusCode)
	}
}

func TestPhase0TokenAcceptedByServerParser(t *testing.T) {
	const secret = "dev-only-change-me"
	raw, err := authn.Issue(secret, "b221-api", principal.Principal{
		Sub: "alice", Tenant: "bank-hk-01", Roles: []string{"analyst"},
	}, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	p, err := authn.Parse(nil, "Bearer "+raw, secret, "b221-api")
	if err != nil {
		t.Fatal(err)
	}
	if p.Sub != "alice" || p.EffectiveTenant() != "bank-hk-01" || !p.Has("analyst") {
		t.Fatalf("principal = %+v", p)
	}
}