package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"

	"github.com/leixiaoxiao7/221b-go/internal/biz/copilot"
	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/data/postgres"
)

// runRepo implements copilot.RunRepo with PostgreSQL storage.
type runRepo struct {
	d  *data.Data
	tx postgres.TxManager
}

// NewRunRepo creates an agent run repository.
func NewRunRepo(d *data.Data, tx postgres.TxManager) copilot.RunRepo {
	return &runRepo{d: d, tx: tx}
}

func (r *runRepo) inTx(ctx context.Context, fn func(context.Context) error) error {
	if data.TxFromContext(ctx) != nil {
		return fn(ctx)
	}
	return r.tx.InTx(ctx, fn)
}

// ActiveByCase retrieves the active agent run for a case.
// Returns ErrCaseNotFound if no active run exists.
func (r *runRepo) ActiveByCase(ctx context.Context, tenant, caseID string) (*model.AgentRun, error) {
	var run *model.AgentRun

	err := r.inTx(ctx, func(ctx context.Context) error {
		query := `
			SELECT run_id, case_id, thread_id, status, started_by, started_at
			FROM agent_runs
			WHERE tenant_id = $1 AND case_id = $2 AND status IN ('accepted', 'running')
			ORDER BY started_at DESC
			LIMIT 1
		`
		row := r.d.GetExecutor(ctx).QueryRowContext(ctx, query, tenant, caseID)

		var ar model.AgentRun
		var threadID sql.NullString
		err := row.Scan(&ar.RunID, &ar.CaseID, &threadID, &ar.Status, &ar.StartedBy, &ar.StartedAt)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return errs.ErrCaseNotFound
			}
			return fmt.Errorf("active by case: %w", err)
		}

		ar.ThreadID = threadID.String
		run = &ar
		return nil
	})

	return run, err
}

// Get retrieves an agent run by ID.
func (r *runRepo) Get(ctx context.Context, runID string) (*model.AgentRun, error) {
	var run *model.AgentRun

	err := r.inTx(ctx, func(ctx context.Context) error {
		query := `
			SELECT run_id, case_id, thread_id, status, started_by, started_at
			FROM agent_runs
			WHERE run_id = $1
		`
		row := r.d.GetExecutor(ctx).QueryRowContext(ctx, query, runID)

		var ar model.AgentRun
		var threadID sql.NullString
		err := row.Scan(&ar.RunID, &ar.CaseID, &threadID, &ar.Status, &ar.StartedBy, &ar.StartedAt)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return errs.ErrCaseNotFound
			}
			return fmt.Errorf("get run: %w", err)
		}

		ar.ThreadID = threadID.String
		run = &ar
		return nil
	})

	return run, err
}

// Save persists an agent run. Inserts if new, updates if exists.
func (r *runRepo) Save(ctx context.Context, run *model.AgentRun) error {
	return r.inTx(ctx, func(ctx context.Context) error {
		// Check if run exists
		var exists bool
		err := r.d.GetExecutor(ctx).QueryRowContext(ctx,
			"SELECT EXISTS(SELECT 1 FROM agent_runs WHERE run_id = $1)", run.RunID).Scan(&exists)
		if err != nil {
			return fmt.Errorf("check run existence: %w", err)
		}

		if !exists {
			return r.insert(ctx, run)
		}

		return r.update(ctx, run)
	})
}

func (r *runRepo) insert(ctx context.Context, run *model.AgentRun) error {
	// Get tenant_id from case
	var tenantID string
	err := r.d.GetExecutor(ctx).QueryRowContext(ctx,
		"SELECT tenant_id FROM cases WHERE case_id = $1", run.CaseID).Scan(&tenantID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errs.ErrCaseNotFound
		}
		return fmt.Errorf("get tenant from case: %w", err)
	}

	query := `
		INSERT INTO agent_runs (
			run_id, tenant_id, case_id, thread_id, status, started_by, started_at, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`
	_, err = r.d.GetExecutor(ctx).ExecContext(ctx, query,
		run.RunID, tenantID, run.CaseID, nullString(run.ThreadID),
		run.Status, run.StartedBy, run.StartedAt,
	)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return fmt.Errorf("run already exists: %s", run.RunID)
		}
		return fmt.Errorf("insert run: %w", err)
	}

	return nil
}

func (r *runRepo) update(ctx context.Context, run *model.AgentRun) error {
	query := `
		UPDATE agent_runs
		SET status = $1, thread_id = $2, updated_at = CURRENT_TIMESTAMP
		WHERE run_id = $3
	`
	result, err := r.d.GetExecutor(ctx).ExecContext(ctx, query,
		run.Status, nullString(run.ThreadID), run.RunID,
	)
	if err != nil {
		return fmt.Errorf("update run: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if rows == 0 {
		return errs.ErrCaseNotFound
	}

	return nil
}

// nullString is defined in case_repo.go to avoid duplication
