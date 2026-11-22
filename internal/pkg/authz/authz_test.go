package authz

import (
	"context"
	"testing"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

func TestCanReadCase(t *testing.T) {
	c := &model.Case{ID: "case-th-001", TenantID: "bank-th-01"}

	t.Run("tenant match allowed", func(t *testing.T) {
		ctx := principal.With(context.Background(), principal.Principal{
			Sub: "grace", Tenant: "bank-th-01", Roles: []string{"analyst"},
		})
		if err := CanReadCase(ctx, c); err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
	})

	t.Run("other tenant denied", func(t *testing.T) {
		ctx := principal.With(context.Background(), principal.Principal{
			Sub: "david", Tenant: "bank-hk-01", Roles: []string{"analyst"},
		})
		if got := errs.Reason(CanReadCase(ctx, c)); got != errs.ReasonForbiddenCase {
			t.Fatalf("reason = %q, want %q", got, errs.ReasonForbiddenCase)
		}
	})

	t.Run("supervisor reads across tenants", func(t *testing.T) {
		ctx := principal.With(context.Background(), principal.Principal{
			Sub: "linda", Tenant: "bank-hk-01", Roles: []string{"supervisor"},
		})
		if err := CanReadCase(ctx, c); err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
	})

	t.Run("supervisor still bound to case id", func(t *testing.T) {
		ctx := principal.With(context.Background(), principal.Principal{
			Sub: "linda", Tenant: "bank-hk-01", Roles: []string{"supervisor"}, CaseID: "case-other",
		})
		if got := errs.Reason(CanReadCase(ctx, c)); got != errs.ReasonForbiddenCase {
			t.Fatalf("reason = %q, want %q", got, errs.ReasonForbiddenCase)
		}
	})

	t.Run("unauthenticated", func(t *testing.T) {
		if got := errs.Reason(CanReadCase(context.Background(), c)); got != errs.ReasonUnauthenticated {
			t.Fatalf("reason = %q, want %q", got, errs.ReasonUnauthenticated)
		}
	})
}

func TestRequireRole(t *testing.T) {
	ctx := principal.With(context.Background(), principal.Principal{
		Sub: "alice", Tenant: "bank-hk-01", Roles: []string{"external_client"},
	})
	if got := errs.Reason(RequireRole(ctx, "analyst", "mlro")); got != errs.ReasonRoleRequired {
		t.Fatalf("reason = %q, want %q", got, errs.ReasonRoleRequired)
	}
	if err := RequireRole(ctx, "external_client"); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
}
