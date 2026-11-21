package data

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/copilot"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

// AgentClient implements AgentRunner via REST.
type AgentClient struct {
	endpoint string
	mcpURL   string
	eventsURL string
	timeout  time.Duration
	client   *http.Client
}

// NewAgentClient builds an agent client.
func NewAgentClient(endpoint, mcpURL, eventsURLPattern string, timeout time.Duration) copilot.AgentRunner {
	return &AgentClient{
		endpoint:  endpoint,
		mcpURL:    mcpURL,
		eventsURL: eventsURLPattern,
		timeout:   timeout,
		client:    &http.Client{Timeout: timeout},
	}
}

type runRequest struct {
	RunID           string `json:"run_id"`
	ThreadID        string `json:"thread_id"`
	CaseID          string `json:"case_id"`
	Question        string `json:"question"`
	DelegatedToken  string `json:"delegated_token"`
	MCPURL          string `json:"mcp_url"`
	EventsURL       string `json:"events_url"`
}

// Start sends a run request to the agent.
func (c *AgentClient) Start(ctx context.Context, run model.AgentRun, delegatedToken, question string) error {
	eventsURL := fmt.Sprintf(c.eventsURL, run.RunID)
	req := runRequest{
		RunID:          run.RunID,
		ThreadID:       run.ThreadID,
		CaseID:         run.CaseID,
		Question:       question,
		DelegatedToken: delegatedToken,
		MCPURL:         c.mcpURL,
		EventsURL:      eventsURL,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return err
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", c.endpoint+"/runs", bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusAccepted {
		return fmt.Errorf("agent returned %d", resp.StatusCode)
	}

	return nil
}
