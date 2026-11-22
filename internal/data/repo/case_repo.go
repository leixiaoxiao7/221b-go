package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/data/postgres"
)

type caseRepo struct {
	data *data.Data
	tx   postgres.TxManager
}

// NewCaseRepo returns the PostgreSQL case repository.
func NewCaseRepo(d *data.Data, tx postgres.TxManager) model.BusinessCaseRepo {
	return &caseRepo{data: d, tx: tx}
}

func (r *caseRepo) inTx(ctx context.Context, fn func(context.Context) error) error {
	if data.TxFromContext(ctx) != nil {
		return fn(ctx)
	}
	return r.tx.InTx(ctx, fn)
}

// Create inserts a case. CaseKey is written to external_case_ref.
func (r *caseRepo) Create(ctx context.Context, c *model.BusinessCase) error {
	return r.inTx(ctx, func(ctx context.Context) error {
		query := `
			INSERT INTO cases (
				case_id, tenant_id, state, priority,
				assigned_to, risk_suggestion, report_draft, external_case_ref,
				created_at, updated_at, closed_at, version
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		`
		_, err := r.data.GetExecutor(ctx).ExecContext(ctx, query,
			c.CaseID, c.TenantID, c.State, c.Priority,
			nullString(c.AssignedTo), nullString(c.RiskSuggestion), nullString(c.ReportDraft), nullString(c.CaseKey),
			c.CreatedAt, c.UpdatedAt, nullTime(c.ClosedAt), c.Version,
		)
		if err != nil {
			var pqErr *pq.Error
			if errors.As(err, &pqErr) && pqErr.Code == "23505" {
				return errs.ErrCaseAlreadyExists
			}
			return fmt.Errorf("failed to create case: %w", err)
		}
		return nil
	})
}

// GetByID loads one case. RLS hides rows outside the caller tenant.
func (r *caseRepo) GetByID(ctx context.Context, caseID string) (*model.BusinessCase, error) {
	var out *model.BusinessCase
	err := r.inTx(ctx, func(ctx context.Context) error {
		c, err := r.getByID(ctx, caseID)
		out = c
		return err
	})
	return out, err
}

func (r *caseRepo) getByID(ctx context.Context, caseID string) (*model.BusinessCase, error) {
	query := `
		SELECT case_id, tenant_id, state, priority,
		       assigned_to, risk_suggestion, report_draft, external_case_ref,
		       created_at, updated_at, closed_at, version
		FROM cases
		WHERE case_id = $1
	`
	row := r.data.GetExecutor(ctx).QueryRowContext(ctx, query, caseID)
	c, err := scanCase(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errs.ErrCaseNotFound
		}
		return nil, fmt.Errorf("failed to get case: %w", err)
	}
	return c, nil
}

// Update writes mutable fields when version still matches.
func (r *caseRepo) Update(ctx context.Context, c *model.BusinessCase) error {
	return r.inTx(ctx, func(ctx context.Context) error {
		c.UpdatedAt = time.Now().UTC()
		query := `
			UPDATE cases
			SET state = $1, priority = $2, assigned_to = $3,
			    risk_suggestion = $4, report_draft = $5, external_case_ref = $6,
			    updated_at = $7, closed_at = $8, version = version + 1
			WHERE case_id = $9 AND version = $10
		`
		result, err := r.data.GetExecutor(ctx).ExecContext(ctx, query,
			c.State, c.Priority, nullString(c.AssignedTo),
			nullString(c.RiskSuggestion), nullString(c.ReportDraft), nullString(c.CaseKey),
			c.UpdatedAt, nullTime(c.ClosedAt), c.CaseID, c.Version,
		)
		if err != nil {
			return fmt.Errorf("failed to update case: %w", err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("failed to get rows affected: %w", err)
		}
		if rows == 0 {
			if _, err := r.getByID(ctx, c.CaseID); err != nil {
				return err
			}
			return errs.ErrVersionConflict
		}
		c.Version++
		return nil
	})
}

// FindByCaseKey looks up external_case_ref for the tenant.
func (r *caseRepo) FindByCaseKey(ctx context.Context, tenantID, caseKey string) (*model.BusinessCase, error) {
	var out *model.BusinessCase
	err := r.inTx(ctx, func(ctx context.Context) error {
		query := `
			SELECT case_id, tenant_id, state, priority,
			       assigned_to, risk_suggestion, report_draft, external_case_ref,
			       created_at, updated_at, closed_at, version
			FROM cases
			WHERE tenant_id = $1 AND external_case_ref = $2
		`
		row := r.data.GetExecutor(ctx).QueryRowContext(ctx, query, tenantID, caseKey)
		c, err := scanCase(row)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return errs.ErrCaseNotFound
			}
			return fmt.Errorf("failed to find case by key: %w", err)
		}
		out = c
		return nil
	})
	return out, err
}

