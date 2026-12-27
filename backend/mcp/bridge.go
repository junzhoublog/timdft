package mcp

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// RemoteToolSpec describes one tool discovered on an internal MCP client (e.g.
// the Playwright client) that should be re-exposed on this MCP server so
// external agents get the same capability.
type RemoteToolSpec struct {
	Name        string
	Description string
}

// BridgeCall forwards a bridged tool invocation to the internal client.
type BridgeCall func(ctx context.Context, name string, args map[string]any) (string, error)

type bridgeOut struct {
	Text string `json:"text"`
}

// BridgeRemoteTools (re)registers forwarding tools on the live SDK server under
// prefix+Name, so external MCP agents receive the full remote toolset (e.g.
// Playwright) through this server. Re-bridging replaces same-named tools.
func (s *Server) BridgeRemoteTools(prefix string, tools []RemoteToolSpec, call BridgeCall) {
	s.mu.Lock()
	sdk := s.sdk
	s.mu.Unlock()
	if sdk == nil {
		return
	}
	for _, t := range tools {
		spec := t
		name := prefix + spec.Name
		addTool(s, sdk, &mcp.Tool{
			Name:        name,
			Description: spec.Description + " [bridged from internal " + strings.TrimSuffix(prefix, "_") + " client]",
		}, func(ctx context.Context, req *mcp.CallToolRequest, in map[string]any) (*mcp.CallToolResult, bridgeOut, error) {
			if err := s.gateExec(ctx, req, "", name, bridgeRisk(spec.Name)); err != nil {
				return nil, bridgeOut{}, err
			}
			out, err := call(ctx, spec.Name, in)
			if err != nil {
				return nil, bridgeOut{}, err
			}
			return nil, bridgeOut{Text: out}, nil
		})
	}
}

// bridgeRisk grades bridged tools: read-only inspection tools are read-level,
// everything else (interaction / navigation / evaluation) is write-level so the
// approval policy still guards state changes. The Wireshark read-only status and
// analysis helpers are read-level too; capture_live remains write-level.
func bridgeRisk(name string) RiskClass {
	switch {
	case name == "status",
		name == "list_interfaces",
		name == "capture_guide",
		name == "get_protocols",
		name == "get_packet_statistics",
		name == "conversation_stats",
		name == "io_stat",
		name == "extract_fields",
		strings.HasPrefix(name, "analyze_"):
		return RiskRead
	case strings.Contains(name, "snapshot"),
		strings.Contains(name, "screenshot"),
		strings.Contains(name, "console_messages"),
		strings.Contains(name, "network_requests"),
		strings.HasSuffix(name, "_tabs"):
		return RiskRead
	default:
		return RiskWrite
	}
}