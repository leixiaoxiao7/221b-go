package principal

import "context"

type principalKey struct{}
type runIDKey struct{}

// Principal is the caller. A person leaves Act empty. A delegated agent sets Act.
type Principal struct {
	Sub    string
	Act    string
	Tenant string
	Roles  []string
	CaseID string
}

// With stores p on ctx.
func With(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// WithRunID stores the run ID on ctx.
func WithRunID(ctx context.Context, runID string) context.Context {
	return context.WithValue(ctx, runIDKey{}, runID)
}

// From returns the principal stored by With.
func From(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

// RunIDFrom extracts the run_id from context.
func RunIDFrom(ctx context.Context) (string, bool) {
	runID, ok := ctx.Value(runIDKey{}).(string)
	return runID, ok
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
