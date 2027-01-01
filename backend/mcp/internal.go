package mcp

import (
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// InternalToolServer builds an in-process MCP server exposing session
// discovery plus the browser and NetOps toolsets. Wireshark runs as a separate
// stdio process, like Playwright, instead of being native to the main app.
func (s *Server) InternalToolServer() *sdkmcp.Server {
	srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "TIMDFT", Version: "1.0.0"}, s.serverOptions())
	srv.AddReceivingMiddleware(recoverMiddleware, s.normalizeArgsMiddleware)
	s.resetArgSchemas()
	addTool(s, srv, &sdkmcp.Tool{
		Name: "list_sessions",
		Description: "List live sessions. Browser sessions (type=browser) take session_id with the browser_* tools " +
			"and also carry cdpPort (the loopback DevTools port). SSH sessions take exec_command.",
	}, s.toolListSessions)
	s.registerBrowserTools(srv)
	s.registerNetopsTools(srv)
	// Built-in AI and external agents share the same telecom capabilities and
	// backend approval policy. No HTTP listener or token is involved internally.
	s.registerJobTools(srv)
	s.registerDisciplineTools(srv)
	s.registerConfigDiffTool(srv)
	s.registerKBTools(srv)
	s.registerSkillTools(srv)
	s.registerNetcfgTools(srv)
	s.registerNetopsExtraTools(srv)
	s.registerNetopsFeatureTools(srv)
	// F69: 与外接 MCP 对齐——拓扑绘图组（serial-console-ops 技能指引的
	// timdft_topology*）与文件传输组此前只在 registerTools（外接 HTTP MCP）
	// 注册，内置 AI 看不到这些工具。
	s.registerDrawioTools(srv)
	s.registerFileTools(srv)
	s.registerBootstrapTool(srv)
	s.registerAgentRouteTool(srv)
	return srv
}

// WiresharkToolServer builds the standalone stdio server's tool surface. It is
// used by cmd/wireshark-mcp and keeps the same 12 tools and dependency guidance.
func (s *Server) WiresharkToolServer() *sdkmcp.Server {
	srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "wireshark", Version: "1.0.0"}, nil)
	srv.AddReceivingMiddleware(recoverMiddleware, s.normalizeArgsMiddleware)
	s.resetArgSchemas()
	s.registerWiresharkToolsWithPrefix(srv, "")
	return srv
}
