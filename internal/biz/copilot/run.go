package copilot

import (
	"context"
	"errors"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

// RunRepo stores agent runs.
type RunRepo interface {
	ActiveByCase(ctx context.Context, tenant, caseID string) (*model.AgentRun, error)
	Get(ctx context.Context, runID string) (*model.AgentRun, error)
	Save(ctx context.Context, r *model.AgentRun) error
}

// AgentRunner starts an agent remotely.
type AgentRunner interface {
	Start(ctx context.Context, run model.AgentRun, delegatedToken, question string) error
}

// CaseRepo provides case CRUD operations.
type CaseRepo interface {
	Get(ctx context.Context, tenant, caseID string) (*model.Case, error)
	Save(ctx context.Context, c *model.Case, expectedVersion int64) error
}

// TxManager provides transactions.
type TxManager interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// EventStore appends audit events.
type EventStore interface {
	Append(ctx context.Context, ev *model.Event) error
}

// TokenIssuer issues delegation tokens.
type TokenIssuer func(runID string) (string, error)

// Copilot orchestrates agent runs and finding validation.
type Copilot struct {
	caseRepo    CaseRepo
	runRepo     RunRepo
	runner      AgentRunner
	eventStore  EventStore
	txm         TxManager
	clock       model.Clock
	idgen       model.IDGen
	issueToken  TokenIssuer
}

// NewCopilot builds a copilot use case.
func NewCopilot(
	caseRepo CaseRepo,
	runRepo RunRepo,
	runner AgentRunner,
	eventStore EventStore,
	txm TxManager,
	clock model.Clock,
	idgen model.IDGen,
	issueToken TokenIssuer,
) *Copilot {
	return &Copilot{
		caseRepo:   caseRepo,
		runRepo:    runRepo,
		runner:     runner,
		eventStore: eventStore,
		txm:        txm,
		clock:      clock,
		idgen:      idgen,
		issueToken: issueToken,
	}
}

// StartInvestigation begins an agent-driven investigation.
func (c *Copilot) StartInvestigation(ctx context.Context, tenant, caseID, question string) (*model.AgentRun, error) {
	// Check if there's already an active run
	existing, err := c.runRepo.ActiveByCase(ctx, tenant, caseID)
	if err != nil && !errors.Is(err, errs.ErrCaseNotFound) {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}

	// Get case and check state
	cs, err := c.caseRepo.Get(ctx, tenant, caseID)
	if err != nil {
		return nil, err
	}
	if cs.State != model.StateNew {
		return nil, errs.ErrIllegalStateTransition
	}

	// Create run
	now := c.clock.Now()
	run := &model.AgentRun{
		RunID:     c.idgen.New("run"),
		CaseID:    caseID,
		ThreadID:  caseID,
		Status:    "accepted",
		StartedBy: "system", // VERIFY: should this come from principal?
		StartedAt: now,
	}

	var token string
	err = c.txm.InTx(ctx, func(txCtx context.Context) error {
		// Transition to INVESTIGATING
		cs.State = model.StateInvestigating
		cs.UpdatedAt = now
		if err := c.caseRepo.Save(txCtx, cs, cs.Version); err != nil {
			return err
		}

		// Save run
		if err := c.runRepo.Save(txCtx, run); err != nil {
			return err
		}

		// Append event
		return c.eventStore.Append(txCtx, &model.Event{
			TenantID: tenant,
			CaseID:   caseID,
			Type:     "agent.run_started",
			ActorSub: "system",
			ActorAct: "",
			Payload: map[string]any{
				"run_id": run.RunID,
			},
			Ephemeral: false,
			At:        now,
		})
	})
	if err != nil {
		return nil, err
	}

	// Issue delegation token
	token, err = c.issueToken(run.RunID)
	if err != nil {
		return nil, err
	}

	// Start agent
	if err := c.runner.Start(ctx, *run, token, question); err != nil {
		// Compensation: revert to NEW
		_ = c.compensate(ctx, tenant, caseID, run.RunID)
		return nil, errs.ErrAgentUnavailable
	}

	return run, nil
}

func (c *Copilot) compensate(ctx context.Context, tenant, caseID, runID string) error {
	return c.txm.InTx(ctx, func(txCtx context.Context) error {
		cs, err := c.caseRepo.Get(txCtx, tenant, caseID)
		if err != nil {
			return err
		}
		cs.State = model.StateNew
		cs.UpdatedAt = c.clock.Now()
		if err := c.caseRepo.Save(txCtx, cs, cs.Version); err != nil {
			return err
		}
		return c.eventStore.Append(txCtx, &model.Event{
			TenantID: tenant,
			CaseID:   caseID,
			Type:     "agent.run_failed",
			ActorSub: "system",
			ActorAct: "",
			Payload: map[string]any{
				"run_id": runID,
			},
			Ephemeral: false,
			At:        c.clock.Now(),
		})
	})
}
