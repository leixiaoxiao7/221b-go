package adler

import (
	"context"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

// validTransitions table-driven state machine: from -> []to
var validTransitions = map[model.CaseState][]model.CaseState{
	model.StateNew: {
		model.StateInvestigating,
	},
	model.StateInvestigating: {
		model.StateNew,            // compensation on agent failure
		model.StatePendingReview,  // finding accepted
	},
	model.StatePendingReview: {
		model.StatePendingApproval, // review submitted
	},
	model.StatePendingApproval: {
		model.StateClosedSTR,
		model.StateClosedFP,
		model.StateInvestigating, // review returned
	},
}

// CanTransition checks if transition from -> to is valid.
func canTransition(from, to model.CaseState) bool {
	allowed, ok := validTransitions[from]
	if !ok {
		return false
	}
	for _, a := range allowed {
		if a == to {
			return true
		}
	}
	return false
}

// transition changes case state, saves it, and appends the event.
func (u *Usecase) transition(ctx context.Context, c *model.Case, to model.CaseState, reason string) error {
	if !canTransition(c.State, to) {
		return errs.IllegalStateTransition()
	}
	from := c.State
	c.State = to
	c.UpdatedAt = u.clock.Now().UTC()

	if err := u.cases.Save(ctx, c, c.Version); err != nil {
		return err
	}

	sub, act := actor(ctx)
	return u.append(ctx, c, "state.changed", sub, act, c.UpdatedAt, map[string]any{
		"from":   string(from),
		"to":     string(to),
		"reason": reason,
	})
}

// SubmitReview moves case from PENDING_REVIEW -> PENDING_APPROVAL.
func (u *Usecase) SubmitReview(ctx context.Context, tenant, caseID, recommendation, note string, expectedVersion int64) (*model.Case, error) {
	p, ok := principal.From(ctx)
	if !ok || (!p.Has("analyst") && !p.Has("mlro")) {
		return nil, errs.RoleRequired()
	}

	var c *model.Case
	err := u.tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		c, err = u.cases.Get(ctx, tenant, caseID)
		if err != nil {
			return err
		}

		if c.State != model.StatePendingReview {
			return errs.IllegalStateTransition()
		}

		if c.Version != expectedVersion {
			return errs.CaseVersionConflict()
		}

		c.SubmittedBy = p.Sub
		c.Recommendation = recommendation
		c.UpdatedAt = u.clock.Now().UTC()

		if err := u.cases.Save(ctx, c, expectedVersion); err != nil {
			return err
		}

		sub, act := actor(ctx)
		if err := u.append(ctx, c, "review.submitted", sub, act, c.UpdatedAt, map[string]any{
			"recommendation": recommendation,
			"note":           note,
		}); err != nil {
			return err
		}

		return u.transition(ctx, c, model.StatePendingApproval, "review submitted")
	})

	return c, err
}

// ApproveReview handles APPROVE or RETURN decisions.
func (u *Usecase) ApproveReview(ctx context.Context, tenant, caseID, decision, note string, expectedVersion int64) (*model.Case, error) {
	p, ok := principal.From(ctx)
	if !ok || !p.Has("mlro") {
		return nil, errs.RoleRequired()
	}

	var c *model.Case
	err := u.tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		c, err = u.cases.Get(ctx, tenant, caseID)
		if err != nil {
			return err
		}

		if c.State != model.StatePendingApproval {
			return errs.IllegalStateTransition()
		}

		if c.Version != expectedVersion {
			return errs.CaseVersionConflict()
		}

		// Four-eyes principle: approver must be different from submitter
		if c.SubmittedBy == p.Sub {
			return errs.FourEyesViolation()
		}

		sub, act := actor(ctx)
		now := u.clock.Now().UTC()

		if decision == "APPROVE" {
			// Move to terminal state based on recommendation
			eventType := "review.approved"
			var targetState model.CaseState
			if c.Recommendation == "STR" {
				targetState = model.StateClosedSTR
			} else {
				targetState = model.StateClosedFP
			}

			if err := u.append(ctx, c, eventType, sub, act, now, map[string]any{
				"decision": decision,
				"note":     note,
			}); err != nil {
				return err
			}

			return u.transition(ctx, c, targetState, "review approved")
		} else if decision == "RETURN" {
			if err := u.append(ctx, c, "review.returned", sub, act, now, map[string]any{
				"decision": decision,
				"note":     note,
			}); err != nil {
				return err
			}

			return u.transition(ctx, c, model.StateInvestigating, "review returned")
		}

		return errs.InvalidArgument("decision must be APPROVE or RETURN")
	})

	return c, err
}
