// Package mcp exposes uniTerm as an MCP (Model Context Protocol) server so
// external AI agents (Claude Code, Codex CLI, Kimi CLI, ...) can run commands
// on the user's saved / live SSH connections without ever seeing a password
// or private key: the app holds the credentials, executes through its own
// authenticated clients, and gates every command behind an approval dialog
// surfaced in the UI.
//
// Transport: Streamable HTTP on loopback by default (remote access is opt-in), authenticated with a
// per-client bearer token (stored as SHA-256, shown once at creation).
package mcp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/junzhoublog/timdft/backend/log"
	"github.com/junzhoublog/timdft/backend/netops"
	"github.com/junzhoublog/timdft/backend/wireshark"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// DefaultPort is the MCP endpoint's listen port. Uncommon on purpose; the
// user can override it in settings.
const DefaultPort = 61207

// DefaultApprovalTimeout bounds how long a tool call waits for the user to
// answer the approval dialog. Kept under Codex's 120s tools/call limit so a
// stale approval can never fire after the client already gave up.
const DefaultApprovalTimeout = 110 * time.Second

// DefaultSyncTimeout is how long exec_command waits for completion before
// returning an async handle (commandId) the agent can poll.
const DefaultSyncTimeout = 20 * time.Second

// DefaultCommandTimeout is the hard runtime cap for one exec command.
const DefaultCommandTimeout = 5 * time.Minute

// DefaultMaxOutputBytes caps the output carried back in one tool result;
// larger output is truncated with a marker.
const DefaultMaxOutputBytes = 64 * 1024

// SessionFunc resolves a live session id to its SSH executor. Injected by the
// App layer (backend/session imports are kept out of this package's API so
// the mcp package stays testable in isolation).
type SessionFunc func(sessionID string) (SSHExecutor, bool)

// FileEntry is one remote listing row for list_remote_dir (kept free of
// session types so the mcp package stays isolated).
type FileEntry struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	IsDir   bool   `json:"isDir"`
	ModTime int64  `json:"modTime,omitempty"`
	Mode    string `json:"mode,omitempty"`
}

// CommandFunc resolves a commandId to its owning session's executor and the
// session id. Injected by the App layer.
type CommandFunc func(commandID string) (sessionID string, exec SSHExecutor, ok bool)

// SkillMeta is one installed skill, as seen through the MCP tool surface.
type SkillMeta struct {
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	IsSystem       bool     `json:"isSystem"`
	HasReferences  bool     `json:"hasReferences"`
	ScriptCount    int      `json:"scriptCount"`
	ModelInvocable bool     `json:"modelInvocable"`
	Enabled        bool     `json:"enabled"`
	ContentHash    string   `json:"contentHash,omitempty"`
	ManifestPath   string   `json:"manifestPath,omitempty"`
	CoreSections   []string `json:"coreSections,omitempty"`
	RequiredTools  []string `json:"requiredTools,omitempty"`
	RequiredGates  []string `json:"requiredGates,omitempty"`
	Layers         []string `json:"layers,omitempty"`
	DependsOn      []string `json:"dependsOn,omitempty"`
}

