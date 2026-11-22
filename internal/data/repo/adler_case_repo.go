package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/lib/pq"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/data/postgres"
)

// AdlerCaseRepo implements adler.CaseRepo with full aggregate root support.
// It stores Case along with its child entities: Evidence, Alerts (via audit_events).
type AdlerCaseRepo struct {
	d  *data.Data
	tx postgres.TxManager
}

// NewAdlerCaseRepo creates the adler case repository.
// Returns concrete type to allow access to all interface methods.
func NewAdlerCaseRepo(d *data.Data, tx postgres.TxManager) *AdlerCaseRepo {
	return &AdlerCaseRepo{d: d, tx: tx}
}

func (r *AdlerCaseRepo) inTx(ctx context.Context, fn func(context.Context) error) error {
	if data.TxFromContext(ctx) != nil {
		return fn(ctx)
	}
	return r.tx.InTx(ctx, fn)
}

// FindOpenByKey finds an open case by tenant and case key.
func (r *AdlerCaseRepo) FindOpenByKey(ctx context.Context, tenant, caseKey string) (*model.Case, error) {
	var out *model.Case
	err := r.inTx(ctx, func(ctx context.Context) error {
		query := `
			SELECT case_id, tenant_id, state, version,
			       submitted_by, risk_suggestion, created_at, updated_at
			FROM cases
			WHERE tenant_id = $1 AND external_case_ref = $2 AND state NOT IN ('CLOSED_STR', 'CLOSED_FP', 'done')
			LIMIT 1
		`
		row := r.d.GetExecutor(ctx).QueryRowContext(ctx, query, tenant, caseKey)

		var c model.Case
		var submittedBy, recommendation sql.NullString
		err := row.Scan(
			&c.ID, &c.TenantID, &c.State, &c.Version,
			&submittedBy, &recommendation, &c.CreatedAt, &c.UpdatedAt,
		)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return errs.ErrCaseNotFound
			}
			return fmt.Errorf("find open case by key: %w", err)
		}

		c.CaseKey = caseKey
		c.SubmittedBy = submittedBy.String
		c.Recommendation = recommendation.String

		// Load evidence
		if err := r.loadEvidence(ctx, &c); err != nil {
			return err
		}

		out = &c
		return nil
	})
	return out, err
}

// Get retrieves a case by ID and tenant.
func (r *AdlerCaseRepo) Get(ctx context.Context, tenant, caseID string) (*model.Case, error) {
	var out *model.Case
	err := r.inTx(ctx, func(ctx context.Context) error {
		query := `
			SELECT case_id, tenant_id, external_case_ref, state, version,
			       submitted_by, risk_suggestion, created_at, updated_at
			FROM cases
			WHERE tenant_id = $1 AND case_id = $2
		`
		row := r.d.GetExecutor(ctx).QueryRowContext(ctx, query, tenant, caseID)

		var c model.Case
		var caseKey, submittedBy, recommendation sql.NullString
		err := row.Scan(
			&c.ID, &c.TenantID, &caseKey, &c.State, &c.Version,
			&submittedBy, &recommendation, &c.CreatedAt, &c.UpdatedAt,
		)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return errs.ErrCaseNotFound
			}
			return fmt.Errorf("get case: %w", err)
		}

		c.CaseKey = caseKey.String
		c.SubmittedBy = submittedBy.String
		c.Recommendation = recommendation.String

		// Load evidence
		if err := r.loadEvidence(ctx, &c); err != nil {
			return err
		}

		out = &c
		return nil
	})
	return out, err
}

// Save persists the case aggregate root (case + evidence) within a transaction.
// It uses optimistic locking via expectedVersion.
func (r *AdlerCaseRepo) Save(ctx context.Context, c *model.Case, expectedVersion int64) error {
	return r.inTx(ctx, func(ctx context.Context) error {
		// Check if case exists
		var exists bool
		err := r.d.GetExecutor(ctx).QueryRowContext(ctx,
			"SELECT EXISTS(SELECT 1 FROM cases WHERE case_id = $1)", c.ID).Scan(&exists)
		if err != nil {
			return fmt.Errorf("check case existence: %w", err)
		}

		if !exists {
			// Insert new case
			return r.insert(ctx, c)
		}

		// Update existing case with version check
		return r.update(ctx, c, expectedVersion)
	})
}

