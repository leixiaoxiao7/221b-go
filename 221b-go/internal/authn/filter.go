package authn

import (
	"context"
	"net/http"

	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"

	"github.com/yourname/b221/internal/biz/errs"
	"github.com/yourname/b221/internal/pkg/principal"
)

// HTTPFilter authenticates every route except /healthz and /dev/login.
func HTTPFilter(secret, audience string) func(http.Handler) http.Handler {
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
			p, err := Parse(r.Header.Get("Authorization"), secret, audience)
			if err != nil {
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
func GRPC(secret, audience string) middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			if secret == "" {
				return next(ctx, req)
			}
			header := ""
			if tr, ok := transport.FromServerContext(ctx); ok {
				header = tr.RequestHeader().Get("authorization")
			}
			p, err := Parse(header, secret, audience)
			if err != nil {
				return nil, errs.Unauthenticated()
			}
			return next(principal.With(ctx, p), req)
		}
	}
}