// Env is everything the MCP server needs from the app. All fields are
// read-only after Start.
type Env struct {
	Sessions SessionFunc
	// Commands resolves a commandId to its owning session + executor.
	Commands CommandFunc
	// ListSessions returns live session metadata (id, type, title, status).
	ListSessions func() []SessionSummary
	// ListConnections returns saved SSH connection profiles with safe
	// metadata only — never credentials.
	ListConnections func() []ConnectionSummary
	// Connect opens a new SSH session for a saved connection id and returns
	// the session id. The approval gate runs before dialing.
	Connect func(connectionID string) (sessionID string, err error)
	// OpenTerminal opens a saved terminal profile, or an ad hoc local/WSL terminal.
	OpenTerminal func(connectionID, terminalType, shellPath string) (string, error)
	// Approve surfaces a confirmation request to the user and waits for the
	// verdict. err is non-nil on timeout/no-window.
	Approve func(req ApprovalRequest) error
	// Audit appends one JSONL entry.
	Audit func(entry AuditEntry)
	// Policy returns the active approval policy for external MCP calls
	// (the call carries a client token in ctx).
	Policy func() Policy
	// BuiltinPolicy returns the approval policy for the built-in AI's calls
	// (in-process "timdft" session / RunBuiltinRemoteTool — no token in ctx).
	// F70: built-in AI and external MCP approval policies are independent;
	// nil falls back to Policy.
	BuiltinPolicy func() Policy
	// BrowserPort returns the CDP loopback port of a live browser session —
	// the browser MCP tools drive that window over DevTools. nil (or an error
	// for non-browser sessions) disables the toolset.
	BrowserPort func(sessionID string) (int, error)
	// BrowserFocus retargets the CDP proxy at the given session port. Called by
	// the browser toolset on every tool call so, with MULTIPLE embedded browser
	// sessions open, the proxy always points at the session the call targets
	// (previously it stayed on the last-attached one).
	BrowserFocus func(port int)
	// Netops is the network maintenance toolbox implementation shared by the
	// UI panel and the timdft_netops_* tools. nil disables the toolset.
	Netops *netops.Service
	// Wireshark is the separate stdio helper's capture/analysis
	// implementation. It is registered on the standalone helper only.
	Wireshark *wireshark.Service
	// NetopsPSRun runs the full 0-10 CLI (common-netops-toolbox script) and
	// returns parsed key=value output. nil disables timdft_netops_run.
	NetopsPSRun func(action, target, extra string) netops.PSResult
	// NetopsCameraSnapshot grabs a single JPEG frame from a camera RTSP stream
	// (read-only). nil disables timdft_netops_camera action=snapshot.
	NetopsCameraSnapshot func(target, rtsp string) map[string]string
	// NetopsLocalService starts/stops a built-in local server (write-class).
	NetopsLocalService func(in LocalServiceRequest) (string, error)
	// NetopsFirewall probes/lists/changes a saved remote host's firewall using
	// the saved connection's credentials (never inline passwords).
	NetopsFirewall func(action, connID string) (any, error)
	// NetcfgValidate runs skills/netcfg-studio/scripts/validate_config.py on the
	// generated configuration and returns its report (生成后自动预检回灌).
	NetcfgValidate func(vendor, script string) (string, error)
	// ResolveTokenInfo resolves a token hash to its current client name.
	// When set, it is preferred over ResolveToken for hot-reloaded tokens.
	ResolveTokenInfo func(hash string) TokenInfo
	// ResolveToken resolves a token hash to its client name, re-reading
	// persisted tokens when the file changed (so tokens written elsewhere
	// take effect without a restart). "" = unknown token. When nil, the
	// in-memory map from SetTokens is authoritative.
	ResolveToken func(hash string) (name string)
	// FileSession resolves a live session id to its companion file-transfer
	// executor (created lazily per the connection's file protocol); an
	// error when the session is gone, not SSH, or the transfer session
	// cannot be opened — the text reaches the AI caller.
	FileSession func(sessionID string) (FileExecutor, error)
	// Foreground runs a command in the live terminal PTY as an async job and
	// completes on a shell acknowledgement, never terminal silence. When nil the
	// unified timdft_exec tool reports foreground mode unsupported; background
	// mode still works over Sessions/Commands.
	Foreground ForegroundJobs
	// ExecMode returns the user-selected execution mode: "background" (SSH
	// non-PTY exec tools) or "foreground" (live-terminal tools plus capture /
	// send-key). Read once per server Start to pick the registered toolset;
	// the user stops the endpoint before changing it in settings.
	// "" / unknown falls back to background.
	ExecMode func() string
	// Capture snapshots a live session's terminal screen (redraw-resolved,
	// like what the user sees). Used by the foreground toolset's
	// uniterm_capture; nil disables the tool.
	Capture func(sessionID string, tailLines int) (string, error)
	// SendKey types text or a control key into a live session's terminal.
	// text is typed verbatim (sendEnter appends the shell newline); control
	// is "ctrl_c" | "ctrl_d" | "enter". Used by uniterm_send_key; nil
	// disables the tool.
	SendKey func(sessionID, text, control string, sendEnter bool) error
	// Collect starts read-only output observation using the foreground job engine.
	Collect func(sessionID string, hardLimitMs int) (string, error)
	// SessionShell returns the live session's detected shell name (bash, zsh,
	// powershell, …) or "" when it has none — serial/telnet consoles and SSH
	// sessions to network-device CLIs. Used to pick the network-device command
	// risk classifier on vendor CLIs.
	SessionShell func(sessionID string) string
	// StateDir persists validation/change workflow state (agent-changes.json).
	// Empty keeps the in-memory behavior used by isolated tests.
	StateDir func() string
	// DeviceName returns the device's name for a session (parsed from its
	// vendor prompt, falling back to the session title). Used for backup
	// file naming; "" when unknown.
	DeviceName func(sessionID string) string
	// OpsLogDir returns the directory for TIMDFT's per-day Chinese operation
	// log (operations-YYYYMMDD.log); "" disables the log.
	OpsLogDir func() string
	// BackupsDir returns the directory for first-login configuration
	// backups; "" disables backups.
	BackupsDir func() string
	// SkillsList returns the installed skill metas (name/description/…).
	SkillsList func() ([]SkillMeta, error)
	// SkillRead returns one file inside a skill (SKILL.md by default).
	SkillRead func(name, relPath string) (string, error)
	// DrawioDir returns the materialized 拓智图 draw.io CLI directory; "" disables drawing tools.
	DrawioDir func() string
	// DrawioOutputDir returns where drawing deliverables are written; "" disables.
	DrawioOutputDir func() string
}

