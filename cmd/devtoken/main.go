package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/authn"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

func main() {
	var (
		tokenType  string
		user       string
		tenant     string
		roles      string
		caseID     string
		secret     string
		expiry     string
	)

	flag.StringVar(&tokenType, "type", "jwt", "Token type: jwt or mcp")
	flag.StringVar(&user, "user", "alice", "Username")
	flag.StringVar(&tenant, "tenant", "bank-hk-01", "Tenant ID")
	flag.StringVar(&roles, "roles", "analyst", "Comma-separated roles")
	flag.StringVar(&caseID, "case-id", "", "Case ID (required for MCP token)")
	flag.StringVar(&secret, "secret", "demo-secret-change-in-production", "JWT secret")
	flag.StringVar(&expiry, "expiry", "24h", "Token expiry duration (e.g., 24h, 10m)")
	flag.Parse()

	prin := &principal.Principal{
		Sub:      user,
		Tenant:   tenant,
		TenantID: tenant,
		Roles:    parseRoles(roles),
		CaseID:   caseID,
	}

	duration, err := time.ParseDuration(expiry)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Invalid expiry duration: %v\n", err)
		os.Exit(1)
	}

	var token string

	switch tokenType {
	case "jwt":
		token, err = authn.Issue(secret, "b221-api", *prin, time.Now().Add(duration))
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to sign JWT: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("=== Standard JWT Token ===")
		fmt.Printf("User: %s\n", user)
		fmt.Printf("Tenant: %s\n", tenant)
		fmt.Printf("Roles: %s\n", roles)
		fmt.Printf("Expiry: %s\n", expiry)
		fmt.Println()
		fmt.Println("Token:")
		fmt.Println(token)
		fmt.Println()
		fmt.Println("Usage:")
		fmt.Printf("curl -H 'Authorization: Bearer %s' http://localhost:8000/v1/cases\n", token)

	case "mcp":
		if caseID == "" {
			fmt.Fprintf(os.Stderr, "Error: --case-id is required for MCP token\n")
			os.Exit(1)
		}
		issuer := authn.NewDelegationTokenIssuer(secret)
		toolWhitelist := []string{
			"get_case_brief",
			"expand_neighborhood",
			"trace_funds",
			"radix_search",
			"propose_finding",
		}
		token, err = issuer.IssueMCPToken(tenant, caseID, toolWhitelist, duration)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to sign MCP token: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("=== MCP Delegation Token ===")
		fmt.Printf("User: %s\n", user)
		fmt.Printf("Tenant: %s\n", tenant)
		fmt.Printf("Case ID: %s\n", caseID)
		fmt.Printf("Expiry: %s\n", expiry)
		fmt.Println()
		fmt.Println("Token:")
		fmt.Println(token)
		fmt.Println()
		fmt.Println("Usage:")
		fmt.Printf("curl -H 'Authorization: Bearer %s' http://localhost:8100/mcp\n", token)

	default:
		fmt.Fprintf(os.Stderr, "Unknown token type: %s (use 'jwt' or 'mcp')\n", tokenType)
		os.Exit(1)
	}
}

func parseRoles(rolesStr string) []string {
	if rolesStr == "" {
		return nil
	}
	roles := strings.Split(rolesStr, ",")
	for i := range roles {
		roles[i] = strings.TrimSpace(roles[i])
	}
	return roles
}
