package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/junzhoublog/timdft/backend/log"
	"github.com/junzhoublog/timdft/backend/mcp"
	"github.com/junzhoublog/timdft/backend/netops"
	"github.com/junzhoublog/timdft/backend/session"
	"github.com/junzhoublog/timdft/backend/store"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// MCP server wiring: settings persistence (mcp.json), token management, the
// approval bridge (Wails events ↔ dialog component), audit logging, and the
// Env glue between backend/mcp and the session/connection stores.

// MCPTokenRecord is one persisted token (hash only). Tokens identify the
// client; they carry no per-tool permission profile.
type MCPTokenRecord struct {
	Name string `json:"name"`
	Hash string `json:"hash"`
}

// MCPTokensFile is the on-disk shape of mcp.json.
type MCPTokensFile struct {
	Tokens []MCPTokenRecord `json:"tokens"`
}

// MCPStatus reports runtime state to the frontend.
type MCPStatus struct {
	Running bool `json:"running"`
	Port    int  `json:"port"`
}

const mcpTokensFileName = "mcp.json"
const mcpAuditFileName = "mcp-audit.log"

func (a *App) mcpTokensPath() string {
	return filepath.Join(a.dataDir, mcpTokensFileName)
}

// mcpEnv is everything the MCP server needs from the app (shared by the
// external HTTP endpoint and the built-in AI's in-process browser tool server).
func (a *App) mcpEnv() mcp.Env {
	return mcp.Env{
		Sessions:             a.mcpSessionExec,
		Commands:             a.mcpCommandOwner,
		ListSessions:         a.mcpListSessions,
		ListConnections:      a.mcpListConnections,
		Connect:              a.mcpConnect,
		OpenTerminal:         a.mcpOpenTerminal,
		Approve:              a.mcpApprove,
		Audit:                a.mcpAudit,
		Policy:               a.mcpPolicy,
		BuiltinPolicy:        a.builtinPolicy,
		BrowserPort:          a.mcpBrowserPort,
		Netops:               &netops.Service{},
		NetopsPSRun:          a.NetopsPSRun,
		NetopsCameraSnapshot: a.NetopsCameraSnapshot,
		NetopsLocalService:   a.mcpLocalService,
		NetopsFirewall:       a.mcpFirewall,
		NetcfgValidate:       a.netcfgValidate,
		BrowserFocus: func(port int) {
			if p := a.ensureCDPProxy(); p != nil {
				p.SetTarget(port)
			}
		},
		ResolveToken:     a.mcpResolveToken,
		ResolveTokenInfo: a.mcpResolveTokenInfo,
		FileSession:      a.mcpFileSession,
		Foreground:       a,
		ExecMode:         a.mcpExecMode,
		Capture:          a.CaptureScreen,
		SendKey:          a.SendKey,
		Collect:          a.StartForegroundCapture,
		SessionShell:     a.mcpSessionShell,
		DeviceName:       a.mcpDeviceName,
		OpsLogDir:        a.mcpOpsDir,
		StateDir:         func() string { return a.dataDir },
		BackupsDir:       a.mcpBackupsDir,
		SkillsList:       a.mcpListSkills,
		SkillRead:        a.mcpReadSkill,
		DrawioDir:        a.mcpDrawioDir,
		DrawioOutputDir:  a.mcpDrawioOutputDir,
	}
}

// mcpServer is lazily created once stores are ready.
func (a *App) ensureMCPServer() *mcp.Server {
	a.mcpOnce.Do(func() {
		a.mcpServer = mcp.NewServer(a.mcpEnv())
	})
	return a.mcpServer
}

// StartMCP brings the MCP endpoint up per local state and installs the
// active token set. Called from initStores (auto-start) and from
// SaveLocalState when the user toggles the switch.
func (a *App) StartMCP() error {
	// Server mode: the MCP endpoint binds a worker's loopback port, which is
	// unreachable from outside the container (and collides across tenants).
	// The feature is disabled entirely; the settings entry is hidden too.
	if serverMode {
		return nil
	}
	if a.localStateStore == nil {
		return fmt.Errorf("local state store not initialized")
	}
	srv := a.ensureMCPServer()
	state, err := a.localStateStore.Load()
	if err != nil {
		return err
	}
	cfg := state.MCP
	limit := 0
	if cfg != nil {
		limit = cfg.MaxConcurrentCommands
	}
	session.SetMCPMaxConcurrentCommands(limit)
	a.jobRegistry().SetMaxConcurrent(limit)
	if cfg == nil || !cfg.Enabled {
		srv.Stop()
		return nil
	}
	srv.SetTokens(a.mcpLoadTokens())
	port := mcp.DefaultPort
	if cfg.Port > 0 {
		port = cfg.Port
	}
	if err := srv.Start(port, cfg.AllowRemote); err != nil {
		return err
	}
	a.tryBridgePlaywright()
	a.tryBridgeWireshark()
	return nil
}

// EnsureMCPRunning starts the MCP endpoint immediately using the persisted
// port/allowRemote/tokens even if auto-start (cfg.Enabled) is currently false.
// Used by explicit CLI (--start-mcp) and deep-link (timdft://mcp/start) launches.
func (a *App) EnsureMCPRunning() error {
	if serverMode {
		return nil
	}
	if a.localStateStore == nil {
		return fmt.Errorf("local state store not initialized")
	}
	srv := a.ensureMCPServer()
	state, err := a.localStateStore.Load()
	if err != nil {
		return err
	}
	cfg := state.MCP
	limit := 0
	port := mcp.DefaultPort
	allowRemote := false
	tlsCertFile, tlsKeyFile := "", ""
	if cfg != nil {
		limit = cfg.MaxConcurrentCommands
		if cfg.Port > 0 {
			port = cfg.Port
		}
		allowRemote = cfg.AllowRemote
		tlsCertFile = cfg.TLSCertFile
		tlsKeyFile = cfg.TLSKeyFile
	}
	session.SetMCPMaxConcurrentCommands(limit)
	a.jobRegistry().SetMaxConcurrent(limit)
	srv.SetTokens(a.mcpLoadTokens())
	srv.SetTLSFiles(tlsCertFile, tlsKeyFile)
	if err := srv.Start(port, allowRemote); err != nil {
		return err
	}
	a.tryBridgePlaywright()
	a.tryBridgeWireshark()
	return nil
}

// MCPStatus_ reports endpoint state to the settings UI.
func (a *App) GetMCPStatus() MCPStatus {
	if a.mcpServer == nil {
		return MCPStatus{}
	}
	return MCPStatus{Running: a.mcpServer.Running(), Port: a.mcpServer.Port()}
}

// GenerateMCPToken creates a client token. Every token exposes the same
// toolset; the approval policy decides which calls need user confirmation.
// A legacy "scope" field left in mcp.json is ignored and dropped on rewrite.
func (a *App) GenerateMCPToken(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("token name is required")
	}
	token, hash := mcp.GenerateToken()
	if err := a.mcpSaveToken(MCPTokenRecord{Name: name, Hash: hash}); err != nil {
		return "", err
	}
	return token, nil
}

// RevokeMCPToken removes one token by name.
func (a *App) RevokeMCPToken(name string) error {
	data, err := a.mcpReadTokens()
	if err != nil {
		return err
	}
	kept := data.Tokens[:0]
	for _, t := range data.Tokens {
		if t.Name != name {
			kept = append(kept, t)
		}
	}
	data.Tokens = kept
	return a.mcpWriteTokens(data)
}

// ListMCPTokens returns token names (no hashes).
func (a *App) ListMCPTokens() ([]string, error) {
	data, err := a.mcpReadTokens()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(data.Tokens))
	for _, t := range data.Tokens {
		names = append(names, t.Name)
	}
	return names, nil
}

func (a *App) mcpSaveToken(rec MCPTokenRecord) error {
	data, err := a.mcpReadTokens()
	if err != nil {
		return err
	}
	// Replace a token with the same name (regenerate = rotate).
	for i, t := range data.Tokens {
		if t.Name == rec.Name {
			data.Tokens[i] = rec
			return a.mcpWriteTokens(data)
		}
	}
	data.Tokens = append(data.Tokens, rec)
	return a.mcpWriteTokens(data)
}

