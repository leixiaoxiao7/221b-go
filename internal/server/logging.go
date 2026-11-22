package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/google/uuid"

	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

type contextKey string

const requestIDKey contextKey = "request_id"

// RequestID extracts or generates a request ID and stores it in context.
func RequestID(header string) string {
	if header != "" {
		return header
	}
	return uuid.New().String()
}

// GetRequestID retrieves the request ID from context.
func GetRequestID(ctx context.Context) string {
	if id, ok := ctx.Value(requestIDKey).(string); ok {
		return id
	}
	return ""
}

// HTTPLogging logs HTTP requests and responses.
func HTTPLogging(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			// Extract or generate request ID
			requestID := RequestID(r.Header.Get("X-Request-ID"))
			ctx := context.WithValue(r.Context(), requestIDKey, requestID)
			r = r.WithContext(ctx)

			// Create logger with request context
			reqLogger := logger.With(
				slog.String("request_id", requestID),
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.String("remote_ip", r.RemoteAddr),
				slog.String("user_agent", r.UserAgent()),
			)

			// Log request start
			reqLogger.Info("request started")

			// Wrap response writer to capture status code
			wrapped := &responseWriter{ResponseWriter: w, statusCode: 200}

			// Set response header with request ID
			wrapped.Header().Set("X-Request-ID", requestID)

			// Call next handler
			next.ServeHTTP(wrapped, r)

			// Calculate duration
			duration := time.Since(start)

			// Build log attributes
			attrs := []slog.Attr{
				slog.Int("status", wrapped.statusCode),
				slog.Int64("duration_ms", duration.Milliseconds()),
			}

			// Add principal if authenticated
			if p, ok := principal.From(r.Context()); ok {
				attrs = append(attrs,
					slog.String("principal.sub", p.Sub),
					slog.String("principal.tenant", p.Tenant),
				)
			}

			// Log based on status code
			if wrapped.statusCode >= 500 {
				reqLogger.LogAttrs(ctx, slog.LevelError, "request completed", attrs...)
			} else if wrapped.statusCode >= 400 {
				reqLogger.LogAttrs(ctx, slog.LevelWarn, "request completed", attrs...)
			} else {
				reqLogger.LogAttrs(ctx, slog.LevelInfo, "request completed", attrs...)
			}
		})
	}
}

// GRPCLogging logs gRPC requests and responses.
func GRPCLogging(logger *slog.Logger) middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			start := time.Now()

			// Extract request ID from metadata or generate
			requestID := ""
			if tr, ok := transport.FromServerContext(ctx); ok {
				requestID = RequestID(tr.RequestHeader().Get("x-request-id"))
			} else {
				requestID = uuid.New().String()
			}
			ctx = context.WithValue(ctx, requestIDKey, requestID)

			// Extract method info
			method := ""
			if tr, ok := transport.FromServerContext(ctx); ok {
				method = tr.Operation()
			}

			// Create logger with request context
			reqLogger := logger.With(
				slog.String("request_id", requestID),
				slog.String("method", method),
			)

			reqLogger.Info("grpc request started")

			// Call next handler
			reply, err := next(ctx, req)

			// Calculate duration
			duration := time.Since(start)

			// Build log attributes
			attrs := []slog.Attr{
				slog.Int64("duration_ms", duration.Milliseconds()),
			}

			// Add principal if authenticated
			if p, ok := principal.From(ctx); ok {
				attrs = append(attrs,
					slog.String("principal.sub", p.Sub),
					slog.String("principal.tenant", p.Tenant),
				)
			}

			// Log result
			if err != nil {
				attrs = append(attrs, slog.String("error", err.Error()))
				reqLogger.LogAttrs(ctx, slog.LevelError, "grpc request failed", attrs...)
			} else {
				reqLogger.LogAttrs(ctx, slog.LevelInfo, "grpc request completed", attrs...)
			}

			return reply, err
		}
	}
}

// responseWriter wraps http.ResponseWriter to capture status code.
// Embedding the interface only promotes Header/Write/WriteHeader, so Flush
// must be forwarded explicitly — otherwise SSE streams stall in net/http's
// internal bufio and never reach the client.
type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

// Flush forwards to the underlying writer when it supports flushing.
func (rw *responseWriter) Flush() {
	if f, ok := rw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap exposes the underlying writer for http.ResponseController.
func (rw *responseWriter) Unwrap() http.ResponseWriter { return rw.ResponseWriter }


// KratosHTTPLogging creates Kratos HTTP middleware for logging.
func KratosHTTPLogging(logger *slog.Logger) khttp.FilterFunc {
	return func(next http.Handler) http.Handler {
		return HTTPLogging(logger)(next)
	}
}
