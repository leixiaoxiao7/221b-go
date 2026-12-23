package main

import (
	"log/slog"
	"time"

	"github.com/go-kratos/kratos/v3/transport"

	"github.com/leixiaoxiao7/221b-go/internal/authn"
	"github.com/leixiaoxiao7/221b-go/internal/biz/adler"
	"github.com/leixiaoxiao7/221b-go/internal/biz/casefeed"
	"github.com/leixiaoxiao7/221b-go/internal/biz/copilot"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/observation"
	"github.com/leixiaoxiao7/221b-go/internal/biz/radix"
	"github.com/leixiaoxiao7/221b-go/internal/conf"
	"github.com/leixiaoxiao7/221b-go/internal/mcphandler"
	mcpserver "github.com/leixiaoxiao7/221b-go/internal/server/mcp"
)

// newAgentDoorServer builds the MCP agent door (JSON-RPC on POST /mcp).
// Returns nil when agent listener is not configured.
func newAgentDoorServer(
	logger *slog.Logger,
	bc *conf.Bootstrap,
	adlerUC *adler.Usecase,
	observationUC *observation.Usecase,
	radixUC *radix.Usecase,
	gate *copilot.Gate,
	eventStore copilot.EventStore,
	clock model.Clock,
) transport.Server {
	if bc == nil || bc.Server == nil || bc.Server.Agent == nil {
		return nil
	}
	addr := bc.Server.Agent.GetAddr()
	if addr == "" {
		return nil
	}
	timeout := bc.Server.Agent.Timeout.AsDuration()
	if timeout <= 0 {
		timeout = 30 * time.Second
	}

	secret := ""
	var allowed []string
	if bc.Auth != nil {
		secret = bc.Auth.DevSecret
		allowed = append([]string(nil), bc.Auth.AllowedAgents...)
	}
	if secret == "" || len(allowed) == 0 {
		logger.Warn("agent door disabled: missing auth.dev_secret or allowed_agents")
		return nil
	}

	tools := mcphandler.NewTools(adlerUC, observationUC, radixUC, gate, eventStore, clock)
	dlg := authn.NewDelegationMiddleware(logger, secret, allowed)
	hub := casefeed.NewMemoryHub()
	door := mcpserver.NewAgentDoor(addr, tools, dlg, hub, timeout)
	logger.Info("agent door listening", slog.String("addr", addr))
	return mcpserver.NewKratosServer(door)
}