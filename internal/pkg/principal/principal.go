package principal

import (
	"context"
	"errors"
)

type principalKey struct{}
type runIDKey struct{}

// Principal is the caller.
// Tenant is the frozen field name. TenantID is the phase-0 name for the same value.
// With and IntoContext copy whichever one is set into the other.
type Principal struct {
	Sub      string
	Act      string
	Aud      string
	Tenant   string
	TenantID string
	Roles    []string
	CaseID   string
}

// Sync copies Tenant and TenantID so either field can be read.
func (p *Principal) Sync() {
	if p == nil {
		return
	}
	if p.Tenant == "" {
		p.Tenant = p.TenantID
	}
	if p.TenantID == "" {
		p.TenantID = p.Tenant
	}
}

// EffectiveTenant returns the tenant id from either field.
func (p Principal) EffectiveTenant() string {
	if p.TenantID != "" {
		return p.TenantID
	}
	return p.Tenant
}

// IsAgent reports whether this is an agent-sim delegation.
func (p *Principal) IsAgent() bool {
	return p != nil && p.Act == "agent-sim"
}

// Has reports whether p includes role.
func (p Principal) Has(role string) bool {
	for _, r := range p.Roles {
		if r == role {
			return true
		}
	}
	return false
}

// HasRole checks if the principal has the specified role.
func (p *Principal) HasRole(role string) bool {
	if p == nil {
		return false
	}
	return p.Has(role)
}

// With stores p on ctx.
func With(ctx context.Context, p Principal) context.Context {
	p.Sync()
	return context.WithValue(ctx, principalKey{}, p)
}

// IntoContext injects the Principal into the context.
func (p *Principal) IntoContext(ctx context.Context) context.Context {
	if p == nil {
		return ctx
	}
	p.Sync()
	return With(ctx, *p)
}

// WithRunID stores the run ID on ctx.
func WithRunID(ctx context.Context, runID string) context.Context {
	return context.WithValue(ctx, runIDKey{}, runID)
}

// From returns the principal stored by With.
func From(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	if ok {
		p.Sync()
	}
	return p, ok
}

// FromContext extracts the Principal from the context.
func FromContext(ctx context.Context) (*Principal, error) {
	p, ok := From(ctx)
	if !ok {
		return nil, errors.New("principal not found in context")
	}
	return &p, nil
}

// MustFromContext extracts the Principal from the context, panics if not found.
func MustFromContext(ctx context.Context) *Principal {
	p, err := FromContext(ctx)
	if err != nil {
		panic(err)
	}
	return p
}

// RunIDFrom extracts the run_id from context.
func RunIDFrom(ctx context.Context) (string, bool) {
	runID, ok := ctx.Value(runIDKey{}).(string)
	return runID, ok
}
