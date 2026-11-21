package authn

import (
	"log/slog"
	"strings"

	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

// sanitizeToken returns last 4 chars of token for logging.
func sanitizeToken(token string) string {
	token = strings.TrimSpace(token)
	token = strings.TrimPrefix(token, "Bearer ")
	token = strings.TrimSpace(token)

	if len(token) == 0 {
		return "<empty>"
	}
	if len(token) <= 4 {
		return "***"
	}
	return "***" + token[len(token)-4:]
}

// logAuthSuccess logs successful authentication.
func logAuthSuccess(logger *slog.Logger, p principal.Principal, token string) {
	logger.Info("authentication successful",
		slog.String("principal.sub", p.Sub),
		slog.String("principal.tenant", p.Tenant),
		slog.Any("principal.roles", p.Roles),
		slog.String("token", sanitizeToken(token)),
	)
}

// logAuthFailure logs authentication failures with details.
func logAuthFailure(logger *slog.Logger, reason string, token string, err error) {
	attrs := []slog.Attr{
		slog.String("reason", reason),
		slog.String("token", sanitizeToken(token)),
	}

	if err != nil {
		attrs = append(attrs, slog.String("error", err.Error()))
	}

	logger.LogAttrs(nil, slog.LevelError, "authentication failed", attrs...)
}

// logTokenValidation logs token validation attempts.
func logTokenValidation(logger *slog.Logger, token string) {
	logger.Debug("validating token",
		slog.String("token", sanitizeToken(token)),
	)
}

// logTokenParseError logs detailed JWT parsing errors.
func logTokenParseError(logger *slog.Logger, token string, err error) {
	logger.Error("token parse error",
		slog.String("token", sanitizeToken(token)),
		slog.String("error", err.Error()),
	)
}

// logMissingToken logs when no token is provided.
func logMissingToken(logger *slog.Logger) {
	logger.Warn("authentication attempt with missing token")
}

// logDevLogin logs development login attempts.
func logDevLogin(logger *slog.Logger, sub, tenant string, roles []string, success bool) {
	if success {
		logger.Info("dev login successful",
			slog.String("sub", sub),
			slog.String("tenant", tenant),
			slog.Any("roles", roles),
		)
	} else {
		logger.Error("dev login failed",
			slog.String("sub", sub),
			slog.String("tenant", tenant),
			slog.Any("roles", roles),
		)
	}
}

// logDevLoginValidation logs validation failures during dev login.
func logDevLoginValidation(logger *slog.Logger, reason string, details map[string]any) {
	attrs := []slog.Attr{
		slog.String("reason", reason),
	}

	for k, v := range details {
		attrs = append(attrs, slog.Any(k, v))
	}

	logger.LogAttrs(nil, slog.LevelWarn, "dev login validation failed", attrs...)
}