// ForegroundJobs is the unified async-job surface for the live-PTY (foreground)
// mode. Implemented by the App layer over the foreground job registry; kept as an
// interface so the mcp package stays testable without a real session.
type ForegroundJobs interface {
	// StartForeground types command into sessionID's live terminal and returns
	// a jobId. hardLimitMs bounds this
	// wait. On timeout the command and output tap continue until real completion.
	StartForeground(sessionID, command string, hardLimitMs int) (jobID string, err error)
	// PollForeground returns output-so-far, exit code and state for a jobId.
	PollForeground(jobID string, offset, max int) (stdout, stderr []byte, exitCode int, state string, err error)
	// InterruptForeground stops a running foreground job.
	InterruptForeground(jobID, signal string) error
}

// SessionSummary is one live session row for list_sessions.
type SessionSummary struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status string `json:"status"`
	// Cwd is the last OSC-7 reported working directory, if known.
	Cwd string `json:"cwd,omitempty"`
	// CDPPort is the loopback DevTools port of a browser session (type
	// browser) — e.g. for @playwright/mcp --cdp-endpoint http://127.0.0.1:<port>.
	CDPPort int `json:"cdpPort,omitempty"`
}

// ConnectionSummary is one saved connection for list_connections. Deliberately
// free of credential fields.
type ConnectionSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
	Host string `json:"host"`
	Port int    `json:"port"`
	User string `json:"user"`
}

// SSHExecutor runs one command on an authenticated SSH connection and
// returns stdout, stderr, the exit code and an async handle when the sync
// wait budget is exceeded. Implemented by session.SSHSession.
type SSHExecutor interface {
	// MCPExec runs cmd. If the command is still running after syncTimeout it
	// keeps running and commandID is set; poll with MCPLatestOutput.
	MCPExec(cmd string, syncTimeout, hardTimeout, maxOutput int) (stdout, stderr []byte, exitCode int, commandID string, err error)
	// MCPLatestOutput returns the captured output so far for a commandID.
	MCPLatestOutput(commandID string, offset int, max int) (stdout, stderr []byte, exitCode int, state string, err error)
	// MCPInterrupt kills a command started via MCPExec.
	MCPInterrupt(commandID string, signal string) error
}

// FileExecutor carries the SFTP-backed file tools. Split from SSHExecutor so
// the exec group can be implemented/tested without SFTP.
type FileExecutor interface {
	MCPListDir(remotePath string) (entries []FileEntry, err error)
	MCPWriteFile(localPath, remotePath string) (bytes int64, err error)
	MCPReadRemoteToFile(remotePath, localPath string) (bytes int64, err error)
}

// Policy is the approval policy for exec calls.
//   - "confirm_write": only risk≥write commands (default)
//   - "confirm_all": every command needs approval
//   - "confirm_dangerous": only dangerous commands
//   - "bypass": no dialogs (dangerous commands still require approval)
type Policy string

