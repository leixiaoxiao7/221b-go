package authn

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

// HTTPFilter authenticates every route except /healthz and /dev/login.
func HTTPFilter(logger *slog.Logger, secret, audience string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}
			switch r.URL.Path {
			case "/healthz", "/dev/login":
				next.ServeHTTP(w, r)
				return
			}

			authHeader := r.Header.Get("Authorization")
			p, err := Parse(logger, authHeader, secret, audience)
			if err != nil {
				if logger != nil {
					logAuthFailure(logger, "UNAUTHENTICATED", authHeader, err)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"code":401,"reason":"UNAUTHENTICATED","message":"unauthenticated"}`))
				return
			}
			next.ServeHTTP(w, r.WithContext(principal.With(r.Context(), p)))
		})
	}
}

// GRPC reads authorization metadata and stores the principal.
func GRPC(logger *slog.Logger, secret, audience string) middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			if secret == "" {
				return next(ctx, req)
			}
			header := ""
			if tr, ok := transport.FromServerContext(ctx); ok {
				header = tr.RequestHeader().Get("authorization")
			}
			p, err := Parse(logger, header, secret, audience)
			if err != nil {
				if logger != nil {
					logAuthFailure(logger, "UNAUTHENTICATED", header, err)
				}
				return nil, errs.Unauthenticated()
			}
			return next(principal.With(ctx, p), req)
		}
	}
}
