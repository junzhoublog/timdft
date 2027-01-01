package mcp

import "context"

// BuiltinAgentResult is returned by the Wails-only built-in Agent execution
// entry. Shell commands return JobID for the existing poll loop; device
// commands return a completed output snapshot from the shared vendor executor.
type BuiltinAgentResult struct {
	JobID    string `json:"job_id,omitempty"`
	Stdout   string `json:"stdout,omitempty"`
	State    string `json:"state"`
	ExitCode int    `json:"exit_code"`
}

type builtinAgentApprovedKey struct{}

// ExecuteBuiltinAgentCommand is called only by the App's Wails entry after the
// built-in AI's own risk gate. The approval marker is server-side context, not
// an MCP argument; external MCP calls never receive it and still gate normally.
func (s *Server) ExecuteBuiltinAgentCommand(ctx context.Context, sessionID, command string) (string, error) {
	if err := s.PrepareForegroundCommand(sessionID, command); err != nil {
		return "", err
	}
	ctx = context.WithValue(ctx, builtinAgentApprovedKey{}, true)
	return s.execNetdevCommand(ctx, nil, sessionID, command)
}
