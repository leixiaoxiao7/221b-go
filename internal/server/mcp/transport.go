package mcp

import "context"

// KratosServer adapts AgentDoor to kratos transport.Server.
type KratosServer struct {
	door *AgentDoor
}

// NewKratosServer wraps an agent door for use with kratos.App.
func NewKratosServer(door *AgentDoor) *KratosServer {
	return &KratosServer{door: door}
}

// Start listens and serves the agent HTTP API (:8100).
func (s *KratosServer) Start(ctx context.Context) error {
	return s.door.Start(ctx)
}

// Stop shuts down the agent HTTP server.
func (s *KratosServer) Stop(ctx context.Context) error {
	return s.door.Stop(ctx)
}