package testkit

import (
	"context"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/authn"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

// TestSecret is the HS256 secret used by MintUserToken and NewInProcApp.
const TestSecret = "test-secret"

// TestAudience is the user token audience.
const TestAudience = "b221-api"

// MintUserToken signs a user JWT that expires in one hour.
func MintUserToken(sub, tenant string, roles ...string) string {
	token, err := authn.Issue(TestSecret, TestAudience, principal.Principal{
		Sub:    sub,
		Tenant: tenant,
		Roles:  roles,
	}, time.Now().Add(time.Hour))
	if err != nil {
		panic(err)
	}
	return token
}

// AnalystContext returns a context for an analyst in tenant.
func AnalystContext(tenant string) context.Context {
	return principal.With(context.Background(), principal.Principal{
		Sub:    "alice",
		Tenant: tenant,
		Roles:  []string{"analyst", "mlro"},
	})
}
