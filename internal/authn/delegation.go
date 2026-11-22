package authn

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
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

// MCPTokenClaims represents the claims in an MCP delegation token with tool whitelist.
type MCPTokenClaims struct {
	jwt.RegisteredClaims
	TenantID      string   `json:"tenant_id"`
	CaseID        string   `json:"case_id"`
	ToolWhitelist []string `json:"tool_whitelist"`
	TokenType     string   `json:"token_type"` // "mcp_delegation"
}

// DelegationTokenIssuer issues and validates MCP delegation tokens.
type DelegationTokenIssuer struct {
	signingKey []byte
}

// NewDelegationTokenIssuer creates a new MCP token issuer.
func NewDelegationTokenIssuer(signingKey string) *DelegationTokenIssuer {
	return &DelegationTokenIssuer{
		signingKey: []byte(signingKey),
	}
}

// IssueMCPToken signs an MCP delegation token with tool whitelist.
// toolWhitelist: allowed tools like ["get_case_detail", "list_alerts", "list_orders", "query_graph", "append_evidence"]
func (d *DelegationTokenIssuer) IssueMCPToken(tenantID, caseID string, toolWhitelist []string, expiry time.Duration) (string, error) {
	now := time.Now()
	claims := MCPTokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(expiry)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			Issuer:    "221b-system",
			Subject:   caseID,
		},
		TenantID:      tenantID,
		CaseID:        caseID,
		ToolWhitelist: toolWhitelist,
		TokenType:     "mcp_delegation",
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(d.signingKey)
}

// ValidateMCPToken validates an MCP token and returns the claims.
func (d *DelegationTokenIssuer) ValidateMCPToken(tokenString string) (*MCPTokenClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &MCPTokenClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return d.signingKey, nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*MCPTokenClaims); ok && token.Valid {
		if claims.TokenType != "mcp_delegation" {
			return nil, errors.New("invalid token type")
		}
		return claims, nil
	}

	return nil, errors.New("invalid token")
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
func ParseDelegation(logger *slog.Logger, raw, secret string, allowedAgents []string) (principal.Principal, string, error) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "Bearer ")
	raw = strings.TrimSpace(raw)

	if logger != nil {
		logger.Debug("parsing delegation token", slog.String("token", sanitizeToken(raw)))
	}

	if raw == "" {
		if logger != nil {
			logMissingToken(logger)
		}
		return principal.Principal{}, "", errors.New("missing token")
	}

	if secret == "" {
		err := errors.New("missing secret")
		if logger != nil {
			logTokenParseError(logger, raw, err)
		}
		return principal.Principal{}, "", err
	}

	claims := &DelegationClaims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		if t.Method == nil || t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Method)
		}
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithAudience(agentAudience))

	if err != nil {
		if logger != nil {
			logTokenParseError(logger, raw, err)
		}
		return principal.Principal{}, "", fmt.Errorf("invalid delegation token: %w", err)
	}

	if token == nil || !token.Valid {
		err := errors.New("token invalid or nil")
		if logger != nil {
			logTokenParseError(logger, raw, err)
		}
		return principal.Principal{}, "", err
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
		err := fmt.Errorf("unknown actor: %s", claims.Act)
		if logger != nil {
			logger.Error("delegation token rejected: unknown actor",
				slog.String("actor", claims.Act),
				slog.String("token", sanitizeToken(raw)),
			)
		}
		return principal.Principal{}, "", err
	}

	p := principal.Principal{
		Sub:    claims.Subject,
		Act:    claims.Act,
		Tenant: claims.Tenant,
		Roles:  claims.Roles,
		CaseID: claims.CaseID,
	}

	if logger != nil {
		logger.Info("delegation token validated",
			slog.String("principal.sub", p.Sub),
			slog.String("principal.act", p.Act),
			slog.String("principal.tenant", p.Tenant),
			slog.String("run_id", claims.RunID),
		)
	}

	return p, claims.RunID, nil
}

// DelegationMiddleware wraps an HTTP handler to require delegation token.
type DelegationMiddleware struct {
	logger        *slog.Logger
	secret        string
	allowedAgents []string
}

// NewDelegationMiddleware creates a delegation token middleware.
func NewDelegationMiddleware(logger *slog.Logger, secret string, allowedAgents []string) *DelegationMiddleware {
	return &DelegationMiddleware{
		logger:        logger,
		secret:        secret,
		allowedAgents: allowedAgents,
	}
}

// Wrap wraps an HTTP handler to require delegation token authentication.
func (m *DelegationMiddleware) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		p, runID, err := ParseDelegation(m.logger, auth, m.secret, m.allowedAgents)
		if err != nil {
			if m.logger != nil {
				m.logger.Error("delegation authentication failed",
					slog.String("error", err.Error()),
					slog.String("path", r.URL.Path),
				)
			}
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
