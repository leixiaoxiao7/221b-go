package server

import (
	"log/slog"

	v1 "github.com/leixiaoxiao7/221b-go/api/b221/v1"
	"github.com/leixiaoxiao7/221b-go/internal/authn"
	"github.com/leixiaoxiao7/221b-go/internal/conf"
	"github.com/leixiaoxiao7/221b-go/internal/service"

	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/transport/grpc"
)

// NewGRPCServer builds the public gRPC server.
func NewGRPCServer(logger *slog.Logger, c *conf.Server, secret, audience string, investigation *service.InvestigationService) *grpc.Server {
	middlewares := []middleware.Middleware{recovery.Recovery()}

	// Add request logging middleware
	if logger != nil {
		middlewares = append(middlewares, GRPCLogging(logger))
	}

	// Add authentication middleware
	middlewares = append(middlewares, authn.GRPC(logger, secret, audience))

	mws := []grpc.ServerOption{
		grpc.Middleware(middlewares...),
	}

	if c != nil && c.Grpc != nil {
		if c.Grpc.Network != "" {
			mws = append(mws, grpc.Network(c.Grpc.Network))
		}
		if c.Grpc.Addr != "" {
			mws = append(mws, grpc.Address(c.Grpc.Addr))
		}
		if c.Grpc.Timeout != nil {
			mws = append(mws, grpc.Timeout(c.Grpc.Timeout.AsDuration()))
		}
	}

	srv := grpc.NewServer(mws...)
	v1.RegisterInvestigationServer(srv, investigation)
	return srv
}
