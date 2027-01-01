package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerTools installs the four tool groups on the SDK server. All groups
// are always available; side effects are governed by the approval policy
// (gateExec) and every call is audited.
func (s *Server) registerTools(srv *mcp.Server) {
	s.resetArgSchemas()
	s.registerBootstrapTool(srv)
	s.registerAgentRouteTool(srv)
	connectionsDesc := "List saved connection profiles with safe metadata only. Use connectionId with connect. " +
		"Browser connections (type=browser) can also be opened with connect, then driven with the browser_* tools."
	sessionsDesc := "List live sessions. SSH sessions take exec_command; browser sessions (type=browser) take session_id with " +
		"the browser_* tools and also carry cdpPort."
	if s.execMode() == ModeForeground {
		connectionsDesc = "List saved text-terminal profiles (SSH, local, WSL, telnet, mosh, serial, TCP) and browser connections (device Web UI). No credentials are returned. Use connection_id with connect. Unsaved local/WSL terminals can also be opened with connect."
		sessionsDesc = "List all text-terminal sessions (local, WSL, SSH, telnet, mosh, serial, TCP) and browser sessions (device Web UI). Terminal sessions take session_id with the foreground tools; browser sessions take session_id with the browser_* tools."
	}
	// ── Discovery group ─────────────────────────────────────────────
	addTool(s, srv, &mcp.Tool{
		Name:        "list_connections",
		Description: connectionsDesc,
	}, s.toolListConnections)

	addTool(s, srv, &mcp.Tool{
		Name:        "list_sessions",
		Description: sessionsDesc,
	}, s.toolListSessions)

	// ── Exec group ──────────────────────────────────────────────────
	if s.execMode() == ModeForeground {
		addTool(s, srv, &mcp.Tool{
			Name:        "connect",
			Description: "Open a visible terminal from connection_id in list_connections (SSH, local, WSL, telnet, mosh, serial, TCP or browser). A browser connection opens the device Web UI in the app's embedded browser tab by default (an external browser window is the fallback when the embedded view is unavailable). Without a saved profile, set type=local or wsl and optionally shell_path. Returns session_id; wait for connected status in list_sessions before executing.",
		}, s.toolConnectTerminal)
	} else {
		addTool(s, srv, &mcp.Tool{
			Name:        "connect",
			Description: "Open a background SSH session from a saved connectionId in list_connections. The user can view the terminal in the MCP sessions menu. A browser connection (type=browser) opens the device Web UI in the app's embedded browser tab by default (an external browser window is the fallback when the embedded view is unavailable), ready for the browser_* tools. Wait for connected status in list_sessions before executing.",
		}, s.toolConnect)
	}

	if s.execMode() != ModeForeground {
		addTool(s, srv, &mcp.Tool{
			Name: "exec_command",
			Description: "Run a shell command on a remote host over an existing connected uniTerm SSH session (non-interactive; separate stdout/stderr; real exit code). " +
				"Prefer this over writing into the user's terminal. Long-running commands (longer than ~20s) return a commandId you can poll with get_command_output. " +
				"Each command may require user approval in the uniTerm window.",
		}, s.toolExecCommand)

		addTool(s, srv, &mcp.Tool{
			Name:        "get_command_output",
			Description: "Fetch output (and status) of a command started by exec_command, by commandId. Supports paging via offset. Use for long-running commands.",
		}, s.toolGetCommandOutput)

		addTool(s, srv, &mcp.Tool{
			Name:        "interrupt_command",
			Description: "Send a signal (SIGINT/SIGTERM/SIGKILL) to a still-running command started via exec_command.",
		}, s.toolInterruptCommand)
	}

	// ── Files group (SFTP over the session's connection) ─────────────
	// ── Unified async-job group (timdft_exec / result / interrupt) ──
	s.registerJobTools(srv)

	s.registerFileTools(srv)

	// ── TIMDFT discipline group (script / backup / audit / save gate) ──
	s.registerDisciplineTools(srv)

	// ── TIMDFT configuration comparison (five-step discipline, step 4) ──
	s.registerConfigDiffTool(srv)

	// ── TIMDFT knowledge base group (search / show / query / docs / images) ──
	s.registerKBTools(srv)

	// ── TIMDFT skills group (list / read built-in telecom I&M skills) ──
	s.registerSkillTools(srv)

	// ── NetCfg 生成后自动预检（validate_config.py 回灌） ──
	s.registerNetcfgTools(srv)

	// ── TIMDFT draw.io group (topology create / png / pdf) ──
	s.registerDrawioTools(srv)

	// ── Browser group (device Web UI over CDP) ──
	s.registerBrowserTools(srv)

	// ── Network maintenance toolbox (ping/tracert/ipcheck/sessions/wifi/speed) ──
	s.registerNetopsTools(srv)

	// ── netops 只读补充工具（子网/IP信息/MAC/路由/连接测试等 Go 实现） ──
	s.registerNetopsExtraTools(srv)
	// ── 工具箱 23 项功能独立工具 + 能力目录（v1.5.78 / F64） ──
	s.registerNetopsFeatureTools(srv)
}

