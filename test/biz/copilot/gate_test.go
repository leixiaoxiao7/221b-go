package copilot_test

import (
	"context"
	"testing"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/testkit"
)

// T4-20: TestGate_Uncited
func TestGate_Uncited(t *testing.T) {
	bz := testkit.NewBiz(t)
	ctx := context.Background()

	// Setup case in INVESTIGATING state
	cs := &model.Case{
		ID:       "case-1",
		TenantID: "bank-hk-01",
		State:    model.StateInvestigating,
	}
	bz.Cases.Save(ctx, cs, 0)

	gate := bz.Gate

	finding := model.Finding{
		RunID:    "run-1",
		Typology: "test",
		Claims: []model.Claim{
			{
				Text: "整体呈现分层洗钱特征",
				Refs: []model.Ref{}, // No refs - uncited
			},
		},
	}

	verdict, err := gate.ProposeFinding(ctx, "bank-hk-01", "case-1", finding)
	if err != nil {
		t.Fatal(err)
	}

	if verdict.Accepted {
		t.Error("Expected rejection for uncited claim")
	}

	if len(verdict.Issues) != 1 {
		t.Fatalf("Expected 1 issue, got %d", len(verdict.Issues))
	}

	if verdict.Issues[0].Reason != "CLAIM_UNCITED" {
		t.Errorf("Reason = %q, want CLAIM_UNCITED", verdict.Issues[0].Reason)
	}
	if verdict.Issues[0].ClaimIndex != 0 {
		t.Errorf("ClaimIndex = %d, want 0", verdict.Issues[0].ClaimIndex)
	}
}

// T4-22: TestGate_AmountMismatch
func TestGate_AmountMismatch(t *testing.T) {
	bz := testkit.NewBiz(t)
	ctx := context.Background()

	// Create case with transaction
	cs := &model.Case{
		ID:       "case-1",
		TenantID: "bank-hk-01",
		State:    model.StateInvestigating,
	}
	bz.Cases.Save(ctx, cs, 0)

	// Add transaction edge
	bz.Graph.UpsertEdge(ctx, "bank-hk-01", model.Edge{
		ID:          "txn:t1",
		Kind:        "transacted",
		From:        "acct:HK001",
		To:          "acct:HK002",
		TxnID:       "t1",
		AmountMinor: 5000000, // 50,000.00
		Currency:    "HKD",
	})

	// Add nodes as case members
	bz.Graph.AddCaseMember(ctx, "bank-hk-01", "case-1", "acct:HK001")
	bz.Graph.AddCaseMember(ctx, "bank-hk-01", "case-1", "acct:HK002")

	gate := bz.Gate

	finding := model.Finding{
		RunID:    "run-1",
		Typology: "test",
		Claims: []model.Claim{
			{
				Text: "张伟账户 HK001 向 HK002 转账 HKD 80,000", // Wrong amount!
				Refs: []model.Ref{
					{Kind: "TXN", ID: "t1"},
				},
			},
		},
	}

	verdict, err := gate.ProposeFinding(ctx, "bank-hk-01", "case-1", finding)
	if err != nil {
		t.Fatal(err)
	}

	if verdict.Accepted {
		t.Error("Expected rejection for amount mismatch")
	}

	found := false
	for _, issue := range verdict.Issues {
		if issue.Reason == "CLAIM_AMOUNT_MISMATCH" {
			found = true
			if issue.ClaimIndex != 0 {
				t.Errorf("ClaimIndex = %d, want 0", issue.ClaimIndex)
			}
		}
	}

	if !found {
		t.Error("Expected CLAIM_AMOUNT_MISMATCH issue")
	}
}

// T4-23: TestGate_AmountSumMatch
func TestGate_AmountSumMatch(t *testing.T) {
	bz := testkit.NewBiz(t)
	ctx := context.Background()

	cs := &model.Case{
		ID:       "case-1",
		TenantID: "bank-hk-01",
		State:    model.StateInvestigating,
	}
	bz.Cases.Save(ctx, cs, 0)

	// Add two transactions
	bz.Graph.UpsertEdge(ctx, "bank-hk-01", model.Edge{
		ID:          "txn:t2",
		Kind:        "transacted",
		From:        "acct:HK002",
		To:          "acct:HK003",
		TxnID:       "t2",
		AmountMinor: 2400000, // 24,000
		Currency:    "HKD",
	})

	bz.Graph.UpsertEdge(ctx, "bank-hk-01", model.Edge{
		ID:          "txn:t3",
		Kind:        "transacted",
		From:        "acct:HK002",
		To:          "acct:HK003",
		TxnID:       "t3",
		AmountMinor: 2500000, // 25,000
		Currency:    "HKD",
	})

	bz.Graph.AddCaseMember(ctx, "bank-hk-01", "case-1", "acct:HK002")
	bz.Graph.AddCaseMember(ctx, "bank-hk-01", "case-1", "acct:HK003")

	gate := bz.Gate

	finding := model.Finding{
		RunID:    "run-1",
		Typology: "test",
		Claims: []model.Claim{
			{
				Text: "HK002 在 3 分钟内分两笔共 HKD 49,000 转入 HK003", // Sum matches!
				Refs: []model.Ref{
					{Kind: "TXN", ID: "t2"},
					{Kind: "TXN", ID: "t3"},
				},
			},
		},
	}

	verdict, err := gate.ProposeFinding(ctx, "bank-hk-01", "case-1", finding)
	if err != nil {
		t.Fatal(err)
	}

	if !verdict.Accepted {
		t.Errorf("Expected acceptance, got %d issues: %+v", len(verdict.Issues), verdict.Issues)
	}

	// Check state changed to PENDING_REVIEW
	cs, _ = bz.Cases.Get(ctx, "bank-hk-01", "case-1")
	if cs.State != model.StatePendingReview {
		t.Errorf("State = %s, want PENDING_REVIEW", cs.State)
	}
}

