package dev

import (
	"encoding/json"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/authn"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"

	"github.com/go-kratos/kratos/v3/transport/http"
)

var allowedDevRoles = map[string]struct{}{
	"analyst":         {},
	"mlro":            {},
	"ingestor":        {},
	"external_client": {},
	"supervisor":      {},
}

type devLoginRequest struct {
	Sub    string   `json:"sub"`
	Tenant string   `json:"tenant"`
	Roles  []string `json:"roles"`
}

type devLoginResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int64  `json:"expires_in"`
}

// DevLoginEnabled is true when B221_DEV_LOGIN=1.
func DevLoginEnabled() bool {
	return os.Getenv("B221_DEV_LOGIN") == "1"
}

// RegisterDevLogin adds POST /dev/login when DevLoginEnabled.
func RegisterDevLogin(srv *http.Server, logger *slog.Logger, secret, audience string) {
	if !DevLoginEnabled() || secret == "" {
		return
	}
	srv.Route("/").POST("/dev/login", func(ctx http.Context) error {
		var in devLoginRequest
		if err := ctx.Bind(&in); err != nil {
			if logger != nil {
				logger.Warn("dev login: invalid json body", slog.String("error", err.Error()))
			}
			return ctx.JSON(400, map[string]any{
				"code":    400,
				"reason":  "INVALID_ARGUMENT",
				"message": "invalid json body",
			})
		}

		in.Sub = strings.TrimSpace(in.Sub)
		in.Tenant = strings.TrimSpace(in.Tenant)

		if in.Sub == "" || in.Tenant == "" {
			if logger != nil {
				logger.Warn("dev login: missing sub or tenant",
					slog.String("sub", in.Sub),
					slog.String("tenant", in.Tenant),
				)
			}
			return ctx.JSON(400, map[string]any{
				"code":    400,
				"reason":  "INVALID_ARGUMENT",
				"message": "sub and tenant are required",
			})
		}

		roles := make([]string, 0, len(in.Roles))
		for _, role := range in.Roles {
			role = strings.TrimSpace(role)
			if role == "" {
				continue
			}
			if _, ok := allowedDevRoles[role]; !ok {
				if logger != nil {
					logger.Warn("dev login: unknown role",
						slog.String("role", role),
						slog.String("sub", in.Sub),
						slog.String("tenant", in.Tenant),
					)
				}
				return ctx.JSON(400, map[string]any{
					"code":    400,
					"reason":  "INVALID_ARGUMENT",
					"message": "unknown role: " + role,
				})
			}
			roles = append(roles, role)
		}

		if len(roles) == 0 {
			if logger != nil {
				logger.Warn("dev login: no roles provided",
					slog.String("sub", in.Sub),
					slog.String("tenant", in.Tenant),
				)
			}
			return ctx.JSON(400, map[string]any{
				"code":    400,
				"reason":  "INVALID_ARGUMENT",
				"message": "roles are required",
			})
		}

		exp := time.Now().Add(time.Hour)
		token, err := authn.Issue(secret, audience, principal.Principal{
			Sub:    in.Sub,
			Tenant: in.Tenant,
			Roles:  roles,
		}, exp)

		if err != nil {
			if logger != nil {
				logger.Error("dev login: failed to issue token",
					slog.String("error", err.Error()),
					slog.String("sub", in.Sub),
					slog.String("tenant", in.Tenant),
				)
			}
			return ctx.JSON(500, map[string]any{
				"code":    500,
				"reason":  "INTERNAL",
				"message": "could not issue token",
			})
		}

		if logger != nil {
			logger.Info("dev login successful",
				slog.String("sub", in.Sub),
				slog.String("tenant", in.Tenant),
				slog.Any("roles", roles),
			)
		}

		return ctx.JSON(200, devLoginResponse{AccessToken: token, ExpiresIn: 3600})
	})
}

// DecodeDevLoginBody is used in tests.
func DecodeDevLoginBody(raw []byte) (devLoginRequest, error) {
	var in devLoginRequest
	err := json.Unmarshal(raw, &in)
	return in, err
}