// ── Inputs / outputs ────────────────────────────────────────────

type listConnectionsIn struct{}
type listConnectionsOut struct {
	Connections []ConnectionSummary `json:"connections"`
}

type listSessionsIn struct{}
type listSessionsOut struct {
	Sessions []SessionSummary `json:"sessions"`
}

type connectIn struct {
	ConnectionID string `json:"connectionId" jsonschema:"the connection id from list_connections"`
}
type connectOut struct {
	SessionID string `json:"sessionId"`
}

// IsTerminalType excludes graphical, database and file-transfer sessions.
func IsTerminalType(kind string) bool {
	switch kind {
	case "ssh", "local", "wsl", "telnet", "mosh", "serial", "tcp", "browser":
		return true
	}
	return false
}

type connectTerminalIn struct {
	ConnectionID string `json:"connection_id,omitempty" jsonschema:"saved terminal connection id from list_connections"`
	Type         string `json:"type,omitempty" jsonschema:"local or wsl when connection_id is omitted; saved profiles select their own type"`
	ShellPath    string `json:"shell_path,omitempty" jsonschema:"local shell executable or wsl://distribution; only for terminals without a saved profile"`
}

type connectTerminalOut struct {
	SessionID string `json:"session_id"`
}

func (s *Server) toolConnectTerminal(ctx context.Context, req *mcp.CallToolRequest, in connectTerminalIn) (*mcp.CallToolResult, connectTerminalOut, error) {
	if in.ConnectionID != "" && (in.Type != "" || in.ShellPath != "") {
		return nil, connectTerminalOut{}, fmt.Errorf("connection_id cannot be combined with type or shell_path")
	}
	if in.ConnectionID == "" && in.Type != "local" && in.Type != "wsl" {
		return nil, connectTerminalOut{}, fmt.Errorf("provide connection_id, or type=local|wsl")
	}
	if in.Type == "wsl" && (!strings.HasPrefix(strings.ToLower(in.ShellPath), "wsl://") || len(in.ShellPath) <= len("wsl://")) {
		return nil, connectTerminalOut{}, fmt.Errorf("WSL requires shell_path=wsl://distribution")
	}
	if s.env.OpenTerminal == nil {
		return nil, connectTerminalOut{}, fmt.Errorf("terminal creation unavailable")
	}
	target := in.ConnectionID
	if target == "" {
		target = in.Type + ":" + in.ShellPath
	}
	if err := s.gateConnect(ctx, req, target); err != nil {
		return nil, connectTerminalOut{}, err
	}
	id, err := s.env.OpenTerminal(in.ConnectionID, in.Type, in.ShellPath)
	s.audit(ctx, req, "connect", target, id, nil, err)
	if err != nil {
		return nil, connectTerminalOut{}, err
	}
	return nil, connectTerminalOut{SessionID: id}, nil
}

