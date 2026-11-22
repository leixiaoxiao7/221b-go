package copilot

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/leixiaoxiao7/221b-go/internal/server/rabbitmq"
)

// InvestigationTaskHandler handles investigation tasks
type InvestigationTaskHandler struct {
	agentInvoker *AgentInvoker
	logger       *slog.Logger
}

// NewInvestigationTaskHandler creates a new investigation task handler
func NewInvestigationTaskHandler(agentInvoker *AgentInvoker, logger *slog.Logger) *InvestigationTaskHandler {
	return &InvestigationTaskHandler{
		agentInvoker: agentInvoker,
		logger:       logger,
	}
}

// HandleTask implements rabbitmq.TaskHandler interface
func (h *InvestigationTaskHandler) HandleTask(ctx context.Context, task *rabbitmq.TaskMessage) error {
	if task.TaskType != "investigation.start" {
		return fmt.Errorf("unsupported task type: %s", task.TaskType)
	}

	h.logger.Info("Handling investigation.start", slog.String("case_id", task.CaseID))

	return h.agentInvoker.RunInvestigation(ctx, task.TenantID, task.CaseID, task.MCPToken)
}
