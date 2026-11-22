package server

import (
	"log/slog"

	v1 "github.com/leixiaoxiao7/221b-go/api/b221/v1"
	"github.com/leixiaoxiao7/221b-go/internal/authn"
	"github.com/leixiaoxiao7/221b-go/internal/conf"
	"github.com/leixiaoxiao7/221b-go/internal/server/dev"
	"github.com/leixiaoxiao7/221b-go/internal/service"

	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/transport/http"
)

// NewHTTPServer builds the public HTTP server and registers /healthz.
func NewHTTPServer(logger *slog.Logger, c *conf.Server, secret, audience string, investigation *service.InvestigationService) *http.Server {
	opts := []http.ServerOption{
		http.Middleware(
			recovery.Recovery(),
		),
	}

	var filters []http.FilterFunc
	if logger != nil {
		filters = append(filters, KratosHTTPLogging(logger))
	}
	if secret != "" {
		filters = append(filters, authn.HTTPFilter(logger, secret, audience))
	}
	filters = append(filters, DevCORSFilter())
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

	dev.RegisterDevLogin(srv, logger, secret, audience)
	v1.RegisterInvestigationHTTPServer(srv, investigation)
	return srv
}
