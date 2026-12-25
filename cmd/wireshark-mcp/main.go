package main

import (
	"context"
	"fmt"
	"os"

	timdftmcp "github.com/junzhoublog/timdft/backend/mcp"
	"github.com/junzhoublog/timdft/backend/wireshark"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// wireshark-mcp is intentionally a separate stdio process. TIMDFT manages its
// lifecycle and tool discovery in the same way as Playwright; no Python process
// or independent user-managed MCP server is required.
func main() {
	s := timdftmcp.NewServer(timdftmcp.Env{
		Wireshark: wireshark.NewService(),
		Policy:    func() timdftmcp.Policy { return timdftmcp.PolicyBypass },
		Audit:     func(timdftmcp.AuditEntry) {},
	})
	if err := s.WiresharkToolServer().Run(context.Background(), &sdkmcp.StdioTransport{}); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