type execIn struct {
	SessionID   string `json:"sessionId" jsonschema:"session id from list_sessions / connect"`
	Command     string `json:"command" jsonschema:"shell command to execute"`
	TimeoutMs   int    `json:"timeoutMs,omitempty" jsonschema:"sync wait budget in ms before going async (default 20000)"`
	HardLimitMs int    `json:"hardLimitMs,omitempty" jsonschema:"hard runtime cap in ms (default 300000)"`
}
type execOut struct {
	CommandID string `json:"commandId,omitempty"`
	Async     bool   `json:"async,omitempty"`
	Stdout    string `json:"stdout,omitempty"`
	Stderr    string `json:"stderr,omitempty"`
	ExitCode  int    `json:"exitCode"`
	Truncated bool   `json:"truncated,omitempty"`
}

type getOutputIn struct {
	CommandID string `json:"commandId" jsonschema:"command id returned by exec_command"`
	Offset    int    `json:"offset,omitempty" jsonschema:"byte offset to resume from (default 0)"`
}
type getOutputOut struct {
	CommandID  string `json:"commandId"`
	State      string `json:"state"` // running | exited | error | session_closed
	Stdout     string `json:"stdout,omitempty"`
	Stderr     string `json:"stderr,omitempty"`
	ExitCode   int    `json:"exitCode,omitempty"`
	NextOffset int    `json:"nextOffset"`
	Truncated  bool   `json:"truncated,omitempty"`
}

type interruptIn struct {
	CommandID string `json:"commandId" jsonschema:"command id from exec_command"`
	Signal    string `json:"signal,omitempty" jsonschema:"SIGINT (default), SIGTERM or SIGKILL"`
}
type interruptOut struct{}

// ── Handlers ─────────────────────────────────────────────────────

func (s *Server) toolListConnections(ctx context.Context, req *mcp.CallToolRequest, _ listConnectionsIn) (*mcp.CallToolResult, listConnectionsOut, error) {
	conns := s.env.ListConnections()
	if conns == nil {
		conns = []ConnectionSummary{}
	}
	s.audit(ctx, req, "list_connections", "", "", nil, nil)
	return nil, listConnectionsOut{Connections: conns}, nil
}

func (s *Server) toolListSessions(ctx context.Context, req *mcp.CallToolRequest, _ listSessionsIn) (*mcp.CallToolResult, listSessionsOut, error) {
	sessions := s.env.ListSessions()
	if sessions == nil {
		sessions = []SessionSummary{}
	}
	s.audit(ctx, req, "list_sessions", "", "", nil, nil)
	return nil, listSessionsOut{Sessions: sessions}, nil
}

func (s *Server) toolConnect(ctx context.Context, req *mcp.CallToolRequest, in connectIn) (*mcp.CallToolResult, connectOut, error) {
	if strings.TrimSpace(in.ConnectionID) == "" {
		return nil, connectOut{}, fmt.Errorf("connectionId is required")
	}
	if err := s.gateConnect(ctx, req, in.ConnectionID); err != nil {
		return nil, connectOut{}, err
	}
	sid, err := s.env.Connect(in.ConnectionID)
	if err != nil {
		s.audit(ctx, req, "connect", in.ConnectionID, "", nil, err)
		return nil, connectOut{}, err
	}
	s.audit(ctx, req, "connect", in.ConnectionID, sid, nil, nil)
	return nil, connectOut{SessionID: sid}, nil
}

