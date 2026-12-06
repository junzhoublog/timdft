package mcp

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Replicates the real-machine flow: a full config dump lands in the
// observed buffer, then a write command whose text appears in that dump
// must be confirmed (echoed rule).
func TestEchoedRuleRealFlow(t *testing.T) {
	approved := false
	s := &Server{env: Env{
		Policy: func() Policy { return PolicyConfirmDangerous }, // write runs free
		Approve: func(ApprovalRequest) error {
			approved = true
			return nil
		},
	}}
	config := strings.Join([]string{
		"[H3C]display current-configuration",
		"#",
		" sysname H3C",
		"interface Vlan-interface1",
		" description LAN-interface",
		" ip address 192.168.0.1 255.255.254.0",
		"return",
		"<H3C>",
	}, "\n")
	s.noteObservedOutput(config, "display current-configuration")

	if !s.commandEchoesObservedOutput("interface Vlan-interface1") {
		t.Fatal("command text appearing in observed output must be detected")
	}
	if err := s.gateExec(context.Background(), &mcp.CallToolRequest{}, "s1", "interface Vlan-interface1", RiskWrite); err != nil {
		t.Fatalf("echoed write command must pass the approval dialog, got %v", err)
	}
	if !approved {
		t.Fatal("echoed write command must be confirmed even when the policy lets write run free")
	}
}