func (a *App) mcpReadTokens() (MCPTokensFile, error) {
	data, err := os.ReadFile(a.mcpTokensPath())
	if err != nil {
		if os.IsNotExist(err) {
			return MCPTokensFile{Tokens: []MCPTokenRecord{}}, nil
		}
		return MCPTokensFile{}, err
	}
	var f MCPTokensFile
	if err := json.Unmarshal(data, &f); err != nil {
		return MCPTokensFile{}, err
	}
	if f.Tokens == nil {
		f.Tokens = []MCPTokenRecord{}
	}
	return f, nil
}

func (a *App) mcpWriteTokens(f MCPTokensFile) error {
	buf, err := json.Marshal(f)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(a.dataDir, 0755); err != nil {
		return err
	}
	if err := os.WriteFile(a.mcpTokensPath(), buf, 0600); err != nil {
		return err
	}
	// Hot-reload the live server's token set.
	if a.mcpServer != nil {
		a.mcpServer.SetTokens(a.mcpLoadTokens())
	}
	return nil
}

// mcpLoadTokens maps the persisted records into the server's live map.
func (a *App) mcpLoadTokens() map[string]mcp.TokenInfo {
	data, err := a.mcpReadTokens()
	if err != nil {
		log.Writef("mcp: read tokens: %v", err)
		return map[string]mcp.TokenInfo{}
	}
	out := make(map[string]mcp.TokenInfo, len(data.Tokens))
	for _, t := range data.Tokens {
		out[t.Hash] = mcp.TokenInfo{Name: t.Name}
	}
	return out
}

// mcpResolveToken backs Env.ResolveToken: resolves a token hash to its name,
// re-reading mcp.json when its mtime changed (tokens generated/revoked from
// the UI hot-reload; the file is also authoritative for external writers).
func (a *App) mcpResolveTokenInfo(hash string) mcp.TokenInfo {
	a.mcpTokenCacheMu.Lock()
	defer a.mcpTokenCacheMu.Unlock()
	fi, err := os.Stat(a.mcpTokensPath())
	if err != nil {
		// File missing/unreadable: reload once and reset mtime so we don't
		// hammer the disk on every request. fi is nil here — never read it.
		a.mcpTokenCache = a.mcpLoadTokens()
		a.mcpTokenCacheMtime = time.Time{}
	} else if fi.ModTime() != a.mcpTokenCacheMtime {
		a.mcpTokenCache = a.mcpLoadTokens()
		a.mcpTokenCacheMtime = fi.ModTime()
	}
	if info, ok := a.mcpTokenCache[hash]; ok {
		return info
	}
	return mcp.TokenInfo{}
}

func (a *App) mcpResolveToken(hash string) string {
	return a.mcpResolveTokenInfo(hash).Name
}

// ── Env glue ─────────────────────────────────────────────────────

// mcpBrowserPort resolves a live browser session's CDP loopback port for the
// browser tools; non-browser or not-yet-ready sessions get a readable error.
func (a *App) mcpBrowserPort(sessionID string) (int, error) {
	if a.sessionManager == nil {
		return 0, fmt.Errorf("session manager not initialized")
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return 0, fmt.Errorf("session %s not found (use list_sessions)", sessionID)
	}
	b, ok := s.(*session.BrowserSession)
	if !ok {
		return 0, fmt.Errorf("session %s is not a browser session", sessionID)
	}
	if b.Status() != session.StatusConnected {
		return 0, fmt.Errorf("browser session is not connected (open the browser window first)")
	}
	if port := b.CDPPort(); port > 0 {
		// Keep the fixed CDP proxy aimed at this browser and make the full
		// Playwright toolset available on the same window.
		if p := a.ensureCDPProxy(); p != nil {
			p.SetTarget(port)
		}
		a.ensurePlaywrightClient()
		return port, nil
	}
	return 0, fmt.Errorf("browser debugging endpoint is not ready yet")
}

func (a *App) mcpSessionExec(sessionID string) (mcp.SSHExecutor, bool) {
	if a.sessionManager == nil {
		return nil, false
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return nil, false
	}
	ssh, ok := s.(*session.SSHSession)
	if !ok {
		return nil, false
	}
	return ssh, true
}

func (a *App) mcpCommandOwner(commandID string) (string, mcp.SSHExecutor, bool) {
	// Commands are registered globally in the session package; resolve by
	// scanning live SSH sessions (tens at most).
	if a.sessionManager == nil {
		return "", nil, false
	}
	for _, s := range a.sessionManager.List() {
		if exec, ok := a.mcpSessionExec(s.ID); ok {
			if _, _, _, state, _ := exec.MCPLatestOutput(commandID, 0, 1); state != "unknown" {
				return s.ID, exec, true
			}
		}
	}
	return "", nil, false
}

func (a *App) mcpSessionShell(sessionID string) string {
	if a.sessionManager == nil {
		return ""
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return ""
	}
	// Serial/telnet consoles and SSH sessions to network-device CLIs have no
	// shell; everything else reports its detected shell (bash, powershell, …).
	if shell, ok := s.(interface{ ForegroundShell() string }); ok {
		return shell.ForegroundShell()
	}
	return ""
}

// mcpDeviceName resolves the device's name from the session: the vendor
// hostname in its login prompt (from the capture emulator's seed or a fresh
// screen capture). It returns "" when the prompt is not visible yet — it must
// NOT fall back to the session title ("COM3@9600"): that made a fresh session
// register device_key=device:com3@9600 while the same device resolves to
// device:h3c once its prompt is seen, so the device interlock could be held
// under two different keys, and the first-login backup got the session title
// as its file name (O6). An empty name makes deviceKey fall back to the
// documented per-session key (device_identified=false).
func (a *App) mcpDeviceName(sessionID string) string {
	if a.sessionManager == nil {
		return ""
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return ""
	}
	if cap := a.sessionCaptureFor(s); cap != nil {
		cap.mu.Lock()
		seed := cap.screen.PromptSeed()
		carried := cap.carriedSeed
		cap.mu.Unlock()
		if name := vendorHostname(seed.Line); name != "" {
			return name
		}
		// A resize recreates the capture emulator blank and carries only the
		// prompt row over (see SessionResize). Without reading it, a freshly
		// connected SSH/telnet session resolves no device name and its change
		// falls back to a session-scoped interlock key (F50).
		if name := vendorHostname(carried.Line); name != "" {
			return name
		}
	}
	if txt, err := a.CaptureScreen(sessionID, 5); err == nil {
		// Scan from the bottom up: the prompt is usually the last line, but a
		// trailing blank/prompt cursor row may push it one line up.
		lines := strings.Split(txt, "\n")
		for i := len(lines) - 1; i >= 0; i-- {
			if name := vendorHostname(lines[i]); name != "" {
				return name
			}
		}
	}
	return ""
}

// vendorHostname extracts the device hostname from a vendor prompt line:
// "<FZ-FW>" → FZ-FW, "[H3C-GigabitEthernet0/0/1]" → H3C, "Switch#" → Switch.
func vendorHostname(prompt string) string {
	p := strings.TrimSpace(prompt)
	if p == "" {
		return ""
	}
	// "<name>…" / "[name]…" forms: take the text up to the closing bracket.
	// The line may carry an echoed command after the prompt ("<H3C>display
	// clock"); the fallback branch below used to cut at the '>' and return
	// "<H3C" — a bogus device name that broke the device interlock key.
	if strings.HasPrefix(p, "<") {
		if j := strings.Index(p, ">"); j > 1 {
			return strings.TrimSpace(p[1:j])
		}
	}
	if strings.HasPrefix(p, "[") {
		if j := strings.Index(p, "]"); j > 1 {
			inner := strings.TrimLeft(p[1:j], "~*")
			if i := strings.Index(inner, "-"); i > 0 {
				head := inner[:i]
				rest := strings.ToLower(inner[i+1:])
				if strings.Contains(rest, "/") || strings.Contains(rest, "gigabit") {
					return head
				}
			}
			return inner
		}
	}
	if i := strings.IndexAny(p, "#>"); i > 0 {
		name := p[:i]
		if j := strings.Index(name, "("); j > 0 {
			name = name[:j]
		}
		return strings.TrimSpace(name)
	}
	return ""
}

// mcpOpsDir returns the per-day operation log directory under the app's
// config dir.
func (a *App) mcpOpsDir() string {
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "TIMDFT", "operations")
	}
	return ""
}

