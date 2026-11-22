package server

import (
	"log/slog"

	"github.com/go-kratos/kratos/v3/transport/grpc"
	"github.com/go-kratos/kratos/v3/transport/http"
	"github.com/google/wire"

	"github.com/leixiaoxiao7/221b-go/internal/conf"
	"github.com/leixiaoxiao7/221b-go/internal/service"
)

// ProviderSet is the Wire provider set for the server layer.
var ProviderSet = wire.NewSet(
	NewGRPCServer,
	NewHTTPServer,
)

// ProvideGRPCServer is an alias for NewGRPCServer for explicit Wire usage.
func ProvideGRPCServer(
	logger *slog.Logger,
	c *conf.Bootstrap,
	investigation *service.InvestigationService,
) *grpc.Server {
	secret, audience := "", ""
	if c.Auth != nil {
		secret = c.Auth.DevSecret
		audience = c.Auth.UserAudience
	}
	return NewGRPCServer(logger, c.Server, secret, audience, investigation)
}

// ProvideHTTPServer is an alias for NewHTTPServer for explicit Wire usage.
func ProvideHTTPServer(
	logger *slog.Logger,
	c *conf.Bootstrap,
	investigation *service.InvestigationService,
) *http.Server {
	secret, audience := "", ""
	if c.Auth != nil {
		secret = c.Auth.DevSecret
		audience = c.Auth.UserAudience
	}
	return NewHTTPServer(logger, c.Server, secret, audience, investigation)
}