func (s *Server) toolExecCommand(ctx context.Context, req *mcp.CallToolRequest, in execIn) (*mcp.CallToolResult, execOut, error) {
	if strings.TrimSpace(in.SessionID) == "" {
		return nil, execOut{}, fmt.Errorf("sessionId is required")
	}
	if strings.TrimSpace(in.Command) == "" {
		return nil, execOut{}, fmt.Errorf("command is required")
	}

	// 本地 shell 与设备终端隔离（F12）：设备 CLI 上的本地解释器命令改投本机
	// local 终端执行，避免把脚本/配置文本写进在网设备。
	if s.shouldUseLocalShell(in.SessionID, in.Command) {
		out, err := s.execLocalShell(ctx, req, in.Command)
		return nil, execOut{Stdout: out, Stderr: "", ExitCode: 0}, err
	}

	exec, ok := s.env.Sessions(in.SessionID)
	if !ok {
		return nil, execOut{}, fmt.Errorf("session %s not found (use list_sessions)", in.SessionID)
	}

	syncTimeout := in.TimeoutMs
	if syncTimeout <= 0 {
		syncTimeout = int(DefaultSyncTimeout / time.Millisecond)
	}
	hardTimeout := in.HardLimitMs
	if hardTimeout <= 0 {
		hardTimeout = int(DefaultCommandTimeout / time.Millisecond)
	}
	if hardTimeout < syncTimeout {
		hardTimeout = syncTimeout
	}
	maxOutput := DefaultMaxOutputBytes

	// Approval gate: every exec path (sync or async) goes through the policy
	// engine before any byte leaves the machine.
	risk := classifyCommand(in.Command)
	if classifyDownloadPipe(in.Command) {
		risk = RiskDangerous
	}
	if err := s.gateExec(ctx, req, in.SessionID, in.Command, risk); err != nil {
		return nil, execOut{}, err
	}

	stdout, stderr, exitCode, cmdID, err := exec.MCPExec(in.Command, syncTimeout, hardTimeout, maxOutput)
	out := execOut{ExitCode: exitCode}
	if cmdID != "" {
		out.CommandID = cmdID
		out.Async = true
	} else {
		// MCPExec returns the raw capture; truncate for display only.
		out.Stdout = string(truncateBytes(stdout, maxOutput))
		out.Stderr = string(truncateBytes(stderr, maxOutput))
		out.ExitCode = exitCode
		out.Truncated = len(stdout) > maxOutput || len(stderr) > maxOutput
	}
	s.audit(ctx, req, "exec_command", in.SessionID, in.Command, &exitCode, err)
	return nil, out, err
}

func (s *Server) toolGetCommandOutput(ctx context.Context, req *mcp.CallToolRequest, in getOutputIn) (*mcp.CallToolResult, getOutputOut, error) {
	if strings.TrimSpace(in.CommandID) == "" {
		return nil, getOutputOut{}, fmt.Errorf("commandId is required")
	}
	// The command registry is resolved via Env.Commands (App layer owns the
	// session→command mapping).
	sid, exec, ok := s.env.Commands(in.CommandID)
	if !ok || exec == nil {
		return nil, getOutputOut{}, fmt.Errorf("command %s not found or expired", in.CommandID)
	}
	stdout, stderr, exitCode, state, err := exec.MCPLatestOutput(in.CommandID, in.Offset, DefaultMaxOutputBytes)
	out := getOutputOut{
		CommandID:  in.CommandID,
		State:      state,
		Stdout:     string(stdout),
		Stderr:     string(stderr),
		ExitCode:   exitCode,
		NextOffset: in.Offset + len(stdout),
		Truncated:  len(stdout) >= DefaultMaxOutputBytes || len(stderr) >= DefaultMaxOutputBytes,
	}
	s.audit(ctx, req, "get_command_output", sid, "", &exitCode, err)
	return nil, out, nil
}

func (s *Server) toolInterruptCommand(ctx context.Context, req *mcp.CallToolRequest, in interruptIn) (*mcp.CallToolResult, interruptOut, error) {
	if strings.TrimSpace(in.CommandID) == "" {
		return nil, interruptOut{}, fmt.Errorf("commandId is required")
	}

	_, exec, ok := s.env.Commands(in.CommandID)
	if !ok || exec == nil {
		return nil, interruptOut{}, fmt.Errorf("command %s not found or expired", in.CommandID)
	}
	sig := in.Signal
	if sig == "" {
		sig = "SIGINT"
	}
	err := exec.MCPInterrupt(in.CommandID, sig)
	s.audit(ctx, req, "interrupt_command", "", in.CommandID, nil, err)
	return nil, interruptOut{}, err
}

// ── Approval gating ──────────────────────────────────────────────

