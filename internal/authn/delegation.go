package authn

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/yourname/b221/internal/pkg/principal"
)

const agentAudience = "b221-agent"

// DelegationClaims represents the claims in a delegation token.
type DelegationClaims struct {
	jwt.RegisteredClaims
	Tenant string   `json:"tenant"`
	Roles  []string `json:"roles"`
	Act    string   `json:"act"`
	CaseID string   `json:"case_id"`
	RunID  string   `json:"run_id"`
}

// IssueDelegation signs a delegation token for an agent.
func IssueDelegation(secret string, p principal.Principal, runID string, ttl time.Duration) (string, error) {
	now := time.Now()
	claims := DelegationClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   p.Sub,
			Audience:  jwt.ClaimStrings{agentAudience},
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(now),
			ID:        uuid.New().String(),
		},
		Tenant: p.Tenant,
		Roles:  append([]string(nil), p.Roles...),
		Act:    "agent-sim", // VERIFY: should this come from config allowed_agents?
		CaseID: p.CaseID,
		RunID:  runID,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

// ParseDelegation validates a delegation token.
func ParseDelegation(raw, secret string, allowedAgents []string) (principal.Principal, string, error) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "Bearer ")
	raw = strings.TrimSpace(raw)
	if raw == "" || secret == "" {
		return principal.Principal{}, "", errors.New("missing token")
	}

	claims := &DelegationClaims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		if t.Method == nil || t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithAudience(agentAudience))

	if err != nil || token == nil || !token.Valid {
		return principal.Principal{}, "", errors.New("invalid token")
	}

	// Check that act is in allowed agents
	allowed := false
	for _, a := range allowedAgents {
		if claims.Act == a {
			allowed = true
			break
		}
	}
	if !allowed {
		return principal.Principal{}, "", errors.New("unknown actor")
	}

	return principal.Principal{
		Sub:    claims.Subject,
		Act:    claims.Act,
		Tenant: claims.Tenant,
		Roles:  claims.Roles,
		CaseID: claims.CaseID,
	}, claims.RunID, nil
}

// DelegationMiddleware wraps an HTTP handler to require delegation token.
type DelegationMiddleware struct {
	secret        string
	allowedAgents []string
}

// NewDelegationMiddleware creates a delegation token middleware.
func NewDelegationMiddleware(secret string, allowedAgents []string) *DelegationMiddleware {
	return &DelegationMiddleware{
		secret:        secret,
		allowedAgents: allowedAgents,
	}
}

// Wrap wraps an HTTP handler to require delegation token authentication.
func (m *DelegationMiddleware) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		p, runID, err := ParseDelegation(auth, m.secret, m.allowedAgents)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":"unauthenticated","message":"invalid delegation token"}`))
			return
		}

		// Store principal and run_id in context
		ctx := principal.With(r.Context(), p)
		ctx = principal.WithRunID(ctx, runID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