// T4-25: TestGate_AcceptedTransitions
func TestGate_AcceptedTransitions(t *testing.T) {
	bz := testkit.NewBiz(t)
	ctx := context.Background()

	cs := &model.Case{
		ID:       "case-1",
		TenantID: "bank-hk-01",
		State:    model.StateInvestigating,
	}
	bz.Cases.Save(ctx, cs, 0)

	bz.Graph.UpsertEdge(ctx, "bank-hk-01", model.Edge{
		ID:          "txn:t1",
		Kind:        "transacted",
		From:        "acct:HK001",
		To:          "acct:HK002",
		TxnID:       "t1",
		AmountMinor: 5000000,
		Currency:    "HKD",
	})
	bz.Graph.AddCaseMember(ctx, "bank-hk-01", "case-1", "acct:HK001")

	gate := bz.Gate

	finding := model.Finding{
		RunID:    "run-1",
		Typology: "mule",
		Claims: []model.Claim{
			{
				Text: "HK001 于 10:00 向 HK002 转账 HKD 50,000",
				Refs: []model.Ref{{Kind: "TXN", ID: "t1"}},
			},
		},
	}

	verdict, err := gate.ProposeFinding(ctx, "bank-hk-01", "case-1", finding)
	if err != nil {
		t.Fatal(err)
	}

	if !verdict.Accepted {
		t.Errorf("Expected acceptance")
	}

	cs, _ = bz.Cases.Get(ctx, "bank-hk-01", "case-1")
	if cs.State != model.StatePendingReview {
		t.Errorf("State = %s, want PENDING_REVIEW", cs.State)
	}

	// Check finding.accepted event
	events, _ := bz.Events.ListAll(ctx, "bank-hk-01", "case-1")
	foundAccepted := false
	for _, ev := range events {
		if ev.Type == "finding.accepted" {
			foundAccepted = true
		}
	}
	if !foundAccepted {
		t.Error("Expected finding.accepted event")
	}
}

// T4-26: TestGate_RejectedKeepsState
func TestGate_RejectedKeepsState(t *testing.T) {
	bz := testkit.NewBiz(t)
	ctx := context.Background()

	cs := &model.Case{
		ID:       "case-1",
		TenantID: "bank-hk-01",
		State:    model.StateInvestigating,
	}
	bz.Cases.Save(ctx, cs, 0)

	gate := bz.Gate

	finding := model.Finding{
		RunID:    "run-1",
		Typology: "test",
		Claims: []model.Claim{
			{
				Text: "Uncited claim",
				Refs: []model.Ref{}, // Will be rejected
			},
		},
	}

	verdict, err := gate.ProposeFinding(ctx, "bank-hk-01", "case-1", finding)
	if err != nil {
		t.Fatal(err)
	}

	if verdict.Accepted {
		t.Error("Expected rejection")
	}

	cs, _ = bz.Cases.Get(ctx, "bank-hk-01", "case-1")
	if cs.State != model.StateInvestigating {
		t.Errorf("State = %s, want INVESTIGATING (unchanged)", cs.State)
	}

	// Check finding.rejected event
	events, _ := bz.Events.ListAll(ctx, "bank-hk-01", "case-1")
	foundRejected := false
	for _, ev := range events {
		if ev.Type == "finding.rejected" {
			foundRejected = true
		}
	}
	if !foundRejected {
		t.Error("Expected finding.rejected event")
	}
}

// T4-27: TestGate_WrongState
func TestGate_WrongState(t *testing.T) {
	bz := testkit.NewBiz(t)
	ctx := context.Background()

	cs := &model.Case{
		ID:       "case-1",
		TenantID: "bank-hk-01",
		State:    model.StateNew, // Wrong state!
	}
	bz.Cases.Save(ctx, cs, 0)

	gate := bz.Gate

	finding := model.Finding{
		RunID:    "run-1",
		Typology: "test",
		Claims: []model.Claim{
			{Text: "claim", Refs: []model.Ref{{Kind: "NODE", ID: "n1"}}},
		},
	}

	_, err := gate.ProposeFinding(ctx, "bank-hk-01", "case-1", finding)
	if err == nil {
		t.Fatal("Expected error for wrong state")
	}

	if errs.Reason(err) != errs.ReasonIllegalStateTransition {
		t.Errorf("Reason = %s, want %s", errs.Reason(err), errs.ReasonIllegalStateTransition)
	}
}