const (
	PolicyConfirmAll       Policy = "confirm_all"
	PolicyConfirmWrite     Policy = "confirm_write"
	PolicyConfirmDangerous Policy = "confirm_dangerous"
	PolicyBypass           Policy = "bypass"
)

// RiskClass is the coarse command classification used by the policy engine.
type RiskClass int

const (
	RiskRead RiskClass = iota
	RiskWrite
	RiskDangerous
	// RiskUnknown: the verb is not in the read/write vocabulary (O12). It is
	// ordered after RiskDangerous so every confirmation policy that covers
	// writes (risk >= RiskWrite) covers unknown commands too — an unknown
	// command is never treated as read-only. Its output ordering above
	// dangerous is only the numeric encoding; gateExec compares thresholds.
	RiskUnknown
)

// ApprovalRequest is one confirmation dialog.
type ApprovalRequest struct {
	ID         string `json:"id"`
	Client     string `json:"client"` // token name of the calling agent
	Connection string `json:"connection"`
	Command    string `json:"command"`
	Cwd        string `json:"cwd,omitempty"`
	Timeout    int    `json:"timeout"`
	CreatedAt  int64  `json:"createdAt"`
}

// AuditEntry is one JSONL line in mcp-audit.log.
type AuditEntry struct {
	Time     string `json:"time"`
	Token    string `json:"token"`
	Tool     string `json:"tool"`
	Session  string `json:"session,omitempty"`
	Command  string `json:"command,omitempty"`
	ExitCode int    `json:"exitCode,omitempty"`
	Approved *bool  `json:"approved,omitempty"`
	Error    string `json:"error,omitempty"`
}

// Server is the uniTerm MCP server: HTTP listener + SDK server + token auth.
type Server struct {
	env Env

	// Serialize listener transitions separately from state/token access.
	lifecycleMu sync.Mutex
	listenPort  int
	allowRemote bool

	mu      sync.Mutex
	tokens  map[string]TokenInfo // keyed by sha256(token)
	handler *mcp.StreamableHTTPHandler
	sdk     *mcp.Server // live SDK server, for dynamic tool bridging
	localID string      // cached local-shell terminal id (F12 本地/设备隔离)
	ln      net.Listener
	httpSrv *http.Server
	port    int
	started bool
	// finishedBg caches sync-completed background results for the unified
	// uniterm_exec_result poll path (keyed by bg- jobId).
	tlsCertFile      string
	tlsKeyFile       string
	finishedBg       map[string]finishedBackground
	foregroundOutput map[string]terminalOutputOptions
	// previews tracks live draw.io preview servers by port (killed/replaced
	// by timdft_topology_preview; no orphaned node processes).
	previews map[string]*previewProc
	// previewMu serializes the whole stop-old → start-new → register
	// replacement flow (s.mu alone only guards the map, and Kill/Wait may
	// block, so they must not run under s.mu).
	previewMu sync.Mutex
	// argSchemas records each tool's inferred input schema so the argument
	// normalization middleware can repair client-side type drift (argnorm.go).
	argMu      sync.RWMutex
	argSchemas map[string]*jsonschema.Schema
	// toolNames records every registered tool name, so an unknown-name call can
	// be audited before the SDK rejects it. Guarded by argMu.
	toolNames map[string]bool

	// changeMu guards validation and per-change workflow records.
	changeMu    sync.Mutex
	validations map[string]validationRecord
	changes     map[string]*changeRecord

	// rulesMu guards per-client bootstrap receipts for the write-tool gate.
	rulesMu  sync.Mutex
	receipts map[string]rulesReceipt

	// skillReadMu guards per-client skill-file read receipts, so re-reading an
	// unchanged file does not resend the full text.
	skillReadMu sync.Mutex
	skillReads  map[string]map[string]string

	// observedOutput is the anti-injection buffer (echoed rule): recent tool
	// output lines. A command that appears in them was copied out of untrusted
	// output — a prompt-injection replay — and must be confirmed regardless of
	// its graded risk. This deliberately adds confirmation even in bypass mode.
	observedMu    sync.Mutex
	observedLines []string
	observedSize  int

	// deviceNameMu guards lastDeviceName: the last non-empty device name each
	// session resolved to. A transient resolution failure must not degrade
	// deviceKey to a session-scoped interlock key while another channel holds
	// device:<name> for the same physical device (F47).
	deviceNameMu   sync.Mutex
	lastDeviceName map[string]string

	// vendorMu guards vendorByDevice: the vendor identified from a device's own
	// version banner (display version), cached per device key so repeated
	// validations do not re-run the command (F55).
	vendorMu       sync.Mutex
	vendorByDevice map[string]string
}

