package mcp

import (
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// InternalToolServer builds an in-process MCP server exposing session
// discovery plus the browser toolset. The built-in AI panel connects to it as
// an MCP client (no HTTP listener, no token) so chatting with the built-in AI
// can configure device web UIs in the same browser window the user sees.
func (s *Server) InternalToolServer() *sdkmcp.Server {
	srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "TIMDFT", Version: "1.0.0"}, nil)
	srv.AddReceivingMiddleware(recoverMiddleware, s.normalizeArgsMiddleware)
	s.resetArgSchemas()
	addTool(s, srv, &sdkmcp.Tool{
		Name: "list_sessions",
		Description: "List live sessions. Browser sessions (type=browser) take session_id with the browser_* tools " +
			"and also carry cdpPort (the loopback DevTools port). SSH sessions take exec_command.",
	}, s.toolListSessions)
	s.registerBrowserTools(srv)
	s.registerNetopsTools(srv)
	return srv
}