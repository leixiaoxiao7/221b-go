package service

import (
	"context"
	"testing"
	"time"

	v1 "github.com/leixiaoxiao7/221b-go/api/b221/v1"
	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

// recordingCaseRepo records the tenant List was called with and serves a
// fixed case for GetByID.
type recordingCaseRepo struct {
	byID      map[string]*model.BusinessCase
	gotTenant string
}

func (r *recordingCaseRepo) Create(context.Context, *model.BusinessCase) error { return nil }

func (r *recordingCaseRepo) GetByID(_ context.Context, caseID string) (*model.BusinessCase, error) {
	if c, ok := r.byID[caseID]; ok {
		return c, nil
	}
	return nil, errs.ErrCaseNotFound
}

func (r *recordingCaseRepo) Update(context.Context, *model.BusinessCase) error { return nil }

func (r *recordingCaseRepo) FindByCaseKey(context.Context, string, string) (*model.BusinessCase, error) {
	return nil, errs.ErrCaseNotFound
}

func (r *recordingCaseRepo) List(_ context.Context, tenant, _ string, _, _ int) ([]*model.BusinessCase, error) {
	r.gotTenant = tenant
	return []*model.BusinessCase{{
		CaseID:    "case-hk-004",
		TenantID:  "bank-hk-01",
		State:     "running",
		Version:   1,
		CreatedAt: time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC),
	}}, nil
}

func (r *recordingCaseRepo) ListEvidenceByCase(context.Context, string) ([]model.Evidence, error) {
	return nil, nil
}

// TestListCases_RoleGates guards the read-only role matrix:
// external_client lists its own tenant, supervisor lists all tenants,
// and roles outside the read set are rejected.
func TestListCases_RoleGates(t *testing.T) {
	newCtx := func(roles ...string) context.Context {
		return principal.With(context.Background(), principal.Principal{
			Sub: "u", Tenant: "bank-hk-01", Roles: roles,
		})
	}

	t.Run("external_client lists own tenant", func(t *testing.T) {
		repo := &recordingCaseRepo{}
		s := &InvestigationService{cases: repo}
		out, err := s.ListCases(newCtx("external_client"), &v1.ListCasesRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if repo.gotTenant != "bank-hk-01" {
			t.Fatalf("tenant = %q, want bank-hk-01", repo.gotTenant)
		}
		if len(out.GetCases()) != 1 {
			t.Fatalf("cases = %d, want 1", len(out.GetCases()))
		}
	})

	t.Run("ingestor denied", func(t *testing.T) {
		s := &InvestigationService{cases: &recordingCaseRepo{}}
		_, err := s.ListCases(newCtx("ingestor"), &v1.ListCasesRequest{})
		if got := errs.Reason(err); got != errs.ReasonRoleRequired {
			t.Fatalf("reason = %q, want %q", got, errs.ReasonRoleRequired)
		}
	})

	t.Run("supervisor lists all tenants", func(t *testing.T) {
		repo := &recordingCaseRepo{}
		s := &InvestigationService{cases: repo}
		if _, err := s.ListCases(newCtx("supervisor"), &v1.ListCasesRequest{}); err != nil {
			t.Fatal(err)
		}
		if repo.gotTenant != "" {
			t.Fatalf("tenant = %q, want empty (all tenants)", repo.gotTenant)
		}
	})
}

// stubGraphSource is an in-memory GraphSource.
type stubGraphSource struct {
	gotCase   string
	gotTenant string
}

func (s *stubGraphSource) CaseGraph(_ context.Context, tenantID, caseID string) ([]model.Node, []model.Edge, bool, error) {
	s.gotCase = caseID
	s.gotTenant = tenantID
	return []model.Node{{ID: "node-subj-1", Kind: "subject", Label: "客户004"}}, nil, false, nil
}

// TestGetGraph_PrefersSource guards the Neo4j wiring: with a live graph
// source, GetGraph answers from it without touching the PG usecase.
func TestGetGraph_PrefersSource(t *testing.T) {
	repo := &recordingCaseRepo{byID: map[string]*model.BusinessCase{
		"case-hk-004": {CaseID: "case-hk-004", TenantID: "bank-hk-01", State: "running"},
	}}
	src := &stubGraphSource{}
	s := &InvestigationService{cases: repo, graphSource: src}
	ctx := principal.With(context.Background(), principal.Principal{
		Sub: "david", Tenant: "bank-hk-01", Roles: []string{"analyst"},
	})

	out, err := s.GetGraph(ctx, &v1.GetGraphRequest{CaseId: "case-hk-004"})
	if err != nil {
		t.Fatal(err)
	}
	if src.gotCase != "case-hk-004" || src.gotTenant != "bank-hk-01" {
		t.Fatalf("source got case=%q tenant=%q", src.gotCase, src.gotTenant)
	}
	if len(out.GetNodes()) != 1 || out.GetNodes()[0].GetId() != "node-subj-1" {
		t.Fatalf("nodes = %+v", out.GetNodes())
	}

	// external_client 也能查图；跨租户仍被 CanReadCase 拦截。
	ext := principal.With(context.Background(), principal.Principal{
		Sub: "alice", Tenant: "bank-th-01", Roles: []string{"external_client"},
	})
	if _, err := s.GetGraph(ext, &v1.GetGraphRequest{CaseId: "case-hk-004"}); errs.Reason(err) != errs.ReasonForbiddenCase {
		t.Fatalf("reason = %q, want %q", errs.Reason(err), errs.ReasonForbiddenCase)
	}
}

// TestReadableCase_Supervisor guards the WatchCase tenant resolution:
// the event stream must be scoped to the case's own tenant, even when a
// supervisor reads across tenants.
func TestReadableCase_Supervisor(t *testing.T) {
	repo := &recordingCaseRepo{byID: map[string]*model.BusinessCase{
		"case-th-001": {CaseID: "case-th-001", TenantID: "bank-th-01", State: "running"},
	}}
	s := &InvestigationService{cases: repo}

	t.Run("supervisor resolves case tenant", func(t *testing.T) {
		p := principal.Principal{Sub: "linda", Tenant: "bank-hk-01", Roles: []string{"supervisor"}}
		tenant, err := s.readableCase(context.Background(), p, "case-th-001")
		if err != nil {
			t.Fatal(err)
		}
		if tenant != "bank-th-01" {
			t.Fatalf("tenant = %q, want bank-th-01", tenant)
		}
	})

	t.Run("analyst denied on other tenant", func(t *testing.T) {
		p := principal.Principal{Sub: "david", Tenant: "bank-hk-01", Roles: []string{"analyst"}}
		_, err := s.readableCase(context.Background(), p, "case-th-001")
		if got := errs.Reason(err); got != errs.ReasonForbiddenCase {
			t.Fatalf("reason = %q, want %q", got, errs.ReasonForbiddenCase)
		}
	})
}
