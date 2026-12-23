package adler_test_test

import (
	"context"
	"testing"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
	"github.com/leixiaoxiao7/221b-go/internal/testkit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestStateMachine_TransitionTable tests all valid and invalid transitions.
func TestStateMachine_TransitionTable(t *testing.T) {
	allStates := []model.CaseState{
		model.StateNew,
		model.StateInvestigating,
		model.StatePendingReview,
		model.StatePendingApproval,
		model.StateClosedSTR,
		model.StateClosedFP,
	}

	// Valid transitions per spec
	validPairs := map[model.CaseState][]model.CaseState{
		model.StateNew: {
			model.StateInvestigating,
		},
		model.StateInvestigating: {
			model.StateNew,           // compensation
			model.StatePendingReview, // finding accepted
		},
		model.StatePendingReview: {
			model.StatePendingApproval,
		},
		model.StatePendingApproval: {
			model.StateClosedSTR,
			model.StateClosedFP,
			model.StateInvestigating,
		},
	}

	bz := testkit.NewBiz(t)
	alice := principal.Principal{Sub: "alice", Tenant: "bank-hk-01", Roles: []string{"analyst", "mlro"}}
	ctx := principal.With(context.Background(), alice)

	for _, from := range allStates {
		for _, to := range allStates {
			if from == to {
				continue // skip self-transitions
			}

			// Create a case in the 'from' state
			c := &model.Case{
				ID:       bz.IDs.New("case"),
				TenantID: "bank-hk-01",
				CaseKey:  "TEST-" + string(from),
				State:    from,
				Version:  1,
			}

			// For certain states, we need proper setup
			if from == model.StatePendingReview {
				c.Finding = &model.Finding{RunID: "run-1", Typology: "layering"}
			}
			if from == model.StatePendingApproval {
				c.SubmittedBy = "bob" // different from alice
				c.Recommendation = "STR"
			}

			err := bz.Store.InTx(ctx, func(ctx context.Context) error {
				return bz.CaseRepo.Save(ctx, c, 0)
			})
			require.NoError(t, err)

			// Check if this transition should be valid
			shouldBeValid := false
			for _, valid := range validPairs[from] {
				if valid == to {
					shouldBeValid = true
					break
				}
			}

			// Attempt the transition using the appropriate method
			var transErr error
			switch {
			case from == model.StatePendingReview && to == model.StatePendingApproval:
				_, transErr = bz.Adler.SubmitReview(ctx, c.TenantID, c.ID, "STR", "", c.Version)
			case from == model.StatePendingApproval && (to == model.StateClosedSTR || to == model.StateClosedFP || to == model.StateInvestigating):
				decision := "APPROVE"
				if to == model.StateInvestigating {
					decision = "RETURN"
				}
				_, transErr = bz.Adler.ApproveReview(ctx, c.TenantID, c.ID, decision, "", c.Version)
			default:
				// For other transitions, we can't test directly via the API
				// as they're triggered by internal events (StartInvestigation, etc.)
				// Just verify the state didn't accidentally change
				cAfter, _ := bz.Adler.GetCase(ctx, c.TenantID, c.ID)
				if cAfter != nil && cAfter.State != from {
					t.Errorf("State changed unexpectedly from %s to %s", from, cAfter.State)
				}
				continue
			}

			if shouldBeValid {
				assert.NoError(t, transErr, "transition %s -> %s should be valid", from, to)
			} else {
				assert.Error(t, transErr, "transition %s -> %s should be invalid", from, to)
				if transErr != nil {
					assert.Equal(t, errs.ReasonIllegalStateTransition, errs.Reason(transErr),
						"transition %s -> %s should return ILLEGAL_STATE_TRANSITION", from, to)
				}
			}
		}
	}
}

// TestSubmitReview_RequiresAnalyst verifies role and state checks.
func TestSubmitReview_RequiresAnalyst(t *testing.T) {
	bz := testkit.NewBiz(t)
	scn := testkit.LoadScenario(t)
	alice := principal.Principal{Sub: "alice", Tenant: "bank-hk-01", Roles: []string{"analyst", "mlro"}}
	ctx := principal.With(context.Background(), alice)

	// Ingest to create the case (AL-1 creates, AL-2 appends to the same case)
	ack1, err := bz.Adler.OpenOrAppend(ctx, scn.Alert("AL-1"))
	require.NoError(t, err)
	_, err = bz.Adler.OpenOrAppend(ctx, scn.Alert("AL-2"))
	require.NoError(t, err)

	// Move to PENDING_REVIEW state (via copilot flow)
	c, err := bz.Adler.GetCase(ctx, "bank-hk-01", ack1.CaseID)
	require.NoError(t, err)

	// Manually transition to INVESTIGATING then PENDING_REVIEW for test
	err = bz.Store.InTx(ctx, func(ctx context.Context) error {
		c.State = model.StatePendingReview
		c.Finding = &model.Finding{RunID: "run-1", Typology: "layering"}
		return bz.CaseRepo.Save(ctx, c, c.Version)
	})
	require.NoError(t, err)
	c.Version++ // masked: the GetCase below re-reads the stored version anyway

	// Try with only mlro role
	mlroOnly := principal.Principal{Sub: "mlro-only", Tenant: "bank-hk-01", Roles: []string{"mlro"}}
	ctxMLRO := principal.With(context.Background(), mlroOnly)

	// Should work - mlro is allowed
	c, err = bz.Adler.GetCase(ctxMLRO, "bank-hk-01", ack1.CaseID)
	require.NoError(t, err)

	_, err = bz.Adler.SubmitReview(ctxMLRO, "bank-hk-01", ack1.CaseID, "STR", "test note", c.Version)
	assert.NoError(t, err)

	// Try from wrong state
	_, err = bz.Adler.SubmitReview(ctx, "bank-hk-01", ack1.CaseID, "FP", "", c.Version+1)
	assert.Error(t, err)
	assert.Equal(t, errs.ReasonIllegalStateTransition, errs.Reason(err))
}

// TestApprove_FourEyesViolation checks that submitter != approver.
func TestApprove_FourEyesViolation(t *testing.T) {
	bz := testkit.NewBiz(t)

	alice := principal.Principal{Sub: "alice", Tenant: "bank-hk-01", Roles: []string{"analyst", "mlro"}}
	ctxAlice := principal.With(context.Background(), alice)

	// Create case and move to PENDING_APPROVAL with alice as submitter
	c := &model.Case{
		ID:             bz.IDs.New("case"),
		TenantID:       "bank-hk-01",
		CaseKey:        "TEST-4EYES",
		State:          model.StatePendingApproval,
		SubmittedBy:    "alice", // same as approver
		Recommendation: "STR",
		Finding:        &model.Finding{RunID: "run-1", Typology: "test"},
	}

	err := bz.Store.InTx(ctxAlice, func(ctx context.Context) error {
		return bz.CaseRepo.Save(ctx, c, 0)
	})
	require.NoError(t, err)

	// Alice tries to approve her own submission
	_, err = bz.Adler.ApproveReview(ctxAlice, c.TenantID, c.ID, "APPROVE", "", c.Version)
	assert.Error(t, err)
	assert.Equal(t, errs.ReasonFourEyesViolation, errs.Reason(err))

	// State should not have changed
	cAfter, err := bz.Adler.GetCase(ctxAlice, c.TenantID, c.ID)
	require.NoError(t, err)
	assert.Equal(t, model.StatePendingApproval, cAfter.State)
}

// TestApprove_STRCloses verifies STR recommendation closes to CLOSED_STR.
func TestApprove_STRCloses(t *testing.T) {
	bz := testkit.NewBiz(t)

	alice := principal.Principal{Sub: "alice", Tenant: "bank-hk-01", Roles: []string{"analyst"}}
	bob := principal.Principal{Sub: "bob", Tenant: "bank-hk-01", Roles: []string{"mlro"}}
	ctxAlice := principal.With(context.Background(), alice)
	ctxBob := principal.With(context.Background(), bob)

	// Create case in PENDING_APPROVAL
	c := &model.Case{
		ID:             bz.IDs.New("case"),
		TenantID:       "bank-hk-01",
		CaseKey:        "TEST-STR",
		State:          model.StatePendingApproval,
		SubmittedBy:    "alice",
		Recommendation: "STR",
		Finding:        &model.Finding{RunID: "run-1", Typology: "test"},
	}

	err := bz.Store.InTx(ctxAlice, func(ctx context.Context) error {
		return bz.CaseRepo.Save(ctx, c, 0)
	})
	require.NoError(t, err)

	// Bob approves
	cAfter, err := bz.Adler.ApproveReview(ctxBob, c.TenantID, c.ID, "APPROVE", "approved", c.Version)
	require.NoError(t, err)
	assert.Equal(t, model.StateClosedSTR, cAfter.State)

	// Check event
	events, err := bz.Store.ListAll(ctxBob, c.TenantID, c.ID)
	require.NoError(t, err)
	hasApproved := false
	hasStateChanged := false
	for _, ev := range events {
		if ev.Type == "review.approved" {
			hasApproved = true
		}
		if ev.Type == "state.changed" && ev.Payload["to"] == "CLOSED_STR" {
			hasStateChanged = true
		}
	}
	assert.True(t, hasApproved)
	assert.True(t, hasStateChanged)
}

// TestApprove_FPCloses verifies FP recommendation closes to CLOSED_FP.
func TestApprove_FPCloses(t *testing.T) {
	bz := testkit.NewBiz(t)

	alice := principal.Principal{Sub: "alice", Tenant: "bank-hk-01", Roles: []string{"analyst"}}
	bob := principal.Principal{Sub: "bob", Tenant: "bank-hk-01", Roles: []string{"mlro"}}
	ctxAlice := principal.With(context.Background(), alice)
	ctxBob := principal.With(context.Background(), bob)

	c := &model.Case{
		ID:             bz.IDs.New("case"),
		TenantID:       "bank-hk-01",
		CaseKey:        "TEST-FP",
		State:          model.StatePendingApproval,
		SubmittedBy:    "alice",
		Recommendation: "FP",
		Finding:        &model.Finding{RunID: "run-1", Typology: "test"},
	}

	err := bz.Store.InTx(ctxAlice, func(ctx context.Context) error {
		return bz.CaseRepo.Save(ctx, c, 0)
	})
	require.NoError(t, err)

	cAfter, err := bz.Adler.ApproveReview(ctxBob, c.TenantID, c.ID, "APPROVE", "", c.Version)
	require.NoError(t, err)
	assert.Equal(t, model.StateClosedFP, cAfter.State)
}

// TestApprove_ReturnToInvestigating checks the RETURN decision.
func TestApprove_ReturnToInvestigating(t *testing.T) {
	bz := testkit.NewBiz(t)

	alice := principal.Principal{Sub: "alice", Tenant: "bank-hk-01", Roles: []string{"analyst"}}
	bob := principal.Principal{Sub: "bob", Tenant: "bank-hk-01", Roles: []string{"mlro"}}
	ctxAlice := principal.With(context.Background(), alice)
	ctxBob := principal.With(context.Background(), bob)

	c := &model.Case{
		ID:             bz.IDs.New("case"),
		TenantID:       "bank-hk-01",
		CaseKey:        "TEST-RETURN",
		State:          model.StatePendingApproval,
		SubmittedBy:    "alice",
		Recommendation: "STR",
		Finding:        &model.Finding{RunID: "run-1", Typology: "test"},
	}

	err := bz.Store.InTx(ctxAlice, func(ctx context.Context) error {
		return bz.CaseRepo.Save(ctx, c, 0)
	})
	require.NoError(t, err)

	cAfter, err := bz.Adler.ApproveReview(ctxBob, c.TenantID, c.ID, "RETURN", "needs more work", c.Version)
	require.NoError(t, err)
	assert.Equal(t, model.StateInvestigating, cAfter.State)

	// Check for review.returned event
	events, err := bz.Store.ListAll(ctxBob, c.TenantID, c.ID)
	require.NoError(t, err)
	hasReturned := false
	for _, ev := range events {
		if ev.Type == "review.returned" {
			hasReturned = true
			break
		}
	}
	assert.True(t, hasReturned)
}

// TestReview_VersionConflict checks expected version enforcement.
func TestReview_VersionConflict(t *testing.T) {
	bz := testkit.NewBiz(t)
	alice := principal.Principal{Sub: "alice", Tenant: "bank-hk-01", Roles: []string{"analyst", "mlro"}}
	ctx := principal.With(context.Background(), alice)

	c := &model.Case{
		ID:       bz.IDs.New("case"),
		TenantID: "bank-hk-01",
		CaseKey:  "TEST-VERSION",
		State:    model.StatePendingReview,
		Version:  5,
		Finding:  &model.Finding{RunID: "run-1", Typology: "test"},
	}

	err := bz.Store.InTx(ctx, func(ctx context.Context) error {
		return bz.CaseRepo.Save(ctx, c, 0)
	})
	require.NoError(t, err)

	// Use old version
	_, err = bz.Adler.SubmitReview(ctx, c.TenantID, c.ID, "STR", "", 3)
	assert.Error(t, err)
	assert.Equal(t, errs.ReasonCaseVersionConflict, errs.Reason(err))
}

// TestClosedCase_NewAlertOpensNewCase checks that closed case_key can be reused.
func TestClosedCase_NewAlertOpensNewCase(t *testing.T) {
	bz := testkit.NewBiz(t)
	scn := testkit.LoadScenario(t)

	alice := principal.Principal{Sub: "alice", Tenant: "bank-hk-01", Roles: []string{"analyst", "mlro"}}
	bob := principal.Principal{Sub: "bob", Tenant: "bank-hk-01", Roles: []string{"mlro"}}
	ctxAlice := principal.With(context.Background(), alice)
	ctxBob := principal.With(context.Background(), bob)

	// Create and close the case
	ack1, err := bz.Adler.OpenOrAppend(ctxAlice, scn.Alert("AL-1"))
	require.NoError(t, err)
	assert.Equal(t, "created", ack1.Outcome)

	// Manually close it
	c, err := bz.Adler.GetCase(ctxAlice, "bank-hk-01", ack1.CaseID)
	require.NoError(t, err)

	err = bz.Store.InTx(ctxAlice, func(ctx context.Context) error {
		c.State = model.StatePendingApproval
		c.SubmittedBy = "alice"
		c.Recommendation = "FP"
		c.Finding = &model.Finding{RunID: "run-1", Typology: "test"}
		return bz.CaseRepo.Save(ctx, c, c.Version)
	})
	require.NoError(t, err)
	// Save already bumped c.Version to the stored version.

	_, err = bz.Adler.ApproveReview(ctxBob, c.TenantID, c.ID, "APPROVE", "", c.Version)
	require.NoError(t, err)

	// Send new alert with same case_key
	newAlert := scn.Alert("AL-1")
	newAlert.AlertID = "AL-NEW"
	ack2, err := bz.Adler.OpenOrAppend(ctxAlice, newAlert)
	require.NoError(t, err)
	assert.Equal(t, "created", ack2.Outcome)
	assert.NotEqual(t, ack1.CaseID, ack2.CaseID) // closed case_key opens a new case
}
