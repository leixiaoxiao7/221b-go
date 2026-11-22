package model

import (
	"context"
	"time"
)

// BusinessCase is a row in the live business database cases table.
// CaseKey is stored in external_case_ref. The running schema has no case_key column.
type BusinessCase struct {
	CaseID         string
	TenantID       string
	CaseKey        string
	State          string
	Priority       int
	AssignedTo     string
	RiskSuggestion string
	ReportDraft    string
	CreatedAt      time.Time
	UpdatedAt      time.Time
	ClosedAt       *time.Time
	Version        int
}

// BusinessCaseRepo is the phase-0 case repository backed by PostgreSQL.
type BusinessCaseRepo interface {
	Create(ctx context.Context, c *BusinessCase) error
	GetByID(ctx context.Context, caseID string) (*BusinessCase, error)
	Update(ctx context.Context, c *BusinessCase) error
	FindByCaseKey(ctx context.Context, tenantID, caseKey string) (*BusinessCase, error)
	List(ctx context.Context, tenantID, state string, offset, limit int) ([]*BusinessCase, error)
	ListEvidenceByCase(ctx context.Context, caseID string) ([]Evidence, error)
}
