package copilot_test

import (
	"context"
	"errors"
	"testing"

	"github.com/leixiaoxiao7/221b-go/internal/biz/copilot"
	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/testkit"
)

type fakeRunner struct {
	fail bool
}

func (f *fakeRunner) Start(ctx context.Context, run model.AgentRun, token, question string) error {
	if f.fail {
		return errors.New("agent unavailable")
	}
	return nil
}

// T4-30: TestStart_ThreadIDIsCaseID
func TestStart_ThreadIDIsCaseID(t *testing.T) {
	bz := testkit.NewBiz(t)
	ctx := context.Background()

	cs := &model.Case{
		ID:       "case-1",
		TenantID: "bank-hk-01",
		State:    model.StateNew,
	}
	bz.Cases.Save(ctx, cs, 0)

	runner := &fakeRunner{}
	copilot := copilot.NewCopilot(
		bz.Cases,
		bz.Runs,
		runner,
		bz.Events,
		bz.TxManager,
		bz.Clock,
		bz.IDs,
		func(runID string) (string, error) { return "token-" + runID, nil },
	)

	run, err := copilot.StartInvestigation(ctx, "bank-hk-01", "case-1", "investigate")
	if err != nil {
		t.Fatal(err)
	}

	if run.ThreadID != "case-1" {
		t.Errorf("ThreadID = %q, want case-1", run.ThreadID)
	}

	if run.CaseID != "case-1" {
		t.Errorf("CaseID = %q, want case-1", run.CaseID)
	}

	if run.RunID == "" {
		t.Error("RunID should not be empty")
	}

	// Check state transition
	cs, _ = bz.Cases.Get(ctx, "bank-hk-01", "case-1")
	if cs.State != model.StateInvestigating {
		t.Errorf("State = %s, want INVESTIGATING", cs.State)
	}

	// Check event
	events, _ := bz.Store.ListAll(ctx, "bank-hk-01", "case-1")
	foundStart := false
	for _, ev := range events {
		if ev.Type == "agent.run_started" {
			foundStart = true
		}
	}
	if !foundStart {
		t.Error("Expected agent.run_started event")
	}
}

// T4-31: TestStart_IdempotentActiveRun
func TestStart_IdempotentActiveRun(t *testing.T) {
	bz := testkit.NewBiz(t)
	ctx := context.Background()

	cs := &model.Case{
		ID:       "case-1",
		TenantID: "bank-hk-01",
		State:    model.StateNew,
	}
	bz.Cases.Save(ctx, cs, 0)

	callCount := 0
	runner := &fakeRunner{}
	copilot := copilot.NewCopilot(
		bz.Cases,
		bz.Runs,
		runner,
		bz.Events,
		bz.TxManager,
		bz.Clock,
		bz.IDs,
		func(runID string) (string, error) {
			callCount++
			return "token-" + runID, nil
		},
	)

	run1, err := copilot.StartInvestigation(ctx, "bank-hk-01", "case-1", "investigate")
	if err != nil {
		t.Fatal(err)
	}

	run2, err := copilot.StartInvestigation(ctx, "bank-hk-01", "case-1", "investigate")
	if err != nil {
		t.Fatal(err)
	}

	if run1.RunID != run2.RunID {
		t.Errorf("Expected same run_id, got %q and %q", run1.RunID, run2.RunID)
	}

	if callCount != 1 {
		t.Errorf("Runner called %d times, want 1", callCount)
	}
}

// T4-32: TestStart_AgentUnavailableCompensates
func TestStart_AgentUnavailableCompensates(t *testing.T) {
	bz := testkit.NewBiz(t)
	ctx := context.Background()

	cs := &model.Case{
		ID:       "case-1",
		TenantID: "bank-hk-01",
		State:    model.StateNew,
	}
	bz.Cases.Save(ctx, cs, 0)

	runner := &fakeRunner{fail: true}
	copilot := copilot.NewCopilot(
		bz.Cases,
		bz.Runs,
		runner,
		bz.Events,
		bz.TxManager,
		bz.Clock,
		bz.IDs,
		func(runID string) (string, error) { return "token-" + runID, nil },
	)

	_, err := copilot.StartInvestigation(ctx, "bank-hk-01", "case-1", "investigate")
	if err == nil {
		t.Fatal("Expected error for agent unavailable")
	}

	if errs.Reason(err) != errs.ReasonAgentUnavailable {
		t.Errorf("Reason = %s, want %s", errs.Reason(err), errs.ReasonAgentUnavailable)
	}

	// Check state reverted to NEW
	cs, _ = bz.Cases.Get(ctx, "bank-hk-01", "case-1")
	if cs.State != model.StateNew {
		t.Errorf("State = %s, want NEW (compensated)", cs.State)
	}

	// Check for agent.run_failed event
	events, _ := bz.Store.ListAll(ctx, "bank-hk-01", "case-1")
	foundFailed := false
	for _, ev := range events {
		if ev.Type == "agent.run_failed" {
			foundFailed = true
		}
	}
	if !foundFailed {
		t.Error("Expected agent.run_failed event")
	}
}