func (r *AdlerCaseRepo) insert(ctx context.Context, c *model.Case) error {
	query := `
		INSERT INTO cases (
			case_id, tenant_id, external_case_ref, state, version,
			submitted_by, risk_suggestion, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`
	_, err := r.d.GetExecutor(ctx).ExecContext(ctx, query,
		c.ID, c.TenantID, c.CaseKey, c.State, c.Version,
		nullString(c.SubmittedBy), nullString(c.Recommendation),
		c.CreatedAt, c.UpdatedAt,
	)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return errs.ErrCaseAlreadyExists
		}
		return fmt.Errorf("insert case: %w", err)
	}

	// Insert evidence
	return r.saveEvidence(ctx, c)
}

func (r *AdlerCaseRepo) update(ctx context.Context, c *model.Case, expectedVersion int64) error {
	query := `
		UPDATE cases
		SET state = $1, submitted_by = $2, risk_suggestion = $3, updated_at = $4, version = $5
		WHERE case_id = $6 AND tenant_id = $7 AND version = $8
	`
	result, err := r.d.GetExecutor(ctx).ExecContext(ctx, query,
		c.State, nullString(c.SubmittedBy), nullString(c.Recommendation), c.UpdatedAt, c.Version,
		c.ID, c.TenantID, expectedVersion,
	)
	if err != nil {
		return fmt.Errorf("update case: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if rows == 0 {
		return errs.ErrVersionConflict
	}

	// Update evidence
	return r.saveEvidence(ctx, c)
}

func (r *AdlerCaseRepo) saveEvidence(ctx context.Context, c *model.Case) error {
	// Use UPSERT for evidence
	for _, ev := range c.Evidence {
		summaryJSON, err := json.Marshal(ev.Summary)
		if err != nil {
			return fmt.Errorf("marshal evidence summary: %w", err)
		}

		query := `
			INSERT INTO evidences (
				evidence_id, tenant_id, case_id, evidence_type, title,
				content, metadata, source, created_by, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9, $10)
			ON CONFLICT (evidence_id) DO UPDATE
			SET content = EXCLUDED.content, metadata = EXCLUDED.metadata
		`
		_, err = r.d.GetExecutor(ctx).ExecContext(ctx, query,
			ev.ID, c.TenantID, c.ID, ev.Kind, ev.RefID,
			ev.Status, summaryJSON, "agent", ev.CreatedBy, ev.CreatedAt,
		)
		if err != nil {
			return fmt.Errorf("save evidence: %w", err)
		}
	}
	return nil
}

func (r *AdlerCaseRepo) loadEvidence(ctx context.Context, c *model.Case) error {
	query := `
		SELECT evidence_id, source, source_id, content, review_status, reviewed_by, created_at
		FROM evidences
		WHERE case_id = $1
		ORDER BY created_at
	`
	rows, err := r.d.GetExecutor(ctx).QueryContext(ctx, query, c.ID)
	if err != nil {
		return fmt.Errorf("load evidence: %w", err)
	}
	defer rows.Close()

	var evidence []model.Evidence
	for rows.Next() {
		var ev model.Evidence
		var sourceID, reviewedBy sql.NullString
		var contentJSON []byte
		err := rows.Scan(
			&ev.ID, &ev.Kind, &sourceID, &contentJSON, &ev.Status,
			&reviewedBy, &ev.CreatedAt,
		)
		if err != nil {
			return fmt.Errorf("scan evidence: %w", err)
		}
		ev.RefID = sourceID.String
		ev.CreatedBy = reviewedBy.String
		summary, err := attrsFromJSON(contentJSON)
		if err != nil {
			return fmt.Errorf("unmarshal evidence summary: %w", err)
		}
		ev.Summary = summary

		evidence = append(evidence, ev)
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("evidence rows error: %w", err)
	}

	c.Evidence = evidence
	return nil
}

// List returns cases for one tenant filtered by state with cursor-based pagination.
func (r *AdlerCaseRepo) List(ctx context.Context, tenant string, state model.CaseState, pageSize int, token string) ([]model.Case, string, error) {
	var cases []model.Case
	var nextToken string

	err := r.inTx(ctx, func(ctx context.Context) error {
		var query string
		var args []any

		if state == "" {
			// All states
			if token == "" {
				query = `
					SELECT case_id, tenant_id, external_case_ref, state, version,
					       submitted_by, risk_suggestion, created_at, updated_at
					FROM cases
					WHERE tenant_id = $1
					ORDER BY created_at DESC
					LIMIT $2
				`
				args = []any{tenant, pageSize + 1}
			} else {
				query = `
					SELECT case_id, tenant_id, external_case_ref, state, version,
					       submitted_by, risk_suggestion, created_at, updated_at
					FROM cases
					WHERE tenant_id = $1 AND created_at < (SELECT created_at FROM cases WHERE case_id = $2)
					ORDER BY created_at DESC
					LIMIT $3
				`
				args = []any{tenant, token, pageSize + 1}
			}
		} else {
			// Specific state
			if token == "" {
				query = `
					SELECT case_id, tenant_id, external_case_ref, state, version,
					       submitted_by, risk_suggestion, created_at, updated_at
					FROM cases
					WHERE tenant_id = $1 AND state = $2
					ORDER BY created_at DESC
					LIMIT $3
				`
				args = []any{tenant, state, pageSize + 1}
			} else {
				query = `
					SELECT case_id, tenant_id, external_case_ref, state, version,
					       submitted_by, risk_suggestion, created_at, updated_at
					FROM cases
					WHERE tenant_id = $1 AND state = $2 AND created_at < (SELECT created_at FROM cases WHERE case_id = $3)
					ORDER BY created_at DESC
					LIMIT $4
				`
				args = []any{tenant, state, token, pageSize + 1}
			}
		}

		rows, err := r.d.GetExecutor(ctx).QueryContext(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("list cases: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var c model.Case
			var caseKey, submittedBy, recommendation sql.NullString
			err := rows.Scan(
				&c.ID, &c.TenantID, &caseKey, &c.State, &c.Version,
				&submittedBy, &recommendation, &c.CreatedAt, &c.UpdatedAt,
			)
			if err != nil {
				return fmt.Errorf("scan case: %w", err)
			}

			c.CaseKey = caseKey.String
			c.SubmittedBy = submittedBy.String
			c.Recommendation = recommendation.String

			cases = append(cases, c)
		}

		if err := rows.Err(); err != nil {
			return fmt.Errorf("list cases rows error: %w", err)
		}

		// Set next token if there are more results
		if len(cases) > pageSize {
			nextToken = cases[pageSize].ID
			cases = cases[:pageSize]
		}

		return nil
	})

	return cases, nextToken, err
}

// FindByID retrieves a case by ID across tenants (for adler.CaseFinder interface).
func (r *AdlerCaseRepo) FindByID(ctx context.Context, caseID string) (*model.Case, error) {
	var out *model.Case
	err := r.inTx(ctx, func(ctx context.Context) error {
		query := `
			SELECT case_id, tenant_id, external_case_ref, state, version,
			       submitted_by, risk_suggestion, created_at, updated_at
			FROM cases
			WHERE case_id = $1
		`
		row := r.d.GetExecutor(ctx).QueryRowContext(ctx, query, caseID)

		var c model.Case
		var caseKey, submittedBy, recommendation sql.NullString
		err := row.Scan(
			&c.ID, &c.TenantID, &caseKey, &c.State, &c.Version,
			&submittedBy, &recommendation, &c.CreatedAt, &c.UpdatedAt,
		)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return errs.ErrCaseNotFound
			}
			return fmt.Errorf("find by id: %w", err)
		}

		c.CaseKey = caseKey.String
		c.SubmittedBy = submittedBy.String
		c.Recommendation = recommendation.String

		// Load evidence
		if err := r.loadEvidence(ctx, &c); err != nil {
			return err
		}

		out = &c
		return nil
	})
	return out, err
}
