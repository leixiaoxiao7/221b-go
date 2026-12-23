package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/authn"
	"github.com/leixiaoxiao7/221b-go/internal/biz/casefeed"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/mcphandler"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

// AgentDoor is the agent-facing HTTP server.
type AgentDoor struct {
	srv     *http.Server
	tools   *mcphandler.Tools
	dlg     *authn.DelegationMiddleware
	hub     casefeed.Hub
	timeout time.Duration
}

// NewAgentDoor builds the agent door server.
func NewAgentDoor(addr string, tools *mcphandler.Tools, dlg *authn.DelegationMiddleware, hub casefeed.Hub, timeout time.Duration) *AgentDoor {
	ad := &AgentDoor{
		tools:   tools,
		dlg:     dlg,
		hub:     hub,
		timeout: timeout,
	}

	mux := http.NewServeMux()

	// MCP endpoint - simplified JSON-RPC handler
	mux.Handle("/mcp", dlg.Wrap(http.HandlerFunc(ad.handleMCP)))

	// Event posting endpoint
	mux.Handle("/internal/v1/runs/", dlg.Wrap(http.HandlerFunc(ad.handleRunEvents)))

	ad.srv = &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  timeout,
		WriteTimeout: timeout,
	}

	return ad
}

// Start starts the server.
func (ad *AgentDoor) Start(ctx context.Context) error {
	ln, err := net.Listen("tcp", ad.srv.Addr)
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		ad.srv.Shutdown(context.Background())
	}()
	return ad.srv.Serve(ln)
}

// Stop stops the server.
func (ad *AgentDoor) Stop(ctx context.Context) error {
	return ad.srv.Shutdown(ctx)
}

// handleMCP is a simplified JSON-RPC 2.0 handler for MCP.
// TODO: Replace with proper MCP SDK when available.
func (ad *AgentDoor) handleMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		JSONRPC string          `json:"jsonrpc"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
		ID      interface{}     `json:"id"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONRPCError(w, nil, -32700, "Parse error")
		return
	}

	if req.JSONRPC != "2.0" {
		writeJSONRPCError(w, req.ID, -32600, "Invalid Request")
		return
	}

	ctx := r.Context()

	switch req.Method {
	case "tools/list":
		ad.handleToolsList(w, req.ID, ctx)
	case "tools/call":
		ad.handleToolsCall(w, req.ID, req.Params, ctx)
	default:
		writeJSONRPCError(w, req.ID, -32601, "Method not found")
	}
}

func (ad *AgentDoor) handleToolsList(w http.ResponseWriter, id interface{}, ctx context.Context) {
	tools := []map[string]interface{}{
		{
			"name":        "get_case_brief",
			"description": "Get case state, evidence, and members",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"case_id": map[string]interface{}{"type": "string"},
				},
				"required": []string{"case_id"},
			},
		},
		{
			"name":        "expand_neighborhood",
			"description": "Explore graph neighborhood",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"case_id":  map[string]interface{}{"type": "string"},
					"node_id":  map[string]interface{}{"type": "string"},
					"max_hops": map[string]interface{}{"type": "integer"},
				},
				"required": []string{"case_id"},
			},
		},
		{
			"name":        "trace_funds",
			"description": "Trace fund flows",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"case_id":          map[string]interface{}{"type": "string"},
					"from_account":     map[string]interface{}{"type": "string"},
					"to_account":       map[string]interface{}{"type": "string"},
					"since":            map[string]interface{}{"type": "string"},
					"until":            map[string]interface{}{"type": "string"},
					"min_amount_minor": map[string]interface{}{"type": "integer"},
					"max_hops":         map[string]interface{}{"type": "integer"},
					"max_paths":        map[string]interface{}{"type": "integer"},
				},
				"required": []string{"case_id", "from_account", "since", "until"},
			},
		},
		{
			"name":        "radix_search",
			"description": "Search external records",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"case_id":   map[string]interface{}{"type": "string"},
					"name":      map[string]interface{}{"type": "string"},
					"name_lang": map[string]interface{}{"type": "string"},
					"kinds":     map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
				},
				"required": []string{"case_id", "name", "kinds"},
			},
		},
		{
			"name":        "propose_finding",
			"description": "Submit investigation findings",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"case_id":         map[string]interface{}{"type": "string"},
					"typology":        map[string]interface{}{"type": "string"},
					"claims":          map[string]interface{}{"type": "array"},
					"report_draft_md": map[string]interface{}{"type": "string"},
				},
				"required": []string{"case_id", "typology", "claims"},
			},
		},
	}

	writeJSONRPCResult(w, id, map[string]interface{}{"tools": tools})
}

