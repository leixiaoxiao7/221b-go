package crosscut

import (
	"context"
	"log/slog"

	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

// StandardFields adds standard context fields for structured logging.
// This ensures all logs include tenant_id, user_id, and trace_id for observability.
func StandardFields(ctx context.Context) []any {
	fields := []any{}

	// Add principal information
	if p, ok := principal.From(ctx); ok {
		if p.Tenant != "" {
			fields = append(fields, "tenant_id", p.Tenant)
		}
		if p.TenantID != "" && p.Tenant == "" {
			fields = append(fields, "tenant_id", p.TenantID)
		}
		if p.Sub != "" {
			fields = append(fields, "user_id", p.Sub)
		}
		if p.CaseID != "" {
			fields = append(fields, "case_id", p.CaseID)
		}
	}

	// Add trace ID if available (from context or request headers)
	if traceID := TraceIDFromContext(ctx); traceID != "" {
		fields = append(fields, "trace_id", traceID)
	}

	return fields
}

// LogWithContext creates a logger with standard context fields.
func LogWithContext(ctx context.Context, logger *slog.Logger) *slog.Logger {
	return logger.With(StandardFields(ctx)...)
}

// TraceIDFromContext extracts trace ID from context.
// Returns empty string if not found.
func TraceIDFromContext(ctx context.Context) string {
	if v := ctx.Value(traceIDKey{}); v != nil {
		if id, ok := v.(string); ok {
			return id
		}
	}
	return ""
}

// ContextWithTraceID injects a trace ID into the context.
func ContextWithTraceID(ctx context.Context, traceID string) context.Context {
	return context.WithValue(ctx, traceIDKey{}, traceID)
}

type traceIDKey struct{}
