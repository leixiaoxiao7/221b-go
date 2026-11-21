package authn

import (
	"errors"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/yourname/b221/internal/pkg/principal"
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
func Parse(raw, secret, audience string) (principal.Principal, error) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "Bearer ")
	raw = strings.TrimSpace(raw)
	if raw == "" || secret == "" {
		return principal.Principal{}, errors.New("missing token")
	}
	if audience == "" {
		audience = userAudience
	}
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		if t.Method == nil || t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithAudience(audience))
	if err != nil || token == nil || !token.Valid {
		return principal.Principal{}, errors.New("invalid token")
	}
	return principal.Principal{
		Sub:    claims.Subject,
		Act:    claims.Act,
		Tenant: claims.Tenant,
		Roles:  claims.Roles,
		CaseID: claims.CaseID,
	}, nil
}
