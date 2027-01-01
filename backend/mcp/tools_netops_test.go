package mcp

import (
	"testing"

	"github.com/junzhoublog/timdft/backend/netops"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Every netops tool must register without panicking. The MCP SDK requires each
// tool's output schema to be an object, so a handler returning a bare slice
// crashes AddTool during ServiceStartup and the GUI exits with code 1
// (regression: timdft_netops_pingmulti returned []netops.HostPingSummary).
func TestRegisterNetopsToolsOutputSchemas(t *testing.T) {
	s := NewServer(Env{Netops: &netops.Service{}})
	srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "test", Version: "1"}, nil)
	s.registerNetopsTools(srv)
}
