package authn_test

import (
	"testing"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/authn"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

// T4-35: TestDelegation_ClaimsShape
func TestDelegation_ClaimsShape(t *testing.T) {
	secret := "test-secret"
	p := principal.Principal{
		Sub:    "alice",
		Tenant: "bank-hk-01",
		Roles:  []string{"analyst"},
		CaseID: "case-1",
	}
	runID := "run-1"
	ttl := 600 * time.Second

	token, err := authn.IssueDelegation(secret, p, runID, ttl)
	if err != nil {
		t.Fatalf("IssueDelegation failed: %v", err)
	}

	parsed, parsedRunID, err := authn.ParseDelegation(nil, token, secret, []string{"agent-sim"})
	if err != nil {
		t.Fatalf("ParseDelegation failed: %v", err)
	}

	if parsed.Sub != "alice" {
		t.Errorf("sub = %q, want alice", parsed.Sub)
	}
	if parsed.Act != "agent-sim" {
		t.Errorf("act = %q, want agent-sim", parsed.Act)
	}
	if parsed.Tenant != "bank-hk-01" {
		t.Errorf("tenant = %q, want bank-hk-01", parsed.Tenant)
	}
	if parsed.CaseID != "case-1" {
		t.Errorf("case_id = %q, want case-1", parsed.CaseID)
	}
	if parsedRunID != "run-1" {
		t.Errorf("run_id = %q, want run-1", parsedRunID)
	}
}

// T4-03: TestAgentDoor_NoToken
func TestAgentDoor_NoToken(t *testing.T) {
	secret := "test-secret"
	_, _, err := authn.ParseDelegation(nil, "", secret, []string{"agent-sim"})
	if err == nil {
		t.Error("Expected error for missing token")
	}
}

// T4-04: TestAgentDoor_WrongAudience
func TestAgentDoor_WrongAudience(t *testing.T) {
	secret := "test-secret"
	p := principal.Principal{
		Sub:    "alice",
		Tenant: "bank-hk-01",
		Roles:  []string{"analyst"},
		CaseID: "case-1",
	}

	// Issue a user token (wrong audience)
	userToken, err := authn.Issue(secret, "b221-api", p, time.Now().Add(10*time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	// Try to parse as delegation token
	_, _, err = authn.ParseDelegation(nil, userToken, secret, []string{"agent-sim"})
	if err == nil {
		t.Error("Expected error for wrong audience")
	}
}

// T4-05: TestAgentDoor_Expired
func TestAgentDoor_Expired(t *testing.T) {
	secret := "test-secret"
	p := principal.Principal{
		Sub:    "alice",
		Tenant: "bank-hk-01",
		Roles:  []string{"analyst"},
		CaseID: "case-1",
	}

	token, err := authn.IssueDelegation(secret, p, "run-1", -1*time.Second)
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(100 * time.Millisecond)

	_, _, err = authn.ParseDelegation(nil, token, secret, []string{"agent-sim"})
	if err == nil {
		t.Error("Expected error for expired token")
	}
}

// T4-06: TestAgentDoor_UnknownActor
func TestAgentDoor_UnknownActor(t *testing.T) {
	secret := "test-secret"
	p := principal.Principal{
		Sub:    "alice",
		Tenant: "bank-hk-01",
		Roles:  []string{"analyst"},
		CaseID: "case-1",
	}

	token, err := authn.IssueDelegation(secret, p, "run-1", 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	// Try to parse with different allowed agents list
	_, _, err = authn.ParseDelegation(nil, token, secret, []string{"evil-agent"})
	if err == nil {
		t.Error("Expected error for unknown actor")
	}
}
