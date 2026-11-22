package copilot

import (
	"context"
	"log/slog"
)

// AgentInvoker simulates agent investigation
// This is a Phase 3 placeholder - actual investigation happens via MCP gateway
type AgentInvoker struct {
	logger *slog.Logger
}

// NewAgentInvoker creates a new agent invoker
func NewAgentInvoker(logger *slog.Logger) *AgentInvoker {
	return &AgentInvoker{
		logger: logger,
	}
}

// RunInvestigation executes investigation
func (a *AgentInvoker) RunInvestigation(ctx context.Context, tenantID, caseID, mcpToken string) error {
	a.logger.Info("Starting investigation", slog.String("case_id", caseID))

	// Phase 3: This would call the actual Agent service with the MCP token
	// For now, just log that we would start the investigation
	a.logger.Info("Investigation would be delegated to agent service",
		slog.String("case_id", caseID),
		slog.String("tenant_id", tenantID),
		slog.String("token_prefix", mcpToken[:min(10, len(mcpToken))]))

	// In production, this would:
	// 1. Call the Python agent service endpoint
	// 2. Pass the MCP token for tool access
	// 3. Monitor the investigation progress

	a.logger.Info("Investigation completed", slog.String("case_id", caseID))
	return nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
