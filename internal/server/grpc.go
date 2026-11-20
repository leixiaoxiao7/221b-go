package server

import (
	v1 "github.com/yourname/b221/api/b221/v1"
	"github.com/yourname/b221/internal/authn"
	"github.com/yourname/b221/internal/conf"
	"github.com/yourname/b221/internal/service"

	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/transport/grpc"
)

// NewGRPCServer builds the public gRPC server.
func NewGRPCServer(c *conf.Server, secret, audience string, investigation *service.InvestigationService) *grpc.Server {
	mws := []grpc.ServerOption{
		grpc.Middleware(
			authn.GRPC(secret, audience),
			recovery.Recovery(),
		),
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