// GetAgentBootstrap returns the shared skill-derived rules for the built-in AI.
// External MCP agents receive the same snapshot through timdft_agent_bootstrap.
func (a *App) GetAgentBootstrap() (mcp.AgentBootstrap, error) {
	return a.ensureMCPServer().Bootstrap()
}

// GetAgentTaskRoute returns the shared deterministic skill route for a task.
func (a *App) GetAgentTaskRoute(input string) mcp.AgentRoute {
	return mcp.ClassifyAgentTask(input)
}

// GetAgentSkillContext returns the graded cross-layer skill context for a task.
// The built-in AI uses this instead of loading a single skill's full text, so a
// fault-handling task also carries the generation/discipline core rules and a
// configuration task also carries the KB retrieval rules.
func (a *App) GetAgentSkillContext(input string) mcp.AgentSkillContext {
	return a.ensureMCPServer().BuildSkillContext(mcp.ClassifyAgentTask(input))
}

// mcpListSkills lists installed skills for the MCP tool surface.
func (a *App) mcpListSkills() ([]mcp.SkillMeta, error) {
	if a.skillsStore == nil {
		return nil, nil
	}
	metas, err := a.skillsStore.List()
	if err != nil {
		return nil, err
	}
	out := make([]mcp.SkillMeta, 0, len(metas))
	for _, m := range metas {
		if !m.Enabled || !m.ModelInvocable {
			continue
		}
		item := mcp.SkillMeta{
			Name: m.Name, Description: m.Description, IsSystem: m.IsSystem,
			HasReferences: m.HasReferences, ScriptCount: m.ScriptCount,
			ModelInvocable: m.ModelInvocable, Enabled: m.Enabled,
		}
		if content, readErr := a.mcpReadSkill(m.Name, "SKILL.md"); readErr == nil {
			hash := sha256.Sum256([]byte(content))
			item.ContentHash = hex.EncodeToString(hash[:])
		}
		if manifest, readErr := a.mcpReadSkill(m.Name, "skill-manifest.json"); readErr == nil {
			var doc struct {
				CoreSections  []string `json:"coreSections"`
				RequiredTools []string `json:"requiredTools"`
				RequiredGates []string `json:"requiredGates"`
				Layers        []string `json:"layers"`
				DependsOn     []string `json:"dependsOn"`
			}
			if json.Unmarshal([]byte(manifest), &doc) == nil {
				item.ManifestPath = "skill-manifest.json"
				item.CoreSections = doc.CoreSections
				item.RequiredTools = doc.RequiredTools
				item.RequiredGates = doc.RequiredGates
				item.Layers = doc.Layers
				item.DependsOn = doc.DependsOn
			}
		}
		out = append(out, item)
	}
	return out, nil
}

// mcpReadSkill reads one file inside an installed skill (SKILL.md by default).
// Embedded is the source of truth (always present); the disk copy is an
// override for the update chain. External MCP reads embedded first.
func (a *App) mcpReadSkill(name, relPath string) (string, error) {
	if relPath == "" {
		relPath = "SKILL.md"
	}
	// Embedded first — always available, survives disk deletion.
	embedPath := "skills/" + name + "/" + relPath
	if data, err := builtinSkillsFS.ReadFile(embedPath); err == nil {
		// Disk override: if the disk copy differs (update chain), use it.
		if a.skillsStore != nil {
			if disk, derr := a.skillsStore.GetSkillFile(name, relPath); derr == nil && disk != string(data) {
				return disk, nil
			}
		}
		return string(data), nil
	}
	// Embedded missing (shouldn't happen for built-in skills) — try disk.
	if a.skillsStore != nil {
		return a.skillsStore.GetSkillFile(name, relPath)
	}
	return "", fmt.Errorf("skill %q not found", name)
}

// mcpDrawioDir returns the materialized 拓智图 draw.io CLI directory
// (materialized on first use from the embedded skill asset).
func (a *App) mcpDrawioDir() string {
	if dir, err := os.UserConfigDir(); err == nil {
		dst := filepath.Join(dir, "TIMDFT", "drawio")
		if _, statErr := os.Stat(filepath.Join(dst, "cli.mjs")); statErr == nil {
			return dst
		}
		if materialized := materializeDrawioTool(filepath.Join(dir, "TIMDFT")); materialized != "" {
			return materialized
		}
	}
	return ""
}

// mcpDrawioOutputDir returns where drawing deliverables are written.
func (a *App) mcpDrawioOutputDir() string {
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "TIMDFT", "drawio-output")
	}
	return ""
}

// mcpBackupsDir returns the first-login backup directory.
func (a *App) mcpBackupsDir() string {
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "TIMDFT", "backups")
	}
	return ""
}

func (a *App) mcpListSessions() []mcp.SessionSummary {
	if a.sessionManager == nil {
		return []mcp.SessionSummary{}
	}
	out := make([]mcp.SessionSummary, 0)
	mode := a.mcpExecMode()
	for _, s := range a.sessionManager.List() {
		if !mcpTerminalAllowed(mode, s.Type) {
			continue
		}
		sum := mcp.SessionSummary{
			ID:     s.ID,
			Type:   s.Type,
			Title:  s.Title,
			Status: string(s.Status),
		}
		if cwd := session.GetSessionCwd(s.ID); cwd != "" {
			sum.Cwd = cwd
		}
		if s.Type == "browser" {
			if sess, ok := a.sessionManager.Get(s.ID); ok {
				if br, ok := sess.(interface{ CDPPort() int }); ok {
					sum.CDPPort = br.CDPPort()
				}
			}
		}
		out = append(out, sum)
	}
	return out
}

// ── MCP file tools: companion file-transfer session ─────────────────────
//
// The MCP layer opens a companion SFTPSession or SCPSession per the
// connection's FileTransferProto, created on the first MCP file call and cached
// per SSH session. All transfer/list/read behavior (progress events into
// the task center, pause/cancel/retry, uid/gid resolution) is the sidebar's
// own. Its channels share the terminal's authenticated SSH transport, so
// interactive logins require no second authentication. Hosts whose SSH
// server provides no SFTP subsystem (common on embedded devices) work by
// setting the connection's file protocol to SCP.

// mcpTransferOutcome is what a completed transfer tells its MCP waiter.
type mcpTransferOutcome struct {
	status string // "done" | "error" | "cancelled"
	errMsg string
}

// mcpDispatchTransferEvent feeds "complete" transfer events to registered
// MCP waiters. Installed inside the global TransferEventSink; no-op overhead
// for transfers nobody waits on.
func (a *App) mcpDispatchTransferEvent(payload map[string]any) {
	if event, _ := payload["event"].(string); event != "complete" {
		return
	}
	taskID, _ := payload["taskId"].(string)
	if taskID == "" {
		return
	}
	a.mcpTransferMu.Lock()
	ch, ok := a.mcpTransferWaiters[taskID]
	if ok {
		delete(a.mcpTransferWaiters, taskID)
	}
	a.mcpTransferMu.Unlock()
	if !ok {
		return
	}
	out := mcpTransferOutcome{status: "done"}
	if status, _ := payload["status"].(string); status == "error" || status == "cancelled" {
		out.status = status
		out.errMsg, _ = payload["error"].(string)
	}
	select {
	case ch <- out:
	default:
	}
}

// mcpRunTransfer starts a transfer and synchronously waits for its
// completion event. The waiter is registered while holding mcpTransferMu so
// a transfer that completes between start() returning and registration is
// not missed (dispatch blocks on the same mutex). Error text comes from the
// completion event, so the AI sees why a transfer failed.
func (a *App) mcpRunTransfer(start func() (string, error), timeout time.Duration) error {
	a.mcpTransferMu.Lock()
	taskID, err := start()
	if err != nil {
		a.mcpTransferMu.Unlock()
		return err
	}
	ch := make(chan mcpTransferOutcome, 1)
	a.mcpTransferWaiters[taskID] = ch
	a.mcpTransferMu.Unlock()
	defer func() {
		a.mcpTransferMu.Lock()
		delete(a.mcpTransferWaiters, taskID)
		a.mcpTransferMu.Unlock()
	}()
	select {
	case out := <-ch:
		switch out.status {
		case "error":
			if out.errMsg != "" {
				return fmt.Errorf("transfer failed: %s", out.errMsg)
			}
			return fmt.Errorf("transfer failed")
		case "cancelled":
			return fmt.Errorf("transfer cancelled (task %s)", taskID)
		}
		return nil
	case <-time.After(timeout):
		return fmt.Errorf("transfer did not finish within %s (task %s may still be running — see the transfer task center)", timeout, taskID)
	}
}