// List returns cases for one tenant. An empty tenantID returns every tenant
// (RLS still applies; Go sets app.cross_tenant only for supervisor).
// An empty state returns every state.
func (r *caseRepo) List(ctx context.Context, tenantID, state string, offset, limit int) ([]*model.BusinessCase, error) {
	var out []*model.BusinessCase
	err := r.inTx(ctx, func(ctx context.Context) error {
		query := `
			SELECT case_id, tenant_id, state, priority,
			       assigned_to, risk_suggestion, report_draft, external_case_ref,
			       created_at, updated_at, closed_at, version
			FROM cases
			WHERE ($1 = '' OR tenant_id = $1) AND ($2 = '' OR state = $2)
			ORDER BY created_at DESC
			LIMIT $3 OFFSET $4
		`
		rows, err := r.data.GetExecutor(ctx).QueryContext(ctx, query, tenantID, state, limit, offset)
		if err != nil {
			return fmt.Errorf("failed to list cases: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			c, err := scanCase(rows)
			if err != nil {
				return fmt.Errorf("failed to scan case: %w", err)
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

// ListEvidenceByCase loads the evidence rows attached to a case.
// RLS in the transaction hides rows outside the caller tenant.
func (r *caseRepo) ListEvidenceByCase(ctx context.Context, caseID string) ([]model.Evidence, error) {
	var out []model.Evidence
	err := r.inTx(ctx, func(ctx context.Context) error {
		query := `
			SELECT evidence_id, source, source_id, content, review_status, reviewed_by, created_at
			FROM evidences
			WHERE case_id = $1
			ORDER BY created_at, id
		`
		rows, err := r.data.GetExecutor(ctx).QueryContext(ctx, query, caseID)
		if err != nil {
			return fmt.Errorf("failed to list evidence: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var ev model.Evidence
			var sourceID, reviewedBy sql.NullString
			var contentJSON []byte
			if err := rows.Scan(
				&ev.ID, &ev.Kind, &sourceID, &contentJSON, &ev.Status,
				&reviewedBy, &ev.CreatedAt,
			); err != nil {
				return fmt.Errorf("failed to scan evidence: %w", err)
			}
			ev.RefID = sourceID.String
			ev.CreatedBy = reviewedBy.String
			summary, err := attrsFromJSON(contentJSON)
			if err != nil {
				return fmt.Errorf("failed to parse evidence content: %w", err)
			}
			ev.Summary = summary
			out = append(out, ev)
		}
		return rows.Err()
	})
	return out, err
}

type scanner interface {
	Scan(dest ...any) error
}

func scanCase(row scanner) (*model.BusinessCase, error) {
	var c model.BusinessCase
	var priority sql.NullInt64
	var assignedTo, risk, draft, caseKey sql.NullString
	var closedAt sql.NullTime
	err := row.Scan(
		&c.CaseID, &c.TenantID, &c.State, &priority,
		&assignedTo, &risk, &draft, &caseKey,
		&c.CreatedAt, &c.UpdatedAt, &closedAt, &c.Version,
	)
	if err != nil {
		return nil, err
	}
	if priority.Valid {
		c.Priority = int(priority.Int64)
	}
	c.AssignedTo = assignedTo.String
	c.RiskSuggestion = risk.String
	c.ReportDraft = draft.String
	c.CaseKey = caseKey.String
	if closedAt.Valid {
		t := closedAt.Time
		c.ClosedAt = &t
	}
	return &c, nil
}

func nullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

func nullTime(t *time.Time) sql.NullTime {
	if t == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *t, Valid: true}
}
