package service

import (
	"context"
	"testing"
	"time"

	v1 "github.com/leixiaoxiao7/221b-go/api/b221/v1"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

// stubCaseRepo is a BusinessCaseRepo used to check the GetCase response shape.
type stubCaseRepo struct{}

func (stubCaseRepo) Create(context.Context, *model.BusinessCase) error { return nil }

func (stubCaseRepo) GetByID(_ context.Context, caseID string) (*model.BusinessCase, error) {
	return &model.BusinessCase{
		CaseID:    caseID,
		TenantID:  "bank-hk-01",
		State:     "pending",
		Version:   1,
		CreatedAt: time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC),
	}, nil
}

func (stubCaseRepo) Update(context.Context, *model.BusinessCase) error { return nil }

func (stubCaseRepo) FindByCaseKey(context.Context, string, string) (*model.BusinessCase, error) {
	return nil, nil
}

func (stubCaseRepo) List(context.Context, string, string, int, int) ([]*model.BusinessCase, error) {
	return nil, nil
}

func (stubCaseRepo) ListEvidenceByCase(_ context.Context, caseID string) ([]model.Evidence, error) {
	return []model.Evidence{{
		ID:      "ev-1",
		Kind:    "manual_upload",
		RefID:   "ext-1",
		Summary: map[string]string{"type": "litigation"},
		Status:  "pending",
	}}, nil
}

// TestGetCase_EmbedsEvidence guards the 证据 tab contract: the PostgreSQL
// GetCase path must return the case with its evidence rows attached.
func TestGetCase_EmbedsEvidence(t *testing.T) {
	s := &InvestigationService{cases: stubCaseRepo{}}
	ctx := principal.With(context.Background(), principal.Principal{
		Sub:    "bob",
		Tenant: "bank-hk-01",
		Roles:  []string{"analyst"},
	})

	out, err := s.GetCase(ctx, &v1.GetCaseRequest{CaseId: "case-hk-004"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.GetEvidence()) != 1 {
		t.Fatalf("evidence = %d rows, want 1", len(out.GetEvidence()))
	}
	ev := out.GetEvidence()[0]
	if ev.GetEvidenceId() != "ev-1" || ev.GetKind() != "manual_upload" || ev.GetStatus() != "pending" {
		t.Fatalf("evidence = %+v", ev)
	}
	if ev.GetSummary()["type"] != "litigation" {
		t.Fatalf("summary = %+v", ev.GetSummary())
	}
}