// mcpFileSession resolves an MCP file tool call to the SSH session's
// companion file-transfer session, creating it on first use.
func (a *App) mcpFileSession(sessionID string) (mcp.FileExecutor, error) {
	if a.sessionManager == nil {
		return nil, fmt.Errorf("session manager not initialized")
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return nil, fmt.Errorf("session %s not found", sessionID)
	}
	ssh, ok := s.(*session.SSHSession)
	if !ok {
		return nil, fmt.Errorf("session %s is not an SSH session", sessionID)
	}
	fs, err := a.mcpEnsureFileSession(ssh)
	if err != nil {
		return nil, err
	}
	fts, ok := fs.(fileTransferSession)
	if !ok {
		return nil, fmt.Errorf("transfer session %s is not a file transfer backend", fs.ID())
	}
	return fileExecutorAdapter{app: a, fs: fts}, nil
}

// mcpEnsureFileSession returns the cached companion file session for the SSH
// session, or creates one. The companion is closed when the SSH session
// disconnects; a cached-but-dead companion is replaced on the next call.
func (a *App) mcpEnsureFileSession(ssh *session.SSHSession) (session.Session, error) {
	// Serialise the whole check-then-create so concurrent callers cannot
	// both build a companion and leak the loser.
	a.mcpFileCreateMu.Lock()
	defer a.mcpFileCreateMu.Unlock()
	sshSID := ssh.ID()
	a.mcpFileMu.Lock()
	fileSID, ok := a.mcpFileSessions[sshSID]
	a.mcpFileMu.Unlock()
	if ok {
		if fs, ok := a.sessionManager.Get(fileSID); ok && fs.Status() == session.StatusConnected {
			return fs, nil
		}
		// Stale entry: tear the leftover down and recreate below.
		_ = a.sessionManager.Close(fileSID)
		a.mcpFileMu.Lock()
		delete(a.mcpFileSessions, sshSID)
		a.mcpFileMu.Unlock()
	}
	if ssh.Status() != session.StatusConnected {
		return nil, fmt.Errorf("ssh session %s is not connected", sshSID)
	}
	fs, err := a.mcpCreateFileSession(ssh)
	if err != nil {
		return nil, err
	}
	createdSID := fs.ID()
	a.mcpFileMu.Lock()
	a.mcpFileSessions[sshSID] = createdSID
	a.mcpFileMu.Unlock()
	// Follow the SSH session down so the companion never outlives its
	// terminal. Only the registered generation cleans up.
	closeCompanion := func(st session.SessionStatus) {
		if st != session.StatusDisconnected && st != session.StatusError {
			return
		}
		a.mcpFileMu.Lock()
		cur, ok := a.mcpFileSessions[sshSID]
		if ok && cur == createdSID {
			delete(a.mcpFileSessions, sshSID)
		} else {
			ok = false
		}
		a.mcpFileMu.Unlock()
		if ok {
			log.Writef("[mcp-file] ssh session %s gone; closing transfer session %s", sshSID, createdSID)
			_ = a.sessionManager.Close(createdSID)
		}
	}
	ssh.AddStatusListener(closeCompanion)
	// The source may have disconnected while the file channel was opening,
	// before its listener was registered.
	if st := ssh.Status(); st != session.StatusConnected {
		closeCompanion(st)
		return nil, fmt.Errorf("ssh session %s disconnected while opening file transfer", sshSID)
	}
	return fs, nil
}

// mcpCreateFileSession creates and connects the companion file-transfer
// session (SFTP or SCP per config.FileTransferProto) on the terminal's
// authenticated transport, including any jump hosts. Connect runs
// synchronously so MCP callers get the real failure reason.
func (a *App) mcpCreateFileSession(source *session.SSHSession) (session.Session, error) {
	config := source.ConnectionConfig()
	proto := "sftp"
	if config.FileTransferProto == "scp" {
		proto = "scp"
	}
	s, err := a.sessionManager.Create(proto, config)
	if err != nil {
		return nil, fmt.Errorf("transfer session (%s): %w", proto, err)
	}
	fail := func(err error) (session.Session, error) {
		_ = a.sessionManager.Close(s.ID())
		return nil, fmt.Errorf("%s transfer session connect failed: %w", proto, err)
	}
	if setter, ok := s.(interface{ SetLogIdentity(string, string) }); ok {
		setter.SetLogIdentity(config.Name, config.Host)
	}
	// Mirror CreateSession's concurrency limit for file-transfer sessions.
	n := config.SftpMaxConcurrency
	if n <= 0 {
		n = 5
	}
	if sftp, ok := s.(*session.SFTPSession); ok {
		sftp.SetMaxConcurrency(n)
	}
	if scp, ok := s.(*session.SCPSession); ok {
		scp.SetMaxConcurrency(n)
	}
	// Status events so the session's lifecycle stays observable (task
	// center transfers already flow through the global TransferEventSink).
	s.SetOnStatusChangeCallback(func(st session.SessionStatus) {
		a.emit("session:status", map[string]interface{}{
			"id":     s.ID(),
			"status": st,
		})
	})
	if err := s.(interface {
		ConnectSSH(*session.SSHSession) error
	}).ConnectSSH(source); err != nil {
		return fail(err)
	}
	log.Writef("[mcp-file] opened %s transfer session %s for ssh session %s", proto, s.ID(), source.ID())
	return s, nil
}

// mcpTransferTimeout bounds a single MCP upload/download wait. The transfer
// keeps running in the task center when the wait expires.
const mcpTransferTimeout = 10 * time.Minute

// fileExecutorAdapter exposes a companion file session as the mcp package's
// FileExecutor, converting types and adding the synchronous wait. fs is the
// same fileTransferSession contract the frontend Sftp* bindings dispatch
// through.
type fileExecutorAdapter struct {
	app *App
	fs  fileTransferSession
}

func (a fileExecutorAdapter) MCPListDir(remotePath string) ([]mcp.FileEntry, error) {
	res, err := a.fs.ListRemote(remotePath)
	if err != nil {
		return nil, err
	}
	files := res.Files
	// Dirs first, then name — mirrors the old MCP listing order.
	sort.Slice(files, func(i, j int) bool {
		if files[i].IsDir != files[j].IsDir {
			return files[i].IsDir
		}
		return files[i].Name < files[j].Name
	})
	if len(files) > mcp.DefaultMCPDirEntries {
		files = files[:mcp.DefaultMCPDirEntries]
	}
	out := make([]mcp.FileEntry, 0, len(files))
	for _, f := range files {
		var mtime int64
		if t, err := time.Parse(time.RFC3339, f.ModTime); err == nil {
			mtime = t.UnixMilli()
		}
		out = append(out, mcp.FileEntry{
			Name:    f.Name,
			Size:    f.Size,
			IsDir:   f.IsDir,
			ModTime: mtime,
			Mode:    f.Mode,
		})
	}
	return out, nil
}

func (a fileExecutorAdapter) MCPWriteFile(localPath, remotePath string) (int64, error) {
	if err := a.app.mcpRunTransfer(func() (string, error) {
		return a.fs.Put(localPath, remotePath, false)
	}, mcpTransferTimeout); err != nil {
		return 0, err
	}
	return localFileSize(localPath)
}

func (a fileExecutorAdapter) MCPReadRemoteToFile(remotePath, localPath string) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(localPath), 0755); err != nil {
		return 0, err
	}
	if err := a.app.mcpRunTransfer(func() (string, error) {
		return a.fs.Get(remotePath, localPath, false)
	}, mcpTransferTimeout); err != nil {
		return 0, err
	}
	return localFileSize(localPath)
}

func localFileSize(path string) (int64, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return fi.Size(), nil
}

func (a *App) mcpListConnections() []mcp.ConnectionSummary {
	if a.connectionStore == nil {
		return []mcp.ConnectionSummary{}
	}
	data, err := a.connectionStore.Load()
	if err != nil {
		return []mcp.ConnectionSummary{}
	}
	out := make([]mcp.ConnectionSummary, 0, len(data.Connections))
	mode := a.mcpExecMode()
	for _, c := range data.Connections {
		if !mcpTerminalAllowed(mode, c.Type) {
			continue
		}
		out = append(out, mcp.ConnectionSummary{
			ID:   c.ID,
			Name: c.Name,
			Type: c.Type,
			Host: c.Host,
			Port: c.Port,
			User: c.User,
		})
	}
	return out
}