// policyFor picks the approval policy for one tool call (F70). Calls carrying a
// client token came from an external MCP agent → mcp.Env.Policy (TIMDFT MCP
// settings). Token-less calls are the built-in AI (in-process session +
// RunBuiltinRemoteTool → BuiltinPolicy, the AI panel's mode button). The two
// settings never affect each other.
func (s *Server) policyFor(ctx context.Context) Policy {
	if tokenClient(ctx) == "" && s.env.BuiltinPolicy != nil {
		return s.env.BuiltinPolicy()
	}
	return s.env.Policy()
}

// gateExec applies the policy matrix and, when needed, asks the user.
func (s *Server) gateExec(ctx context.Context, req *mcp.CallToolRequest, sessionID, command string, risk RiskClass) error {
	policy := s.policyFor(ctx)
	needsDialog := false
	switch policy {
	case PolicyConfirmAll:
		needsDialog = true
	case PolicyConfirmWrite:
		needsDialog = risk >= RiskWrite
	case PolicyConfirmDangerous:
		// Exact dangerous only (F46): RiskUnknown (3) sits after RiskDangerous
		// numerically, and ">= RiskDangerous" made an unknown-grade command
		// (e.g. a display … | include … read before the filter fix) prompt
		// under the dangerous-only tier. Unknown stays covered by
		// confirm_write (risk >= RiskWrite) and confirm_all.
		needsDialog = risk == RiskDangerous
	case PolicyBypass:
		// Ordinary commands bypass approval, including dangerous ones. The
		// echoed-output backstop below still confirms copied commands.
		needsDialog = false
	}
	// confirm_all 下只读浏览（browser_* 的读取类工具）免审批，其它只读命令仍逐条审批。
	// 这样「全部确认」不会被内部策略降级为「写指令确认」（F11）。
	if policy == PolicyConfirmAll && risk == RiskRead && strings.HasPrefix(command, "browser_") {
		needsDialog = false
	}
	// F66：网络工具箱与抓包工具的**只读**调用在所有档位都免命令审批——
	// timdft_netops_*（ping/子网/ARP/扫描/分析等只读探测）与 wireshark_*（状态、接口、
	// 引导、pcap 统计与解码）不改设备或本机状态，无需逐条弹窗。
	// 不豁免：压测、服务启停、WiFi 密码 show、防火墙启停、全端口扫描、capture_live、
	// netops_run 的 Confirm 压测（RiskWrite/RiskDangerous，仍按原策略确认）。
	// 反注入回显防线（commandEchoesObservedOutput）仍优先于本豁免。
	if risk == RiskRead && (strings.HasPrefix(command, "timdft_netops_") || strings.HasPrefix(command, "wireshark_")) {
		needsDialog = false
	}
	// Echoed rule (anti-injection): a command copied out of recently observed
	// tool output is a replay of injected content — confirm it regardless of
	// graded risk. Both the built-in AI and external MCP keep this backstop
	// active even in bypass mode.
	if s.commandEchoesObservedOutput(command) {
		needsDialog = true
	}
	if !needsDialog {
		return nil
	}
	return s.requestApproval(ctx, req, sessionID, command)
}

// normalizeObservedLine strips whitespace runs for comparison, so prompt
// prefixes and reflowed spacing do not prevent a match.
func normalizeObservedLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, s)
}

// noteObservedOutput records tool output as observed text. excludeCommand is
// the command that produced it: lines echoing it are dropped so re-running
// one's own diagnostic is not mistaken for a copied/injected command.
func (s *Server) noteObservedOutput(text, excludeCommand string) {
	if text == "" {
		return
	}
	s.observedMu.Lock()
	defer s.observedMu.Unlock()
	excl := normalizeObservedLine(excludeCommand)
	const limit = 64 * 1024
	for _, raw := range strings.Split(text, "\n") {
		line := normalizeObservedLine(raw)
		if line == "" {
			continue
		}
		if excl != "" && strings.Contains(line, excl) {
			continue
		}
		s.observedLines = append(s.observedLines, line)
		s.observedSize += len(line) + 1
	}
	for s.observedSize > limit && len(s.observedLines) > 0 {
		s.observedSize -= len(s.observedLines[0]) + 1
		s.observedLines = s.observedLines[1:]
	}
}