func (ad *AgentDoor) handleToolsCall(w http.ResponseWriter, id interface{}, params json.RawMessage, ctx context.Context) {
	var callReq struct {
		Name      string                 `json:"name"`
		Arguments map[string]interface{} `json:"arguments"`
	}

	if err := json.Unmarshal(params, &callReq); err != nil {
		writeJSONRPCError(w, id, -32602, "Invalid params")
		return
	}

	var result interface{}
	var err error

	switch callReq.Name {
	case "get_case_brief":
		var input mcphandler.GetCaseBriefInput
		if err := remarshal(callReq.Arguments, &input); err == nil {
			result, err = ad.tools.GetCaseBrief(ctx, input)
		}
	case "expand_neighborhood":
		var input mcphandler.ExpandNeighborhoodInput
		if err := remarshal(callReq.Arguments, &input); err == nil {
			result, err = ad.tools.ExpandNeighborhood(ctx, input)
		}
	case "trace_funds":
		var input mcphandler.TraceFundsInput
		if err := remarshal(callReq.Arguments, &input); err == nil {
			result, err = ad.tools.TraceFunds(ctx, input)
		}
	case "radix_search":
		var input mcphandler.RadixSearchInput
		if err := remarshal(callReq.Arguments, &input); err == nil {
			result, err = ad.tools.RadixSearch(ctx, input)
		}
	case "propose_finding":
		var input mcphandler.ProposeFindingInput
		if err := remarshal(callReq.Arguments, &input); err == nil {
			result, err = ad.tools.ProposeFinding(ctx, input)
		}
	default:
		writeJSONRPCError(w, id, -32601, "Tool not found")
		return
	}

	if err != nil {
		writeJSONRPCError(w, id, -32603, err.Error())
		return
	}

	text, err := encodeToolResultJSON(result)
	if err != nil {
		writeJSONRPCError(w, id, -32603, err.Error())
		return
	}

	writeJSONRPCResult(w, id, map[string]interface{}{"content": []interface{}{
		map[string]interface{}{"type": "text", "text": text},
	}})
}

// encodeToolResultJSON serializes tool output for MCP clients (Python json.loads).
func encodeToolResultJSON(result interface{}) (string, error) {
	if result == nil {
		return "null", nil
	}
	b, err := json.Marshal(result)
	if err != nil {
		return "", fmt.Errorf("marshal tool result: %w", err)
	}
	return string(b), nil
}

func (ad *AgentDoor) handleRunEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Extract run_id from path: /internal/v1/runs/{run_id}/events
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/internal/v1/runs/"), "/")
	if len(parts) < 2 || parts[1] != "events" {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	urlRunID := parts[0]

	// Verify run_id in token matches URL
	tokenRunID, ok := principal.RunIDFrom(r.Context())
	if !ok || tokenRunID != urlRunID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	p, _ := principal.From(r.Context())

	var events []struct {
		Type    string                 `json:"type"`
		Payload map[string]interface{} `json:"payload"`
	}

	if err := json.NewDecoder(r.Body).Decode(&events); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	// Publish ephemeral events
	for _, ev := range events {
		ad.hub.Publish(model.Event{
			Seq:       0, // ephemeral
			TenantID:  p.Tenant,
			CaseID:    p.CaseID,
			Type:      ev.Type,
			ActorSub:  p.Sub,
			ActorAct:  p.Act,
			Payload:   ev.Payload,
			Ephemeral: true,
			At:        time.Now().UTC(),
		})
	}

	w.WriteHeader(http.StatusAccepted)
}

func writeJSONRPCResult(w http.ResponseWriter, id interface{}, result interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"jsonrpc": "2.0",
		"result":  result,
		"id":      id,
	})
}

func writeJSONRPCError(w http.ResponseWriter, id interface{}, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK) // JSON-RPC errors are still 200
	json.NewEncoder(w).Encode(map[string]interface{}{
		"jsonrpc": "2.0",
		"error": map[string]interface{}{
			"code":    code,
			"message": message,
		},
		"id": id,
	})
}

func remarshal(from, to interface{}) error {
	b, err := json.Marshal(from)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, to)
}