func mcpTerminalAllowed(mode, kind string) bool {
	// A browser connection is a real browser window (CDP), not a PTY: usable
	// in both execution modes, so list_sessions/list_connections show it and
	// connect can open it for the browser_* tools.
	if kind == "browser" {
		return true
	}
	if mode == mcp.ModeForeground {
		return mcp.IsTerminalType(kind)
	}
	return kind == "ssh"
}

func (a *App) mcpConnect(connectionID string) (string, error) {
	return a.mcpOpenTerminal(connectionID, "", "")
}

// mcpBrowserOpenWaiters maps an mcp:open-browser request id to the channel the
// MCP connect call blocks on until the frontend answers with the embedded
// browser's session id ("" when the embedded view could not be created).
var mcpBrowserOpenWaiters = struct {
	sync.Mutex
	m map[string]chan string
}{m: map[string]chan string{}}

// mcpOpenEmbeddedBrowser asks the UI to open an embedded browser tab for this
// connection and waits for its session id. It returns "" when the frontend
// could not start the embedded view (no answer within the timeout, or an empty
// answer) — the caller then falls back to an external browser window.
func (a *App) mcpOpenEmbeddedBrowser(config session.ConnectionConfig) string {
	reqID := fmt.Sprintf("browser-open-%d", time.Now().UnixNano())
	ch := make(chan string, 1)
	mcpBrowserOpenWaiters.Lock()
	mcpBrowserOpenWaiters.m[reqID] = ch
	mcpBrowserOpenWaiters.Unlock()
	defer func() {
		mcpBrowserOpenWaiters.Lock()
		delete(mcpBrowserOpenWaiters.m, reqID)
		mcpBrowserOpenWaiters.Unlock()
	}()
	a.emit("mcp:open-browser", map[string]interface{}{"requestId": reqID, "config": config})
	select {
	case sid := <-ch:
		return sid
	case <-time.After(8 * time.Second):
		return ""
	}
}

// McpBrowserOpened is the frontend's answer to an mcp:open-browser request:
// the embedded browser session id, or "" when the embedded view is unavailable.
func (a *App) McpBrowserOpened(requestID, sessionID string) {
	mcpBrowserOpenWaiters.Lock()
	ch := mcpBrowserOpenWaiters.m[requestID]
	mcpBrowserOpenWaiters.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- sessionID:
	default:
	}
}

func (a *App) mcpOpenTerminal(connectionID, terminalType, shellPath string) (string, error) {
	var config session.ConnectionConfig
	if connectionID != "" {
		if a.connectionStore == nil {
			return "", fmt.Errorf("connection store not initialized")
		}
		data, err := a.connectionStore.Load()
		if err != nil {
			return "", err
		}
		found := false
		for _, c := range data.Connections {
			if c.ID == connectionID {
				config = c
				found = true
				break
			}
		}
		if !found {
			return "", fmt.Errorf("connection %s not found", connectionID)
		}
		terminalType = config.Type
	} else {
		if terminalType != "local" && terminalType != "wsl" {
			return "", fmt.Errorf("an unsaved terminal must have type local or wsl")
		}
		config.Type = terminalType
		config.Name = terminalType
		config.ShellPath = shellPath
	}
	mode := a.mcpExecMode()
	if !mcpTerminalAllowed(mode, terminalType) {
		return "", fmt.Errorf("terminal type %s is unavailable in this execution mode", terminalType)
	}
	// AI-opened browser connections default to the in-app embedded browser tab
	// (the same view the sidebar opens). The external browser window is only
	// the fallback for when the embedded view cannot be created.
	if terminalType == "browser" {
		if sid := a.mcpOpenEmbeddedBrowser(config); sid != "" {
			return sid, nil
		}
	}
	info, err := a.CreateSession(terminalType, config)
	if err != nil {
		return "", err
	}
	// Background SSH connections start at the default PTY size. Opening a
	// terminal view later resizes the same session to fit the window. Browser
	// sessions connect inside CreateSession (non-terminal branch), so they
	// must not be started twice.
	background := mode == mcp.ModeBackground
	if background && terminalType != "browser" {
		if err := a.SessionStart(info.ID, config); err != nil {
			_ = a.CloseSession(info.ID)
			return "", err
		}
	}
	a.emit("mcp:session-created", map[string]interface{}{
		"sessionId": info.ID, "type": terminalType, "name": config.Name, "host": config.Host, "config": config, "background": background,
	})
	return info.ID, nil
}

// ── Approval bridge ──────────────────────────────────────────────

// mcpConnectionLabel resolves the approval request's raw target — a session
// ID for the exec/file tools, a connection-profile ID for the connect tool —
// into a human-readable "tab title · host" label for the approval dialog.
// Falls back to the raw ID when neither registry knows it.
func (a *App) mcpConnectionLabel(target string) string {
	if target == "" {
		return ""
	}
	// Session target: tab title plus the host recorded at creation.
	if s, ok := a.sessionManager.Get(target); ok {
		title := s.Title()
		label := title
		if li, ok := s.(interface{ LogIdentity() (name, host string) }); ok {
			if _, host := li.LogIdentity(); host != "" && host != title {
				label = title + " · " + host
			}
		}
		return label
	}
	// Connection-profile target (connect tool): profile name + host:port.
	if a.connectionStore != nil {
		if data, err := a.connectionStore.Load(); err == nil {
			for _, c := range data.Connections {
				if c.ID == target {
					label := c.Name
					if c.Host != "" && c.Host != c.Name {
						label = c.Name + " · " + c.Host
					}
					return label
				}
			}
		}
	}
	return target
}

// mcpApprove emits mcp:approval-request and blocks for the verdict via
// ResolveMCPApproval (frontend dialog) or the timeout.
func (a *App) mcpApprove(req mcp.ApprovalRequest) error {
	ch := make(chan mcpApprovalVerdict, 1)
	a.mcpApprovalsMu.Lock()
	a.mcpApprovals[req.ID] = ch
	a.mcpApprovalsMu.Unlock()
	defer func() {
		a.mcpApprovalsMu.Lock()
		delete(a.mcpApprovals, req.ID)
		a.mcpApprovalsMu.Unlock()
	}()

	a.emit("mcp:approval-request", map[string]interface{}{
		"id":         req.ID,
		"client":     req.Client,
		"connection": a.mcpConnectionLabel(req.Connection),
		"command":    req.Command,
		"createdAt":  req.CreatedAt,
	})

	// High-priority surface: the dialog lives in the app window, but a
	// pending request is easy to miss (another app focused, another tab
	// active). Escalate to the OS on every request regardless of foreground
	// state: system notification + window raise.
	a.notifyMCPApproval(req)

	// No-window guard: if the frontend never answers (window closed), the
	// timeout below denies. Frontend dialogs auto-dismiss on timeout too.
	select {
	case verdict := <-ch:
		if !verdict.Approved {
			return fmt.Errorf("denied by user: %s", verdict.Reason)
		}
		return nil
	case <-time.After(mcp.DefaultApprovalTimeout):
		return fmt.Errorf("approval timed out after %s (user unavailable)", mcp.DefaultApprovalTimeout)
	}
}

// mcpApprovalVerdict is the frontend's answer.
type mcpApprovalVerdict struct {
	Approved bool
	Reason   string
}

// ResolveMCPApproval is the Wails binding the frontend calls when the user
// answers the approval dialog.
func (a *App) ResolveMCPApproval(requestID string, approved bool, reason string) error {
	a.mcpApprovalsMu.Lock()
	ch, ok := a.mcpApprovals[requestID]
	a.mcpApprovalsMu.Unlock()
	if !ok {
		return fmt.Errorf("no pending approval %s", requestID)
	}
	select {
	case ch <- mcpApprovalVerdict{Approved: approved, Reason: reason}:
	default:
	}
	return nil
}

// ── Audit ────────────────────────────────────────────────────────

var mcpAuditMu sync.Mutex

