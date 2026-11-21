package authn

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

const userAudience = "b221-api"

// Claims is the development user token.
type Claims struct {
	jwt.RegisteredClaims
	Tenant string   `json:"tenant"`
	Roles  []string `json:"roles"`
	Act    string   `json:"act,omitempty"`
	CaseID string   `json:"case_id,omitempty"`
}

// Issue signs a HS256 token.
func Issue(secret, audience string, p principal.Principal, exp time.Time) (string, error) {
	if audience == "" {
		audience = userAudience
	}
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   p.Sub,
			Audience:  jwt.ClaimStrings{audience},
			ExpiresAt: jwt.NewNumericDate(exp),
		},
		Tenant: p.Tenant,
		Roles:  append([]string(nil), p.Roles...),
		Act:    p.Act,
		CaseID: p.CaseID,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

// Parse validates a bearer token or a raw token.
func Parse(logger *slog.Logger, raw, secret, audience string) (principal.Principal, error) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "Bearer ")
	raw = strings.TrimSpace(raw)

	if logger != nil {
		logTokenValidation(logger, raw)
	}

	if raw == "" {
		if logger != nil {
			logMissingToken(logger)
		}
		return principal.Principal{}, errors.New("missing token")
	}

	if secret == "" {
		err := errors.New("missing secret")
		if logger != nil {
			logTokenParseError(logger, raw, err)
		}
		return principal.Principal{}, err
	}

	if audience == "" {
		audience = userAudience
	}

	claims := &Claims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		if t.Method == nil || t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Method)
		}
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithAudience(audience))

	if err != nil {
		if logger != nil {
			logTokenParseError(logger, raw, err)
		}
		return principal.Principal{}, fmt.Errorf("invalid token: %w", err)
	}

	if token == nil || !token.Valid {
		err := errors.New("token invalid or nil")
		if logger != nil {
			logTokenParseError(logger, raw, err)
		}
		return principal.Principal{}, err
	}

	p := principal.Principal{
		Sub:    claims.Subject,
		Act:    claims.Act,
		Tenant: claims.Tenant,
		Roles:  claims.Roles,
		CaseID: claims.CaseID,
	}

	if logger != nil {
		logAuthSuccess(logger, p, raw)
	}

	return p, nil
}
