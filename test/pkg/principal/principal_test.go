package principal_test

import (
	"context"
	"testing"

	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
	"github.com/leixiaoxiao7/221b-go/internal/testkit"
)

func TestPrincipal_IsAgent(t *testing.T) {
	tests := []struct {
		name      string
		principal *principal.Principal
		want      bool
	}{
		{
			name: "agent principal",
			principal: &principal.Principal{
				Sub: "alice",
				Act: "agent-sim",
			},
			want: true,
		},
		{
			name: "human principal",
			principal: &principal.Principal{
				Sub: "alice",
				Act: "",
			},
			want: false,
		},
		{
			name: "system principal",
			principal: &principal.Principal{
				Sub: "system",
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.principal.IsAgent(); got != tt.want {
				t.Errorf("IsAgent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPrincipal_HasRole(t *testing.T) {
	p := &principal.Principal{
		Sub:   "alice",
		Roles: []string{"analyst", "reviewer"},
	}

	tests := []struct {
		name string
		role string
		want bool
	}{
		{"has analyst role", "analyst", true},
		{"has reviewer role", "reviewer", true},
		{"no admin role", "admin", false},
		{"no empty role", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := p.Has(tt.role); got != tt.want {
				t.Errorf("Has(%q) = %v, want %v", tt.role, got, tt.want)
			}
		})
	}
}

func TestPrincipal_IntoContext_FromContext(t *testing.T) {
	p := &principal.Principal{
		Sub:      "alice",
		TenantID: "bank-hk-01",
		Roles:    []string{"analyst"},
	}

	ctx := context.Background()

	// Test FromContext before injection
	_, ok := testkit.FromContext(ctx)
	if ok {
		t.Error("FromContext should return false when principal not in context")
	}

	// Inject principal
	ctx = p.IntoContext(ctx)

	// Test FromContext after injection
	got, ok := testkit.FromContext(ctx)
	if !ok {
		t.Fatal("FromContext should return true after injection")
	}

	if got.Sub != p.Sub {
		t.Errorf("FromContext Sub = %v, want %v", got.Sub, p.Sub)
	}
	if got.TenantID != p.TenantID {
		t.Errorf("FromContext TenantID = %v, want %v", got.TenantID, p.TenantID)
	}
}

func TestMustFromContext(t *testing.T) {
	p := &principal.Principal{
		Sub:      "alice",
		TenantID: "bank-hk-01",
	}

	ctx := p.IntoContext(context.Background())

	got := testkit.MustFromContext(ctx)
	if got.Sub != p.Sub {
		t.Errorf("MustFromContext Sub = %v, want %v", got.Sub, p.Sub)
	}
}

func TestMustFromContext_Panics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Error("MustFromContext should panic when principal not in context")
		}
	}()

	testkit.MustFromContext(context.Background())
}