// TokenInfo is the stored form of one client token. Tokens identify the client
// for approvals and audit; they carry no per-tool permission profile. Tool
// access is uniform across clients and gated by the approval policy instead.
type TokenInfo struct {
	Name string `json:"name"`
}

// NewServer builds a server (not yet listening).
func NewServer(env Env) *Server {
	srv := &Server{env: env, tokens: make(map[string]TokenInfo), validations: make(map[string]validationRecord), changes: make(map[string]*changeRecord)}
	srv.loadPersistedChanges()
	return srv
}

// Port reports the listening port (0 when not running).
func (s *Server) Port() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.port
}

// Running reports whether the HTTP listener is up.
func (s *Server) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started
}

// SetTokens replaces the token set (called when settings change).
func (s *Server) SetTokens(tokens map[string]TokenInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens = tokens
}

// SetTLSFiles configures the PEM certificate and key required for remote
// (non-loopback) MCP serving. Loopback HTTP remains unchanged.
func (s *Server) SetTLSFiles(certFile, keyFile string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tlsCertFile = certFile
	s.tlsKeyFile = keyFile
}

// Start preserves active sessions when the listener configuration is unchanged.
// Otherwise it restarts the listener on the requested port. Remote access must be
// explicitly enabled; otherwise both the listener and SDK restrict it to localhost.
func (s *Server) Start(port int, allowRemote bool) error {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if allowRemote && (strings.TrimSpace(s.tlsCertFile) == "" || strings.TrimSpace(s.tlsKeyFile) == "") {
		return fmt.Errorf("remote MCP requires tlsCertFile and tlsKeyFile (PEM); loopback HTTP remains available")
	}
	s.mu.Lock()
	unchanged := s.started && s.listenPort == port && s.allowRemote == allowRemote
	s.mu.Unlock()
	if unchanged {
		return nil
	}
	s.stop()

	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "TIMDFT",
		Version: "1.0.0",
	}, s.serverOptions())
	// Normalization runs inside recoverMiddleware so a panic while repairing
	// arguments is still contained, and before the SDK validates them.
	srv.AddReceivingMiddleware(recoverMiddleware, s.normalizeArgsMiddleware, s.auditUnknownToolMiddleware)
	s.registerTools(srv)

	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return srv
	}, &mcp.StreamableHTTPOptions{DisableLocalhostProtection: allowRemote})

	host := "127.0.0.1"
	if allowRemote {
		host = "0.0.0.0"
	}
	ln, err := net.Listen("tcp4", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("mcp: listen: %w", err)
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", s.authMiddleware(s.auditHTTPRejections(handler)))
	httpSrv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}

	s.mu.Lock()
	s.handler = handler
	s.sdk = srv
	s.ln = ln
	s.httpSrv = httpSrv
	s.port = ln.Addr().(*net.TCPAddr).Port
	s.listenPort = port
	s.allowRemote = allowRemote
	s.started = true
	s.mu.Unlock()

	go func() {
		var err error
		if allowRemote {
			err = httpSrv.ServeTLS(ln, s.tlsCertFile, s.tlsKeyFile)
		} else {
			err = httpSrv.Serve(ln)
		}
		if err != nil && err != http.ErrServerClosed {
			log.Writef("mcp: serve: %v", err)
		}
	}()
	log.Writef("mcp: server listening on %s", ln.Addr())
	return nil
}

// Stop tears the listener down.
func (s *Server) Stop() {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	s.stop()
}

// stop requires lifecycleMu to be held.
func (s *Server) stop() {
	s.mu.Lock()
	httpSrv := s.httpSrv
	s.httpSrv = nil
	s.ln = nil
	s.handler = nil
	s.port = 0
	s.started = false
	s.mu.Unlock()
	if httpSrv != nil {
		_ = httpSrv.Close()
	}
	// Preview node processes are detached from request contexts; without
	// this sweep they would outlive an MCP disable/restart.
	s.stopAllPreviews()
}

