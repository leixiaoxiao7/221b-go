package biz

import (
	"context"

	"github.com/yourname/b221/internal/biz/errs"
	"github.com/yourname/b221/internal/biz/model"
	"github.com/yourname/b221/internal/pkg/principal"
)

// CanReadCase allows the caller when the tenant matches and a bound case id matches.
func CanReadCase(ctx context.Context, c *model.Case) error {
	p, ok := principal.From(ctx)
	if !ok {
		return errs.Unauthenticated()
	}
	if c == nil || p.Tenant != c.TenantID {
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
