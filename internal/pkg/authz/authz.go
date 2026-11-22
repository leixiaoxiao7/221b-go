package authz

import (
	"context"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

// CanReadCase allows the caller when the tenant matches and a bound case id matches.
// supervisor reads across tenants; writes stay gated by RequireRole.
func CanReadCase(ctx context.Context, c *model.Case) error {
	p, ok := principal.From(ctx)
	if !ok {
		return errs.Unauthenticated()
	}
	if c == nil {
		return errs.ForbiddenCase()
	}
	if p.Tenant != c.TenantID && !p.Has("supervisor") {
		return errs.ForbiddenCase()
	}
	if p.CaseID != "" && p.CaseID != c.ID {
		return errs.ForbiddenCase()
	}
	return nil
}

// RequireRole allows the caller when they have any of roles.
func RequireRole(ctx context.Context, roles ...string) error {
	p, ok := principal.From(ctx)
	if !ok {
		return errs.Unauthenticated()
	}
	for _, role := range roles {
		if p.Has(role) {
			return nil
		}
	}
	return errs.RoleRequired()
}