// tokenNameContextKey carries the resolved token name from the auth
// middleware into tool handlers (the SDK passes req.Context() through).
type tokenNameContextKey struct{}

// recoverMiddleware turns any unexpected panic inside an MCP request handler
// into a JSON-RPC error instead of crashing the whole uniTerm process. The
// go-sdk dispatches JSON-RPC handlers on a dedicated goroutine outside
// net/http's built-in recovery, so panics here would otherwise be fatal.
func recoverMiddleware(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (res mcp.Result, err error) {
		defer func() {
			if r := recover(); r != nil {
				log.Writef("mcp: panic in %s: %v\n%s", method, r, debug.Stack())
				res = nil
				err = fmt.Errorf("internal error handling %s: %v", method, r)
			}
		}()
		return next(ctx, method, req)
	}
}

// authMiddleware rejects requests without a valid bearer token. Loopback
// binding alone is not trust: browser pages and local processes can reach
// 127.0.0.1 unauthenticated. Token resolution prefers Env.ResolveToken
// (file-backed, hot-reloaded); the in-memory map is the fallback. The
// resolved token name is stashed in the request context so tool handlers can
// label approvals/audit entries.
func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Validate browser origins on every method, including GET streams.
		// CLI clients and SSH forwarding normally send no Origin header.
		if !validRequestOrigin(r) {
			s.auditRejection(r.Context(), "(auth)", fmt.Sprintf(
				"invalid Origin header from %s on %s %s", r.RemoteAddr, r.Method, r.URL.Path))
			http.Error(w, "Forbidden: invalid Origin header", http.StatusForbidden)
			return
		}
		token := bearerToken(r)
		key := HashToken(token)
		info := TokenInfo{}
		if s.env.ResolveTokenInfo != nil {
			info = s.env.ResolveTokenInfo(key)
		} else if s.env.ResolveToken != nil {
			info.Name = s.env.ResolveToken(key)
		}
		if info.Name == "" {
			s.mu.Lock()
			resolved, ok := s.tokens[key]
			s.mu.Unlock()
			if !ok {
				// Never record the token itself — only whether it was absent or
				// unrecognized, which is what distinguishes a config mistake
				// from a rotated token.
				reason := "invalid or revoked bearer token"
				if token == "" {
					reason = "missing bearer token"
				}
				s.auditRejection(r.Context(), "(auth)", fmt.Sprintf(
					"%s from %s on %s %s", reason, r.RemoteAddr, r.Method, r.URL.Path))
				w.Header().Set("WWW-Authenticate", `Bearer realm="TIMDFT"`)
				http.Error(w, "invalid or missing token", http.StatusUnauthorized)
				return
			}
			info = resolved
		}
		ctx := context.WithValue(r.Context(), tokenNameContextKey{}, info.Name)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func validRequestOrigin(r *http.Request) bool {
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return true
	}
	if len(origins) != 1 || origins[0] == "" {
		return false
	}
	origin, err := url.Parse(origins[0])
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return err == nil && origin.Scheme == scheme && strings.EqualFold(origin.Host, r.Host) &&
		origin.User == nil && origin.Path == "" && origin.RawQuery == "" && !origin.ForceQuery && origin.Fragment == ""
}

// bearerToken extracts the Authorization: Bearer value.
func bearerToken(r *http.Request) string {
	const prefix = "Bearer "
	auth := r.Header.Get("Authorization")
	if len(auth) > len(prefix) && (auth[:len(prefix)] == prefix || auth[:len(prefix)] == "bearer ") {
		return auth[len(prefix):]
	}
	return ""
}

// GenerateToken mints a new random 32-byte hex token and returns it together
// with its stored hash key.
func GenerateToken() (token, hashKey string) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	token = hex.EncodeToString(buf)
	hash := sha256.Sum256([]byte(token))
	return token, hex.EncodeToString(hash[:])
}

// HashToken derives the storage key for a plaintext token.
func HashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

// TokenEntry is one persisted token record (hash only — the plaintext is
// shown once and then forgotten).
type TokenEntry struct {
	Name string `json:"name"`
	Hash string `json:"hash"`
}
