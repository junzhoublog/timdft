package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// AgentBootstrap is the current, task-start view of TIMDFT's shared agent
// rules. RulesVersion changes whenever the effective skill-derived rules change.
type AgentBootstrap struct {
	RulesVersion string      `json:"rulesVersion"`
	Instructions string      `json:"instructions"`
	Skills       []SkillMeta `json:"skills"`
}

// Bootstrap builds a fresh snapshot on every call. The initialize instructions
// remain useful at connection time, while this snapshot prevents long-lived
// MCP clients from acting on stale skill excerpts after an update.
func (s *Server) Bootstrap() (AgentBootstrap, error) {
	instructions := s.buildInstructions()
	digest := sha256.Sum256([]byte(instructions))
	var skills []SkillMeta
	if s.env.SkillsList != nil {
		var err error
		skills, err = s.env.SkillsList()
		if err != nil {
			return AgentBootstrap{}, err
		}
	}
	return AgentBootstrap{
		RulesVersion: hex.EncodeToString(digest[:]),
		Instructions: instructions,
		Skills:       skills,
	}, nil
}

func (s *Server) registerBootstrapTool(srv *sdkmcp.Server) {
	addAuditedTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_agent_bootstrap",
		Description: "Call at the start of every new maintenance task. Returns the current shared discipline, KB and NetCfg rules, their version, and enabled skills. Refresh before acting when rulesVersion changes.",
	}, s.toolAgentBootstrap)
}

func (s *Server) toolAgentBootstrap(ctx context.Context, req *sdkmcp.CallToolRequest, in struct{}) (*sdkmcp.CallToolResult, AgentBootstrap, error) {
	out, err := s.Bootstrap()
	if err != nil {
		return nil, AgentBootstrap{}, err
	}
	// Fetching the bootstrap is the client's acknowledgement of this rules
	// version; write tools stay blocked until it matches the current one.
	s.noteRulesReceipt(ctx, out.RulesVersion)
	s.opsAppend("timdft_agent_bootstrap", out.RulesVersion, "ok")
	return nil, out, nil
}