func (a *App) mcpAudit(entry mcp.AuditEntry) {
	if a.dataDir == "" {
		return
	}
	mcpAuditMu.Lock()
	defer mcpAuditMu.Unlock()
	f, err := os.OpenFile(filepath.Join(a.dataDir, mcpAuditFileName), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	buf, err := json.Marshal(entry)
	if err != nil {
		return
	}
	_, _ = f.Write(append(buf, '\n'))
}

// ── Local-state-backed callbacks ─────────────────────────────────

func (a *App) mcpSettings() store.MCPSettings {
	if a.localStateStore == nil {
		return store.DefaultMCPSettings()
	}
	state, err := a.localStateStore.Load()
	if err != nil {
		return store.DefaultMCPSettings()
	}
	if state.MCP == nil {
		return store.DefaultMCPSettings()
	}
	return *state.MCP
}

func (a *App) mcpPolicy() mcp.Policy {
	// Unknown or empty stored values (older configs, hand-edited settings)
	// must not silently disable approvals: fall back to the default.
	switch p := mcp.Policy(a.mcpSettings().Policy); p {
	case mcp.PolicyConfirmAll, mcp.PolicyConfirmWrite, mcp.PolicyConfirmDangerous, mcp.PolicyBypass:
		return p
	default:
		return mcp.PolicyConfirmWrite
	}
}

// builtinPolicy returns the built-in AI's own command approval policy — the
// mode button at the bottom of the AI panel (F70). It is independent from
// the external MCP policy above: external MCP calls (client token in ctx)
// use mcpPolicy, the built-in AI's calls (in-process session +
// RunBuiltinRemoteTool, no token) use this one. Defaults to confirm_dangerous.
func (a *App) builtinPolicy() mcp.Policy {
	a.builtinApprovalMu.Lock()
	defer a.builtinApprovalMu.Unlock()
	switch p := mcp.Policy(a.builtinApprovalMode); p {
	case mcp.PolicyConfirmAll, mcp.PolicyConfirmWrite, mcp.PolicyConfirmDangerous, mcp.PolicyBypass:
		return p
	default:
		return mcp.PolicyConfirmDangerous
	}
}

// SetBuiltinApprovalMode updates the built-in AI's command approval policy —
// the AI panel's mode button. It never touches the external MCP policy in the
// TIMDFT MCP settings, and vice versa (F70).
func (a *App) SetBuiltinApprovalMode(mode string) error {
	switch mcp.Policy(mode) {
	case mcp.PolicyConfirmAll, mcp.PolicyConfirmWrite, mcp.PolicyConfirmDangerous, mcp.PolicyBypass:
		a.builtinApprovalMu.Lock()
		a.builtinApprovalMode = mode
		a.builtinApprovalMu.Unlock()
		return nil
	default:
		return fmt.Errorf("invalid built-in approval mode %q", mode)
	}
}

// mcpExecMode returns the user-configured execution mode, defaulting to
// foreground (any terminal). Read once per MCP server Start (which re-runs
// after every SaveLocalState) to pick the registered toolset.
func (a *App) mcpExecMode() string {
	// Default to foreground (any terminal); only an explicit background choice
	// switches to the SSH-only background toolset.
	if a.mcpSettings().ExecMode == mcp.ModeBackground {
		return mcp.ModeBackground
	}
	return mcp.ModeForeground
}

// ── Approval notification strings ───────────────────────────────
// MCP approval notification strings per UI language, mirroring the
// trayLabels table in main.go: the Go side can't use the frontend's i18n
// bundles, so the strings live here keyed by the settings language code;
// unknown or "system" falls back to English. The per-platform notification
// implementations (app_darwin.go / app_linux.go / app_windows.go) share
// this table.

type mcpNotifyStrings struct {
	Title       string // notification title
	BodyExec    string // body: command execution request (%s = client label)
	BodyConnect string // body: new connection request (%s = client label)
}

var mcpNotifyLabels = map[string]mcpNotifyStrings{
	"en":    {"TIMDFT · MCP approval request", "%s requests to run a command — confirm in TIMDFT", "%s requests a new connection — confirm in TIMDFT"},
	"zh-CN": {"TIMDFT · MCP 审批请求", "%s 请求执行命令,请在 TIMDFT 中确认", "%s 请求建立新连接,请在 TIMDFT 中确认"},
	"zh-TW": {"TIMDFT · MCP 審批請求", "%s 請求執行命令,請在 TIMDFT 中確認", "%s 請求建立新連線,請在 TIMDFT 中確認"},
	"ja":    {"TIMDFT · MCP承認リクエスト", "%s がコマンド実行を要求しています。TIMDFT で確認してください", "%s が新しい接続を要求しています。TIMDFT で確認してください"},
	"ko":    {"TIMDFT · MCP 승인 요청", "%s이(가) 명령 실행을 요청했습니다. TIMDFT에서 확인해 주세요", "%s이(가) 새 연결을 요청했습니다. TIMDFT에서 확인해 주세요"},
	"de":    {"TIMDFT · MCP-Freigabe-Anfrage", "%s möchte einen Befehl ausführen — in TIMDFT bestätigen", "%s möchte eine neue Verbindung öffnen — in TIMDFT bestätigen"},
	"es":    {"TIMDFT · Solicitud de aprobación MCP", "%s solicita ejecutar un comando; confírmalo en TIMDFT", "%s solicita una nueva conexión; confírmalo en TIMDFT"},
	"fr":    {"TIMDFT · Demande d'approbation MCP", "%s demande à exécuter une commande — à confirmer dans TIMDFT", "%s demande une nouvelle connexion — à confirmer dans TIMDFT"},
	"ru":    {"TIMDFT · запрос на одобрение MCP", "%s запрашивает выполнение команды — подтвердите в TIMDFT", "%s запрашивает новое подключение — подтвердите в TIMDFT"},
	"pt":    {"TIMDFT · Solicitação de aprovação MCP", "%s solicita executar um comando — confirme no TIMDFT", "%s solicita uma nova conexão — confirme no TIMDFT"},
	"vi":    {"TIMDFT · Yêu cầu phê duyệt MCP", "%s yêu cầu chạy lệnh — xác nhận trong TIMDFT", "%s yêu cầu kết nối mới — xác nhận trong TIMDFT"},
}

// mcpNotifyStringsFor returns the string set for lang, English fallback.
func mcpNotifyStringsFor(lang string) mcpNotifyStrings {
	if s, ok := mcpNotifyLabels[lang]; ok {
		return s
	}
	return mcpNotifyLabels["en"]
}

// mcpNotifyBody renders the notification body: inline command preview for
// short commands, truncated preview for long ones, the connect template when
// no command is involved.
func mcpNotifyBody(s mcpNotifyStrings, client, command string) string {
	switch {
	case command == "":
		return fmt.Sprintf(s.BodyConnect, client)
	case len(command) <= 60:
		return fmt.Sprintf("%s: %s", client, command)
	default:
		return fmt.Sprintf("%s: %s…", client, command[:57])
	}
}

// mcpNotifyLanguage resolves the UI language for notifications. Load errors
// and the "system" sentinel fall back to English (same as the tray menu).
func (a *App) mcpNotifyLanguage() string {
	if a.settingsStore == nil {
		return "en"
	}
	settings, err := a.settingsStore.Load()
	if err != nil {
		return "en"
	}
	return settings.Language
}

// ── Approval notification (all platforms) ───────────────────────

// notifyMCPApproval surfaces a pending MCP approval through the Wails
// notifications service when the window is unfocused, and brings the window
// forward (Focus/Show → Dock bounce on macOS, taskbar attention elsewhere).
// Platform backends live inside the service: UNUserNotificationCenter on
// macOS, wintoast on Windows, D-Bus org.freedesktop.Notifications on Linux
// (requires a running notification daemon). Strings come from
// mcpNotifyLabels above.
func (a *App) notifyMCPApproval(req mcp.ApprovalRequest) {
	if a.notifier == nil {
		log.Writef("mcp: notification skipped: notifications service unavailable")
	} else {
		strs := mcpNotifyStringsFor(a.mcpNotifyLanguage())
		body := mcpNotifyBody(strs, req.Client, req.Command)
		// First line: which tab/host the request targets (session title ·
		// host for exec/file tools, connection name · host for connect).
		if target := a.mcpConnectionLabel(req.Connection); target != "" {
			body = target + "\n" + body
		}
		// First-run authorization (macOS only; always granted on the other
		// platforms). Safe to call on every request.
		if ok, err := a.notifier.CheckNotificationAuthorization(); err == nil && !ok {
			if _, err := a.notifier.RequestNotificationAuthorization(); err != nil {
				log.Writef("mcp: notification authorization failed: %v", err)
			}
		}
		if err := a.notifier.SendNotification(notifications.NotificationOptions{
			ID:    "mcp-approval",
			Title: strs.Title,
			Body:  body,
		}); err != nil {
			log.Writef("mcp: notification failed: %v", err)
		}
	}

	// Bring the window forward so the approval dialog is directly in front
	// of the user.
	if a.window != nil {
		a.window.Focus()
		a.window.Show()
	}
}

// Unified async-job bridge: implements mcp.ForegroundJobs over the app's live
// session manager and the MCP foreground job registry. Background (non-PTY SSH
// exec) stays on the existing session.mcpExec path; this bridge owns the
// foreground live-PTY tap.

// tapSource is the additive-observer surface baseSession provides; the generic
// Session interface only exposes the single-slot setters.
type tapSource interface {
	AddDataTap(cb func([]byte)) func()
	AddStatusTap(cb func(session.SessionStatus)) func()
}

// ptyAdapter turns a generic session.Session into the narrow mcp.Pty
// surface. Data taps are additive (AddDataTap) so the frontend's own stream
// subscription is never replaced.
type ptyAdapter struct {
	s    session.Session
	taps tapSource
}

func (p ptyAdapter) Write(data []byte) error { return p.s.Write(data) }

func (p ptyAdapter) OnData(cb func([]byte)) func() {
	if p.taps != nil {
		return p.taps.AddDataTap(cb)
	}
	return func() {}
}

func (p ptyAdapter) OnStatusChange(cb func(string)) func() {
	if p.taps == nil {
		return func() {}
	}
	return p.taps.AddStatusTap(func(st session.SessionStatus) {
		cb(string(st))
	})
}

func (p ptyAdapter) Alive() bool { return p.s.Status() == session.StatusConnected }

func (p ptyAdapter) ForegroundShell() string {
	if shell, ok := p.s.(interface{ ForegroundShell() string }); ok {
		return shell.ForegroundShell()
	}
	return ""
}

// ExecFilterEncoding forwards the session's legacy-charset hint (MSYS bash
// piped native output — see session.LocalSession.ExecFilterEncoding) so the
// job wrapper can re-encode it. The adapter wraps the session, so without
// this forwarding the registry's interface probe fails and every job falls
// back to the unfiltered wrapper.
func (p ptyAdapter) ExecFilterEncoding() string {
	if fe, ok := p.s.(interface{ ExecFilterEncoding() string }); ok {
		return fe.ExecFilterEncoding()
	}
	return ""
}

// NetdevConsole reports whether the underlying session is a network-device
// CLI console (serial or telnet). The job engine then replaces the shell
// acknowledgement wrapper with vendor-prompt + idle completion and answers
// pagination footers automatically.
func (p ptyAdapter) NetdevConsole() bool {
	switch p.s.Type() {
	case "serial", "telnet":
		return true
	}
	return false
}

// newlineFor returns the Enter bytes the shell expects. Windows OpenSSH and
// PowerShell need CR; POSIX shells accept LF (the frontend mirrors this).
func newlineFor(s session.Session) string {
	if runtime.GOOS == "windows" && (s.Type() == "local" || s.Type() == "wsl") {
		return "\r"
	}
	if ssh, ok := s.(*session.SSHSession); ok && ssh.RemoteOS() == "windows-openssh" {
		return "\r"
	}
	return "\n"
}

func (a *App) jobRegistry() *mcp.Registry {
	a.jobOnce.Do(func() {
		a.jobs = mcp.NewRegistry()
	})
	return a.jobs
}

// screenCols/screenRows is the fallback emulator grid size for sessions that
// do not report a PTY size. PTY-based sessions must size the grid from the
// live PTY instead (sessionScreenSize): ConPTY and remote PTY streams rely on
// the terminal's auto-wrap at the real width — PowerShell's paste echo is
// repainted as flowing text with no CRLF between wrapped rows — so a grid
// wider than the PTY lays the same stream out on different rows, absolute
// cursor addressing lands on the wrong lines, and the watermark emitter skips
// repainted rows. The AI then receives merged fragments (or nothing) for
// everything painted above the cursor.
const (
	screenCols = 200
	screenRows = 60
)

// sessionScreenSize returns the emulator grid size for foreground jobs and
// captures: the session's live PTY size when it reports one, the generous
// fallback constants otherwise.
//
// Serial and raw-TCP consoles are the exception. Their Resize is a documented
// no-op — there is no terminal-size negotiation on the wire — and the pending
// size they store exists only for UI consistency. The far side therefore never
// learns our pane width and wraps at its own default (80 columns on
// Comware/VRP/IOS). Feeding that UI-only size into the grid makes the emulator
// insert line breaks the device never sent: through a 44-column pane a
// 60-column `address range 240E:…::100 240E:…::1FF` came back as two rows
// (44 + 16), and timdft_config_diff then reported phantom added/removed
// sections against an unwrapped baseline (field-confirmed 2026-12-04 on an
// MSR1000 console: identical=false, 141 vs 137 lines, every long line split at
// exactly the pane width).
//
// Configuration capture must not depend on how wide the user dragged the
// window, and both sides of a diff must be collected at the same width. These
// sessions use the fallback grid, which is wider than any vendor default, so
// the only line breaks left are the ones the device actually emitted. PTY
// sessions keep the live size for the repaint reasons documented above.
func sessionScreenSize(s session.Session) (int, int) {
	switch s.(type) {
	case *session.SerialSession, *session.TCPSession:
		return screenCols, screenRows
	}
	if sized, ok := s.(interface{ GetPendingSize() (cols, rows int) }); ok {
		if cols, rows := sized.GetPendingSize(); cols > 0 && rows > 0 {
			return cols, rows
		}
	}
	return screenCols, screenRows
}

// StartBuiltinAgentCommand is the Wails-only bridge for the built-in AI's
// approved execute_command. Shell commands keep their async job flow; network
// devices use the shared vendor executor and first-login baseline gate.
func (a *App) StartBuiltinAgentCommand(sessionID, command string, hardLimitMs int) (mcp.BuiltinAgentResult, error) {
	if a.mcpSessionShell(sessionID) != "" {
		jobID, err := a.StartForeground(sessionID, command, hardLimitMs)
		return mcp.BuiltinAgentResult{JobID: jobID, State: "running"}, err
	}
	if hardLimitMs <= 0 {
		hardLimitMs = 60000
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(hardLimitMs)*time.Millisecond)
	defer cancel()
	stdout, err := a.ensureMCPServer().ExecuteBuiltinAgentCommand(ctx, sessionID, command)
	result := mcp.BuiltinAgentResult{Stdout: stdout, State: "exited", ExitCode: 0}
	if err != nil {
		result.State = "error"
		result.ExitCode = -1
	}
	return result, err
}

// prepareForegroundCommand applies the shared device baseline gate to both the
// built-in AI and external MCP execution paths.
func (a *App) prepareForegroundCommand(sessionID, command string) error {
	if a.mcpServer == nil {
		return nil
	}
	return a.mcpServer.PrepareForegroundCommand(sessionID, command)
}

// StartForeground implements mcp.ForegroundJobs and is the single execution
// entry for the live-terminal path: the MCP server's foreground toolset and
// the built-in AI panel's execute path both come through here, so MCP foreground job's
// per-session busy lock applies to both consumers equally.
func (a *App) StartForeground(sessionID, command string, hardLimitMs int) (string, error) {
	if a.sessionManager == nil {
		return "", errors.New("session manager not initialized")
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return "", errors.New("session not found: " + sessionID)
	}
	if err := a.prepareForegroundCommand(sessionID, command); err != nil {
		return "", err
	}
	return a.startForegroundJob(s, sessionID, command, hardLimitMs, false)
}

// StartForegroundWithPrompts starts a foreground job whose data tap answers
// device Y/N and file-name prompts (y / Enter) as they appear — for netdev
// sessions whose commands trigger interactive confirmation (undo vlan …,
// save's multi-prompt flow). The arm lands before the watcher starts, so the
// first prompt chunk is never missed. Implements mcp's optional promptAnswerer.
func (a *App) StartForegroundWithPrompts(sessionID, command string, hardLimitMs int) (string, error) {
	if a.sessionManager == nil {
		return "", errors.New("session manager not initialized")
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return "", errors.New("session not found: " + sessionID)
	}
	if err := a.prepareForegroundCommand(sessionID, command); err != nil {
		return "", err
	}
	return a.startForegroundJob(s, sessionID, command, hardLimitMs, true)
}

// startForegroundJob builds the session's pty adapter (with the capture
// seed) and starts the job, optionally with device-prompt answering armed.
func (a *App) startForegroundJob(s session.Session, sessionID, command string, hardLimitMs int, armed bool) (string, error) {
	pty := ptyAdapter{s: s}
	if taps, ok := s.(tapSource); ok {
		pty.taps = taps
	}
	cols, rows := sessionScreenSize(s)
	// Seed the job emulator with the prompt line from the session's long-lived
	// capture emulator: the shell painted it before the job started, so the
	// PTY stream only resends incremental input-line repaints and the first
	// returned line would otherwise begin mid-row (unpainted prompt column).
	var seed mcp.ScreenSeed
	if cap := a.sessionCaptureFor(s); cap != nil {
		cap.mu.Lock()
		seed = cap.screen.PromptSeed()
		if seed.Line == "" {
			// The capture missed the prompt (e.g. recreated after a resize on
			// a remote that never repaints — SSH reflows far-side only). Fall
			// back to the row carried across the resize; flow-style streams
			// continue right after the seeded prompt on the fresh grid.
			seed = cap.carriedSeed
			seed.Y = 0
		}
		cap.mu.Unlock()
	}
	dur := time.Duration(hardLimitMs) * time.Millisecond
	var job *mcp.Job
	var err error
	if armed {
		job, err = a.jobRegistry().StartArmedWithScreen(pty, sessionID, command, newlineFor(s), dur, mcp.DefaultMaxOutput, cols, rows, seed)
	} else {
		job, err = a.jobRegistry().StartWithScreen(pty, sessionID, command, newlineFor(s), dur, mcp.DefaultMaxOutput, cols, rows, seed)
	}
	if err != nil {
		return "", err
	}
	return job.ID, nil
}

// PollForeground implements mcp.ForegroundJobs.
func (a *App) PollForeground(jobID string, offset, max int) (stdout, stderr []byte, exitCode int, state string, err error) {
	job, ok := a.jobRegistry().Lookup(jobID)
	if !ok {
		return nil, nil, -1, "unknown", mcp.ErrUnknownJob
	}
	out, errOut, code, st, jerr := job.Snapshot()
	if offset < 0 {
		offset = 0
	}
	if offset > len(out) {
		offset = len(out)
	}
	out = out[offset:]
	if max > 0 && len(out) > max {
		out = out[:max]
	}
	return out, errOut, code, st, jerr
}

// JobDroppedBytes reports output bytes a job discarded when its stream buffer
// filled. Configuration backup / read-back paths use it to refuse an
// incomplete capture instead of silently storing or comparing a truncated
// configuration (which would make config_diff report a false "identical").
func (a *App) JobDroppedBytes(jobID string) int64 {
	job, ok := a.jobRegistry().Lookup(jobID)
	if !ok {
		return 0
	}
	return job.DroppedBytes()
}

// FinishedLatestJobID returns the session's latest foreground job id when it
// has already finished, so uniterm_collect_output can hand back the completed
// result alongside the fresh observer it had to start.
func (a *App) FinishedLatestJobID(sessionID string) string {
	return a.jobRegistry().FinishedLatestJobID(sessionID)
}

// StartForegroundCapture passively collects terminal output using the same
// job engine and completion rules as foreground command execution.
func (a *App) StartForegroundCapture(sessionID string, hardLimitMs int) (string, error) {
	if a.sessionManager == nil {
		return "", errors.New("session manager not initialized")
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return "", fmt.Errorf("session not found: %s", sessionID)
	}
	if job, ok := a.jobRegistry().Collect(sessionID, time.Duration(hardLimitMs)*time.Millisecond); ok {
		return job.ID, nil
	}
	p := ptyAdapter{s: s}
	if taps, ok := s.(tapSource); ok {
		p.taps = taps
	}
	cols, rows := sessionScreenSize(s)
	job, err := a.jobRegistry().ObserveWithScreen(p, sessionID,
		time.Duration(hardLimitMs)*time.Millisecond,
		cols, rows)
	if err != nil {
		return "", err
	}
	return job.ID, nil
}

// InterruptForeground implements mcp.ForegroundJobs.
func (a *App) InterruptForeground(jobID, _ string) error {
	return a.jobRegistry().Interrupt(jobID)
}

// screenCols/screenRows live above StartForeground; the capture emulator
// shares the same grid constants.

// sessionCapture is one session's screen emulator, attached before connecting
// so the first capture includes output already displayed by the terminal.
// Its additive taps are unsubscribed when the session disconnects.
type sessionCapture struct {
	mu        sync.Mutex
	screen    *mcp.Screen
	dataOff   func()
	statusOff func()
	// carriedSeed holds the prompt-row snapshot taken when a resize replaced
	// this capture. Remotes that don't repaint after a resize (SSH) leave the
	// fresh emulator blank, so foreground jobs fall back to this seed.
	carriedSeed mcp.ScreenSeed
}

// CaptureScreen snapshots a live session's terminal screen — what the user
// currently sees, redraw-resolved. Serves the MCP uniterm_capture tool and
// the built-in panel's collect-output fallback.
func (a *App) CaptureScreen(sessionID string, tailLines int) (string, error) {
	if a.sessionManager == nil {
		return "", errors.New("session manager not initialized")
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return "", fmt.Errorf("session not found: %s", sessionID)
	}
	cap := a.sessionCaptureFor(s)
	cap.mu.Lock()
	defer cap.mu.Unlock()
	if tailLines <= 0 {
		tailLines = 200
	}
	return cap.screen.Tail(tailLines), nil
}

// sessionCaptureFor lazily creates the emulator+tap pair for a session.
func (a *App) sessionCaptureFor(s session.Session) *sessionCapture {
	a.captureMu.Lock()
	defer a.captureMu.Unlock()
	if a.captures == nil {
		a.captures = make(map[string]*sessionCapture)
	}
	if c, ok := a.captures[s.ID()]; ok {
		return c
	}
	cols, rows := sessionScreenSize(s)
	screen := mcp.NewScreen(cols, rows)
	c := &sessionCapture{screen: screen}
	if taps, ok := s.(tapSource); ok {
		c.dataOff = taps.AddDataTap(func(b []byte) {
			c.mu.Lock()
			screen.Feed(b)
			c.mu.Unlock()
		})
		// Detach asynchronously: the untap helpers take the session mutex,
		// which the tap callback itself may be running under.
		c.statusOff = taps.AddStatusTap(func(st session.SessionStatus) {
			if st == session.StatusDisconnected || st == session.StatusError {
				go a.removeCapture(s.ID())
			}
		})
	}
	a.captures[s.ID()] = c
	return c
}

// removeCapture drops a session's capture emulator and unsubscribes its taps.
func (a *App) removeCapture(id string) {
	a.captureMu.Lock()
	c, ok := a.captures[id]
	delete(a.captures, id)
	a.captureMu.Unlock()
	if ok {
		if c.dataOff != nil {
			c.dataOff()
		}
		if c.statusOff != nil {
			c.statusOff()
		}
	}
}

// SendKey types text or a control key into a live session's terminal — the
// backend twin of the built-in panel's send_terminal_key, shared by the MCP
// uniterm_send_key tool. control is "ctrl_c" | "ctrl_d" | "enter"; with text,
// sendEnter appends the shell newline.
func (a *App) SendKey(sessionID, text, control string, sendEnter bool) error {
	if a.sessionManager == nil {
		return errors.New("session manager not initialized")
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return fmt.Errorf("session not found: %s", sessionID)
	}
	var data string
	switch control {
	case "ctrl_c":
		// Built-in AI and MCP send-key calls share this path. Sending ETX
		// alone cannot finish jobs on CLIs without a shell completion marker.
		return a.jobRegistry().InterruptSession(sessionID, func() error {
			return s.Write([]byte{3})
		})
	case "ctrl_d":
		data = "\x04"
	case "enter":
		data = newlineFor(s)
	case "":
		if text == "" {
			return errors.New("either text or control is required")
		}
		data = text
		if sendEnter {
			data += newlineFor(s)
		}
	default:
		return fmt.Errorf("unknown control %q (want ctrl_c|ctrl_d|enter)", control)
	}
	return s.Write([]byte(data))
}
