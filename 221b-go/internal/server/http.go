package server

import (
	v1 "github.com/yourname/b221/api/b221/v1"
	"github.com/yourname/b221/internal/authn"
	"github.com/yourname/b221/internal/conf"
	"github.com/yourname/b221/internal/service"

	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/transport/http"
)

// NewHTTPServer builds the public HTTP server and registers /healthz.
func NewHTTPServer(c *conf.Server, secret, audience string, investigation *service.InvestigationService) *http.Server {
	opts := []http.ServerOption{
		http.Middleware(
			recovery.Recovery(),
		),
	}
	// Kratos Filter replaces the slice; a second call would drop auth.
	// FilterChain runs the first filter outermost, so CORS sees every response.
	filters := []http.FilterFunc{DevCORSFilter()}
	if secret != "" {
		filters = append(filters, authn.HTTPFilter(secret, audience))
	}
	opts = append(opts, http.Filter(filters...))
	if c != nil && c.Http != nil {
		if c.Http.Network != "" {
			opts = append(opts, http.Network(c.Http.Network))
		}
		if c.Http.Addr != "" {
			opts = append(opts, http.Address(c.Http.Addr))
		}
		if c.Http.Timeout != nil {
			opts = append(opts, http.Timeout(c.Http.Timeout.AsDuration()))
		}
	}
	srv := http.NewServer(opts...)
	srv.Route("/").GET("/healthz", func(ctx http.Context) error {
		return ctx.String(200, "ok")
	})
	RegisterDevLogin(srv, secret, audience)
	v1.RegisterInvestigationHTTPServer(srv, investigation)
	return srv
}