// commandEchoesObservedOutput reports whether command appears (normalized) in
// recently observed tool output. Callers must treat this only as "requires the
// normal confirmation dialog", never as automatic rejection. Trivial commands
// are too likely to appear incidentally: require some length. The shape-char
// gate the panel uses (shell pipes/redirections) does not fit netdev device
// commands — plain CLI lines carry no shell syntax, so a length gate alone
// serves there ("vlan 1" = 5 chars never matches; "interface Vlan-interface1"
// does).
func (s *Server) commandEchoesObservedOutput(command string) bool {
	s.observedMu.Lock()
	defer s.observedMu.Unlock()
	norm := normalizeObservedLine(command)
	if len(norm) < 8 {
		return false
	}
	for _, line := range s.observedLines {
		if strings.Contains(line, norm) {
			return true
		}
	}
	return false
}

func (s *Server) gateConnect(ctx context.Context, req *mcp.CallToolRequest, connectionID string) error {
	// Opening a new connection normally always confirms: it dials out with
	// stored credentials. Under bypass (全部免确认) nothing prompts at all.
	if s.policyFor(ctx) == PolicyBypass {
		return nil
	}
	return s.requestApproval(ctx, req, connectionID, "")
}

func (s *Server) requestApproval(ctx context.Context, req *mcp.CallToolRequest, target, command string) error {
	_, err := s.requestApprovalResult(ctx, req, target, command)
	return err
}

// requestApprovalResult returns the approval identity so a full change plan can
// bind the user's decision to its change_id and script hash.
func (s *Server) requestApprovalResult(ctx context.Context, req *mcp.CallToolRequest, target, command string) (string, error) {
	id := uuid.New().String()
	areq := ApprovalRequest{
		ID:         id,
		Client:     s.clientLabel(ctx, req),
		Connection: target,
		Command:    command,
		CreatedAt:  time.Now().UnixMilli(),
	}
	err := s.env.Approve(areq)
	approved := err == nil
	s.auditApproval(req, areq, approved)
	if err != nil {
		return "", fmt.Errorf("user did not approve: %v", err)
	}
	return id, nil
}

// clientLabel names the calling agent for dialogs: the token name injected by
// the auth middleware, or the MCP clientInfo as fallback.
func (s *Server) clientLabel(ctx context.Context, req *mcp.CallToolRequest) string {
	if name, _ := ctx.Value(tokenNameContextKey{}).(string); name != "" {
		return name
	}
	if req == nil {
		// F69: 内置 AI 直连 mcpclient 的 playwright / wireshark 调用没有
		// CallToolRequest（RunBuiltinRemoteTool 传入 nil）；沿用内置会话名，
		// 与 mcp__timdft__* 的审批/审计标签保持一致。
		return "timdft-builtin-ai"
	}
	if sess := req.Session; sess != nil {
		if init := sess.InitializeParams(); init != nil && init.ClientInfo != nil {
			return init.ClientInfo.Name
		}
	}
	return "unknown"
}

// audit writes one entry (best effort).
func (s *Server) audit(ctx context.Context, req *mcp.CallToolRequest, tool, session, command string, exit *int, err error) {
	if s.env.Audit == nil {
		return
	}
	e := AuditEntry{
		Time:    time.Now().Format(time.RFC3339),
		Token:   s.clientLabel(ctx, req),
		Tool:    tool,
		Session: session,
		Command: command,
		Error:   errString(err),
	}
	if exit != nil {
		e.ExitCode = *exit
	}
	s.env.Audit(e)
}

func (s *Server) auditApproval(req *mcp.CallToolRequest, areq ApprovalRequest, approved bool) {
	if s.env.Audit == nil {
		return
	}
	s.env.Audit(AuditEntry{
		Time:     time.Now().Format(time.RFC3339),
		Token:    areq.Client,
		Tool:     "approval",
		Command:  areq.Command,
		Approved: &approved,
	})
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
