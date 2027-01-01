package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junzhoublog/timdft/backend/log"
	"github.com/junzhoublog/timdft/backend/mcp"
	"github.com/junzhoublog/timdft/backend/session"
	"github.com/junzhoublog/timdft/backend/store"
	"golang.org/x/crypto/ssh"
)

func TestMCPForegroundDiscoversAllTextTerminals(t *testing.T) {
	dir := t.TempDir()
	cs, err := store.NewConnectionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{sessionManager: session.NewSessionManager(), connectionStore: cs, localStateStore: store.NewLocalStateStore(dir)}
	profiles := []session.ConnectionConfig{}
	for _, kind := range []string{"ssh", "local", "wsl", "telnet", "mosh", "serial", "tcp", "sftp"} {
		cfg := session.ConnectionConfig{ID: kind, Type: kind, Name: kind}
		profiles = append(profiles, cfg)
		if _, err := a.sessionManager.Create(kind, cfg); err != nil {
			t.Fatal(err)
		}
	}
	if err := cs.Save(session.ConnectionStoreData{Connections: profiles}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mode string
		want int
	}{{"foreground", 7}, {"background", 1}} {
		if err := a.localStateStore.Save(store.LocalState{MCP: &store.MCPSettings{ExecMode: tc.mode}}); err != nil {
			t.Fatal(err)
		}
		listed, saved := a.mcpListSessions(), a.mcpListConnections()
		if len(listed) != tc.want || len(saved) != tc.want {
			t.Fatalf("%s: sessions=%d profiles=%d", tc.mode, len(listed), len(saved))
		}
		for _, row := range listed {
			if row.Type == "sftp" {
				t.Fatal("file session exposed as terminal")
			}
		}
	}
}

func TestMCPBrowserSessionsDiscoverableInBothExecModes(t *testing.T) {
	dir := t.TempDir()
	cs, err := store.NewConnectionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{sessionManager: session.NewSessionManager(), connectionStore: cs, localStateStore: store.NewLocalStateStore(dir)}
	bcfg := session.ConnectionConfig{ID: "browser-1", Type: "browser", Name: "设备 Web"}
	if _, err := a.sessionManager.Create("browser", bcfg); err != nil {
		t.Fatal(err)
	}
	if err := cs.Save(session.ConnectionStoreData{Connections: []session.ConnectionConfig{bcfg}}); err != nil {
		t.Fatal(err)
	}
	// Browser sessions are real browser windows driven over CDP, not PTYs:
	// agents must see them (and saved browser profiles) in both exec modes.
	for _, mode := range []string{"background", "foreground"} {
		if err := a.localStateStore.Save(store.LocalState{MCP: &store.MCPSettings{ExecMode: mode}}); err != nil {
			t.Fatal(err)
		}
		sessions := a.mcpListSessions()
		if len(sessions) != 1 || sessions[0].Type != "browser" {
			t.Fatalf("%s: sessions = %+v", mode, sessions)
		}
		conns := a.mcpListConnections()
		if len(conns) != 1 || conns[0].Type != "browser" || conns[0].ID != "browser-1" {
			t.Fatalf("%s: connections = %+v", mode, conns)
		}
	}
}

func TestMCPTokensPersistNameAndHashWithoutScope(t *testing.T) {
	a := &App{dataDir: t.TempDir()}
	if _, err := a.GenerateMCPToken("reader"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.GenerateMCPToken("operator"); err != nil {
		t.Fatal(err)
	}
	data, err := a.mcpReadTokens()
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Tokens) != 2 || data.Tokens[0].Name != "reader" || data.Tokens[1].Name != "operator" {
		t.Fatalf("tokens = %+v", data.Tokens)
	}
	for _, rec := range data.Tokens {
		if rec.Hash == "" {
			t.Fatalf("token %q has no hash", rec.Name)
		}
	}
	loaded := a.mcpLoadTokens()
	if loaded[data.Tokens[0].Hash].Name != "reader" || loaded[data.Tokens[1].Hash].Name != "operator" {
		t.Fatalf("loaded tokens = %+v", loaded)
	}
	// A legacy mcp.json still carrying "scope" must load, and the field is
	// dropped on the next write: tokens no longer gate tool access.
	legacy := `{"tokens":[{"name":"old","hash":"abc","scope":"read"}]}`
	if err := os.WriteFile(a.mcpTokensPath(), []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	if got := a.mcpLoadTokens()["abc"]; got.Name != "old" {
		t.Fatalf("legacy token = %+v", got)
	}
	if _, err := a.GenerateMCPToken("rotated"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(a.mcpTokensPath())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "scope") {
		t.Fatalf("scope still persisted after removal: %s", raw)
	}
}

// KB and generation are cross-cutting capabilities: the generation and
// discipline skills must declare their dependency on the KB layer, so the
// router and the graded context cannot silently drop it.
func TestSystemSkillManifestsDeclareCrossLayerDependencies(t *testing.T) {
	for _, test := range []struct {
		skill       string
		layer       string
		dependsOnKB bool
	}{
		{"netcfg-studio", "generation", true},
		{"serial-console-ops", "discipline", true},
		{"survey-delivery-fault-kb", "kb", false},
	} {
		raw, err := builtinSkillsFS.ReadFile("skills/" + test.skill + "/skill-manifest.json")
		if err != nil {
			t.Fatalf("%s: %v", test.skill, err)
		}
		var doc struct {
			Layers        []string `json:"layers"`
			DependsOn     []string `json:"dependsOn"`
			RequiredTools []string `json:"requiredTools"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("%s: %v", test.skill, err)
		}
		if len(doc.Layers) != 1 || doc.Layers[0] != test.layer {
			t.Errorf("%s layers = %v, want [%s]", test.skill, doc.Layers, test.layer)
		}
		hasKBDep := false
		for _, d := range doc.DependsOn {
			if d == "kb" {
				hasKBDep = true
			}
		}
		if hasKBDep != test.dependsOnKB {
			t.Errorf("%s dependsOn = %v, want kb=%v", test.skill, doc.DependsOn, test.dependsOnKB)
		}
		if test.dependsOnKB {
			found := false
			for _, tool := range doc.RequiredTools {
				if strings.HasPrefix(tool, "timdft_kb_") {
					found = true
				}
			}
			if !found {
				t.Errorf("%s must require KB tools: %v", test.skill, doc.RequiredTools)
			}
		}
	}
}

func TestMCPListSkillsFiltersDisabledAndNonInvocable(t *testing.T) {
	dir := t.TempDir()
	skills := store.NewSkillsStore(dir)
	write := func(name, extra string) {
		t.Helper()
		skillDir := filepath.Join(dir, "skills", name)
		if err := os.MkdirAll(skillDir, 0755); err != nil {
			t.Fatal(err)
		}
		content := "---\nname: " + name + "\ndescription: test skill\n" + extra + "---\nbody"
		if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("enabled", "")
	write("disabled", "")
	write("non-invocable", "disable-model-invocation: true\n")
	manifest := `{"coreSections":["核心规则"],"requiredTools":["timdft_kb_query"],"requiredGates":["cite_sources"]}`
	if err := os.WriteFile(filepath.Join(dir, "skills", "enabled", "skill-manifest.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := skills.List(); err != nil {
		t.Fatal(err)
	}
	if err := skills.SetEnabled("disabled", false); err != nil {
		t.Fatal(err)
	}
	a := &App{skillsStore: skills}
	got, err := a.mcpListSkills()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "enabled" || !got[0].Enabled {
		t.Fatalf("skills = %+v", got)
	}
	if got[0].ContentHash == "" || got[0].ManifestPath != "skill-manifest.json" || len(got[0].RequiredGates) != 1 || got[0].RequiredGates[0] != "cite_sources" {
		t.Fatalf("skill manifest = %+v", got[0])
	}
}

// The built-in AI chat gets the browser tools through an in-process MCP
// session (no HTTP listener / token needed) — this is the "open a browser,
// then just talk to the AI" path.
func TestBuiltinBrowserToolsRegisteredForAI(t *testing.T) {
	dir := t.TempDir()
	// Windows locks open files: close the app log before TempDir removal.
	t.Cleanup(log.Close)
	a := &App{dataDir: dir, sessionManager: session.NewSessionManager(), localStateStore: store.NewLocalStateStore(dir)}
	if err := a.registerBuiltinBrowserTools(); err != nil {
		t.Fatalf("register builtin tools: %v", err)
	}
	tools, err := a.ListMCPTools()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, tool := range tools {
		found[tool.QualifiedName] = true
	}
	for _, name := range []string{
		"mcp__timdft__list_sessions",
		"mcp__timdft__browser_open",
		"mcp__timdft__browser_snapshot",
		"mcp__timdft__browser_click",
		"mcp__timdft__browser_fill",
		"mcp__timdft__browser_press",
		"mcp__timdft__browser_screenshot",
	} {
		if !found[name] {
			t.Errorf("builtin AI tool %s missing (got %v)", name, found)
		}
	}
	for _, name := range []string{"mcp__timdft__wireshark_status", "mcp__timdft__wireshark_capture_guide"} {
		if found[name] {
			t.Errorf("native Wireshark tool still present on main in-process server: %s", name)
		}
	}
	// The in-process conn survives a config reload of external MCP clients.
	mgr := a.ensureMCPClient()
	// Reload may spawn stdio helpers (wireshark-mcp) out of dataDir; shut them
	// down before TempDir removal or Windows refuses to unlink the locked exe.
	t.Cleanup(mgr.CloseAll)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	mgr.Reload(ctx)
	if got := mgr.ListTools(); len(got) == 0 {
		t.Fatal("internal browser tools lost after external client Reload")
	}
	// list_sessions flows through the same client call path the AI uses.
	out, err := a.CallMCPTool("mcp__timdft__list_sessions", map[string]any{})
	if err != nil {
		t.Fatalf("call list_sessions: %v", err)
	}
	if !strings.Contains(out, "sessions") {
		t.Fatalf("list_sessions output = %q", out)
	}
}

func TestMCPBackgroundConnectStartsWithoutTerminalView(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	// The app log resolves under this test's HOME and is kept open by the
	// logger; close it before TempDir removal (Windows locks open files).
	t.Cleanup(log.Close)
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	server := &ssh.ServerConfig{NoClientAuth: true}
	server.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		raw, err := ln.Accept()
		if err != nil {
			return
		}
		defer raw.Close()
		conn, channels, requests, err := ssh.NewServerConn(raw, server)
		if err != nil {
			return
		}
		defer conn.Close()
		go ssh.DiscardRequests(requests)
		for ch := range channels {
			go func() {
				c, requests, err := ch.Accept()
				if err != nil {
					return
				}
				defer c.Close()
				for req := range requests {
					_ = req.Reply(true, nil)
					if req.Type == "exec" {
						_, _ = io.WriteString(c, "fixture output\n")
						_, _ = c.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{0}))
						return
					}
				}
			}()
		}
	}()

	connections, err := store.NewConnectionStore(home)
	if err != nil {
		t.Fatal(err)
	}
	connections.SetPasswordStore(stubPasswordStore{})
	if err := connections.Save(session.ConnectionStoreData{Connections: []session.ConnectionConfig{{
		ID: "fixture", Type: "ssh", Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port,
		User: "test", AuthType: "password", Password: "fixture",
	}}}); err != nil {
		t.Fatal(err)
	}
	a := &App{sessionManager: session.NewSessionManager(), connectionStore: connections, localStateStore: store.NewLocalStateStore(home)}
	// Default exec mode is foreground since v1.5.15; this test exercises the
	// background path explicitly, so pin the setting instead of relying on it.
	if err := a.localStateStore.Save(store.LocalState{MCP: &store.MCPSettings{ExecMode: "background"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.sessionManager.CloseAll)
	id, err := a.mcpConnect("fixture")
	if err != nil {
		t.Fatal(err)
	}
	s, ok := a.sessionManager.Get(id)
	if !ok {
		t.Fatal("background SSH session missing")
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if s.Status() == session.StatusConnected {
			exec, ok := a.mcpSessionExec(id)
			if !ok {
				t.Fatal("background SSH executor missing")
			}
			stdout, _, code, _, err := exec.MCPExec("fixture", 2000, 3000, 1024)
			if err != nil || code != 0 || string(stdout) != "fixture output\n" {
				t.Fatalf("background exec output = %q, code = %d, error = %v", stdout, code, err)
			}
			return
		}
	}
	t.Fatalf("background session did not connect without a terminal view: %s", s.Status())
}

func TestMcpNotifyStrings(t *testing.T) {
	en := mcpNotifyStringsFor("en")
	zh := mcpNotifyStringsFor("zh-CN")
	if en.Title != "TIMDFT · MCP approval request" {
		t.Errorf("en title = %q", en.Title)
	}
	if !strings.Contains(zh.BodyConnect, "请求建立新连接") {
		t.Errorf("zh connect template = %q", zh.BodyConnect)
	}
	if want := fmt.Sprintf(zh.BodyConnect, "cc"); mcpNotifyBody(zh, "cc", "") != want {
		t.Errorf("zh connect body = %q, want %q", mcpNotifyBody(zh, "cc", ""), want)
	}
	if got := mcpNotifyBody(en, "cc", "ls -la"); got != "cc: ls -la" {
		t.Errorf("short command preview = %q", got)
	}
	long := string(make([]byte, 100))
	if got := mcpNotifyBody(en, "cc", long); !strings.HasSuffix(got, "…") {
		t.Errorf("long command should end with ellipsis, got %q", got)
	}
	if mcpNotifyStringsFor("xx-unknown") != mcpNotifyLabels["en"] {
		t.Errorf("unknown language must fall back to English")
	}
}

// ── MCP file transfer waiters (see app_mcp.go) ──────────────────────────

func newMcpTransferTestApp() *App {
	return &App{
		mcpTransferWaiters: make(map[string]chan mcpTransferOutcome),
	}
}

func TestMcpRunTransferSuccess(t *testing.T) {
	a := newMcpTransferTestApp()
	go func() {
		time.Sleep(20 * time.Millisecond)
		a.mcpDispatchTransferEvent(map[string]any{"taskId": "t1", "event": "complete", "status": "done"})
	}()
	if err := a.mcpRunTransfer(func() (string, error) { return "t1", nil }, 2*time.Second); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
}

func TestMcpRunTransferErrorCarriesMessage(t *testing.T) {
	a := newMcpTransferTestApp()
	go func() {
		time.Sleep(20 * time.Millisecond)
		a.mcpDispatchTransferEvent(map[string]any{"taskId": "t2", "event": "complete", "status": "error", "error": "permission denied"})
	}()
	err := a.mcpRunTransfer(func() (string, error) { return "t2", nil }, 2*time.Second)
	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("expected error carrying event message, got %v", err)
	}
}

// The completion event may fire between start() returning and the waiter
// registering — the run-transfer mutex must make dispatch wait for the
// registration instead of dropping the event. Simulated deterministically:
// the worker goroutine dispatches (and blocks on the held mutex) while
// start() is still running.
func TestMcpRunTransferCompletionDuringStart(t *testing.T) {
	a := newMcpTransferTestApp()
	err := a.mcpRunTransfer(func() (string, error) {
		go a.mcpDispatchTransferEvent(map[string]any{"taskId": "t3", "event": "complete", "status": "done"})
		time.Sleep(50 * time.Millisecond) // let the dispatch block on the mutex
		return "t3", nil
	}, 2*time.Second)
	if err != nil {
		t.Fatalf("expected success despite completion during start, got %v", err)
	}
}

func TestMcpRunTransferStartError(t *testing.T) {
	a := newMcpTransferTestApp()
	err := a.mcpRunTransfer(func() (string, error) { return "", fmt.Errorf("start failed") }, 2*time.Second)
	if err == nil || err.Error() != "start failed" {
		t.Fatalf("expected start error passthrough, got %v", err)
	}
}

func TestMcpRunTransferTimeout(t *testing.T) {
	a := newMcpTransferTestApp()
	err := a.mcpRunTransfer(func() (string, error) { return "t4", nil }, 30*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "did not finish") {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

// Non-complete events must not resolve a waiter.
func TestMcpDispatchIgnoresProgressEvents(t *testing.T) {
	a := newMcpTransferTestApp()
	a.mcpDispatchTransferEvent(map[string]any{"taskId": "t5", "event": "start", "status": "done"})
	if len(a.mcpTransferWaiters) != 0 {
		t.Fatalf("waiter map should stay empty without registered waiters, got %d", len(a.mcpTransferWaiters))
	}
}

// Sequential AI-style long commands against a real narrow ConPTY PowerShell —
// the flow that garbled returns: every paste's echo repaints over the previous
// command's leftovers, and each job renders through a fresh emulator fed by
// the shared tap. Reproduces the merged-fragment / missing-output returns the
// built-in panel produced when the emulator grid did not match the PTY size.
func TestForegroundSequentialLongCommands(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("requires Windows ConPTY")
	}
	if os.Getenv("TIMDFT_TEST_PTY") != "1" {
		t.Skip("set TIMDFT_TEST_PTY=1 to test real local terminals")
	}
	s := session.NewLocalSession("test-seq")
	// Narrow docked-panel geometry, set before Connect so the ConPTY itself
	// starts at 54x30.
	s.SetPendingSize(54, 30)
	if err := s.Connect(session.ConnectionConfig{ShellPath: "powershell.exe"}); err != nil {
		t.Fatal(err)
	}
	defer s.Disconnect()
	var rawMu sync.Mutex
	var raw []byte
	// No DSR injection here: ConPTY answers cursor-position probes itself and
	// a synthetic reply only corrupts PSReadLine's renderer.
	off := s.AddDataTap(func(data []byte) {
		rawMu.Lock()
		raw = append(raw, data...)
		rawMu.Unlock()
	})
	defer off()
	pty := ptyAdapter{s: s, taps: s}
	r := mcp.NewRegistry()

	marker := func(i, k int) string { return fmt.Sprintf("SEQ%d-MARKER-%d-ok", i, k) }
	commands := []string{
		fmt.Sprintf("$n=0; Write-Output '%s'; Get-Volume | Where-Object { $_.DriveLetter } | Sort-Object DriveLetter | Format-Table DriveLetter, FileSystemLabel, FileSystem, @{N='Size(GB)';E={[math]::Round($_.Size/1GB,2)}}, @{N='Free(GB)';E={[math]::Round($_.SizeRemaining/1GB,2)}} -AutoSize; Write-Output '%s'; Write-Output '%s'", marker(0, 0), marker(0, 1), marker(0, 2)),
		fmt.Sprintf("Get-Volume | Where-Object { $_.DriveLetter } | ForEach-Object { '{0}: [{1}] NTFS  Total {2} GB | Free {3} GB | Used {4} %%' -f $_.DriveLetter, $_.FileSystemLabel, [math]::Round($_.Size/1GB,2), [math]::Round($_.SizeRemaining/1GB,2), [math]::Round(($_.Size-$_.SizeRemaining)/$_.Size*100,1) }; Write-Output '%s'; Write-Output '%s'", marker(1, 0), marker(1, 1)),
		fmt.Sprintf("Get-PSDrive -PSProvider FileSystem | ForEach-Object { Write-Output (\"{0}: Total={1}GB Free={2}GB\" -f $_.Name, [math]::Round($_.Used/1GB + $_.Free/1GB,1), [math]::Round($_.Free/1GB,1)) }; Write-Output '%s'; Write-Output '%s'", marker(2, 0), marker(2, 1)),
		fmt.Sprintf("Get-PSDrive C | Select-Object Name, Used, Free | Format-List; Write-Output '%s'; Write-Output '%s'; Write-Output '%s'", marker(3, 0), marker(3, 1), marker(3, 2)),
	}

	for i, cmdText := range commands {
		cols, rows := sessionScreenSize(s)
		job, err := r.StartWithScreen(pty, s.ID(), cmdText, newlineFor(s), 15*time.Second, 0, cols, rows)
		if err != nil {
			t.Fatalf("command %d: %v", i, err)
		}
		deadline := time.Now().Add(20 * time.Second)
		var out []byte
		var jerr error
		for {
			var state string
			out, _, _, state, jerr = job.Snapshot()
			if state != mcp.StateRunning {
				t.Logf("command %d finished: state=%s err=%v outLen=%d", i, state, jerr, len(out))
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("command %d: completion not received, output=%q", i, out)
			}
			time.Sleep(50 * time.Millisecond)
		}
		for k := 0; k < 3; k++ {
			if k == 2 && len(commands[i]) < 400 {
				continue // commands 1 and 2 emit two markers only
			}
			want := marker(i, k)
			found := false
			for _, line := range strings.Split(string(out), "\n") {
				if strings.TrimSpace(line) == want {
					found = true
					break
				}
			}
			if !found {
				rawMu.Lock()
				t.Logf("raw len=%d tail=%q", len(raw), string(raw[max(0, len(raw)-1500):]))
				rawMu.Unlock()
				t.Fatalf("command %d: marker %q not intact in output (len=%d):\n%q", i, want, len(out), out)
			}
		}
		r.Interrupt(job.ID)
	}
}

// Opt in because this starts a real ConPTY shell. This checks the exact path
// used by the built-in assistant, including terminal control-sequence handling.
func TestForegroundCompletionOnRealWindowsTerminal(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("requires Windows ConPTY")
	}
	if os.Getenv("TIMDFT_TEST_PTY") != "1" {
		t.Skip("set TIMDFT_TEST_PTY=1 to test real local terminals")
	}
	for _, tc := range []struct{ name, path, command, check string }{
		{"git-bash", `C:\Program Files\Git\bin\bash.exe`, `__ut_keep=kept; printf 'first\n'; sleep 1.1; printf 'last\n'; (exit 7)`, `printf '%s\n' "$__ut_keep"`},
		{
			// Realistic AI payloads: long enough that the wrapped echo spans
			// several screen rows and the SECOND paste repaints over the
			// first command's leftovers — the layout that garbled output.
			"powershell", "powershell.exe",
			`$__ut_keep='kept'; Write-Output 'first'; Start-Sleep -Milliseconds 1100; Get-Volume | Where-Object { $_.DriveLetter } | Sort-Object DriveLetter | Format-Table DriveLetter, FileSystemLabel, FileSystem, @{N='Size(GB)';E={[math]::Round($_.Size/1GB,2)}}, @{N='Free(GB)';E={[math]::Round($_.SizeRemaining/1GB,2)}} -AutoSize; Write-Output 'last'; cmd /c exit 7`,
			`Write-Output ('padding-padding-padding-padding-padding-padding-padding-padding-padding-padding-padding-padding-padding-padding-padding'); Write-Output $__ut_keep`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := session.NewLocalSession("test-" + tc.name)
			// A narrow terminal is the garbling reproduction: ConPTY echoes
			// rely on auto-wrap at the real width, so an emulator grid wider
			// than the PTY lays the stream out on different rows and the AI
			// receives merged fragments. Size is set before Connect so the
			// ConPTY itself starts narrow, like a real docked panel.
			s.SetPendingSize(54, 30)
			if err := s.Connect(session.ConnectionConfig{ShellPath: tc.path}); err != nil {
				t.Fatal(err)
			}
			defer s.Disconnect()
			var rawMu sync.Mutex
			var raw strings.Builder
			// A headless test has no xterm.js to answer cursor-position probes.
			off := s.AddDataTap(func(data []byte) {
				rawMu.Lock()
				raw.Write(data)
				rawMu.Unlock()
				if strings.Contains(string(data), "\x1b[6n") {
					_ = s.Write([]byte("\x1b[1;1R"))
				}
			})
			defer off()
			pty := ptyAdapter{s: s, taps: s}
			r := mcp.NewRegistry()
			started := time.Now()
			sCols, sRows := sessionScreenSize(s)
			job, err := r.StartWithScreen(pty, s.ID(), tc.command, newlineFor(s), 8*time.Second, 0, sCols, sRows)
			if err != nil {
				t.Fatal(err)
			}
			wait := func(job *mcp.Job, wanted int, text string) {
				t.Helper()
				defer r.Interrupt(job.ID)
				deadline := time.Now().Add(10 * time.Second)
				for time.Now().Before(deadline) {
					out, _, code, state, err := job.Snapshot()
					if state != mcp.StateRunning {
						found := false
						for _, line := range strings.Split(string(out), "\n") {
							found = found || strings.TrimSpace(line) == text
						}
						if state != mcp.StateExited || code != wanted || !found {
							rawMu.Lock()
							rawText := raw.String()
							if len(rawText) > 2000 {
								rawText = rawText[len(rawText)-2000:]
							}
							t.Logf("raw tail=%q", rawText)
							rawMu.Unlock()
							t.Fatalf("state=%s code=%d err=%v output=%q", state, code, err, out)
						}
						return
					}
					time.Sleep(20 * time.Millisecond)
				}
				t.Fatal("completion not received")
			}
			wait(job, 7, "last")
			if time.Since(started) < time.Second {
				t.Fatal("returned during command pause")
			}
			// Dot/eval must preserve variables in the user's current shell.
			nCols, nRows := sessionScreenSize(s)
			next, err := r.StartWithScreen(pty, s.ID(), tc.check, newlineFor(s), 8*time.Second, 0, nCols, nRows)
			if err != nil {
				t.Fatal(err)
			}
			wait(next, 0, "kept")
		})
	}
}

// ── Live-shell probes for the foreground job emission pipeline ───────────
// Opt-in diagnostics that print the AI-visible stdout of real sessions.
// They skip unless TIMDFT_TEST_PTY=1 (plus TIMDFT_SSH_HOST/TIMDFT_SSH_USER
// for the SSH one) so CI never opens real terminals.

// Dumps the AI-visible stdout of sequential local-shell jobs; mirrors the
// app's flow (capture emulator attached before Connect provides the
// prompt-line seed). Shell selectable via TIMDFT_PROBE_SHELL.
func TestProbeDumpFirstLine(t *testing.T) {
	if runtime.GOOS != "windows" || os.Getenv("TIMDFT_TEST_PTY") != "1" {
		t.Skip("set TIMDFT_TEST_PTY=1 to probe real local terminals")
	}
	s := session.NewLocalSession("probe")
	s.SetPendingSize(120, 30)
	// Capture emulator attached BEFORE Connect, like the app does, so it sees
	// the shell banner + prompt.
	cols0, rows0 := sessionScreenSize(s)
	capScreen := mcp.NewScreen(cols0, rows0)
	s.AddDataTap(func(b []byte) {
		capScreen.Feed(b)
	})
	shell := "powershell.exe"
	if v := os.Getenv("TIMDFT_PROBE_SHELL"); v != "" {
		shell = v
	}
	if err := s.Connect(session.ConnectionConfig{ShellPath: shell}); err != nil {
		t.Skipf("conpty unavailable: %v", err)
	}
	defer s.Disconnect()
	time.Sleep(2 * time.Second) // let the prompt settle

	// Replicate the app's panel-open sequence: snapshot the prompt row from
	// the old capture, replace the capture, then resize the PTY. The fresh
	// capture must recover the prompt line from ConPTY's post-resize repaint.
	carried := capScreen.PromptSeed()
	capScreen = mcp.NewScreen(54, 30)
	if err := s.Resize(54, 30); err != nil {
		t.Fatalf("resize: %v", err)
	}
	s.SetPendingSize(54, 30)
	time.Sleep(1 * time.Second)
	seed := capScreen.PromptSeed()
	t.Logf("carried=%q post-resize seed=%q", carried.Line, seed.Line)

	pty := ptyAdapter{s: s, taps: s}
	r := mcp.NewRegistry()
	cols, rows := sessionScreenSize(s)
	cmds := []string{
		`Write-Output 'first-cmd-marker'; Get-PSDrive C | Select-Object Name | Format-List`,
		`Write-Output 'second-cmd-marker'; Get-PSDrive C | Select-Object Used | Format-List`,
	}
	for i, cmd := range cmds {
		useSeed := seed
		if useSeed.Line == "" {
			useSeed = carried
			useSeed.Y = 0
		}
		job, err := r.StartWithScreen(pty, s.ID(), cmd, newlineFor(s), 10*time.Second, 0, cols, rows, useSeed)
		if err != nil {
			t.Fatal(err)
		}
		var stdout []byte
		waitJob(t, job, 10*time.Second, &stdout)
		fmt.Printf("===== CMD %d EMITTED STDOUT BEGIN =====\n%s===== CMD %d EMITTED STDOUT END =====\n", i, string(stdout), i)
		r.Interrupt(job.ID)
		time.Sleep(500 * time.Millisecond)
	}
}

// Real SSH session + job engine over the AI panel's long-Chinese-command
// flow: connect wide, fill the screen so the prompt sits at the bottom row,
// then resize to the docked-panel size before running the jobs. Requires a
// reachable host via TIMDFT_SSH_HOST / TIMDFT_SSH_USER.
func TestProbeSSHJobOutput(t *testing.T) {
	if os.Getenv("TIMDFT_TEST_PTY") != "1" {
		t.Skip("set TIMDFT_TEST_PTY=1 to probe real SSH sessions")
	}
	host, user := os.Getenv("TIMDFT_SSH_HOST"), os.Getenv("TIMDFT_SSH_USER")
	if host == "" || user == "" {
		t.Skip("set TIMDFT_SSH_HOST and TIMDFT_SSH_USER")
	}
	keyPath := filepath.Join(os.Getenv("USERPROFILE"), ".ssh", "uterm_debug", "id_ed25519")
	key, err := os.ReadFile(keyPath)
	if err != nil {
		t.Skipf("debug key not available: %v", err)
	}
	s := session.NewSSHSession("probe-ssh")
	cfg := session.ConnectionConfig{
		ID:         "probe-ssh",
		Type:       "ssh",
		Host:       host,
		Port:       22,
		User:       user,
		AuthType:   "keyText",
		KeyContent: string(key),
	}
	s.SetPendingSize(120, 30)
	// Capture emulator before Connect, mirroring the app; provides the
	// prompt-line seed for each job.
	capCols, capRows := sessionScreenSize(s)
	capScreen := mcp.NewScreen(capCols, capRows)
	s.AddDataTap(func(b []byte) {
		capScreen.Feed(b)
	})
	if err := s.Connect(cfg); err != nil {
		t.Skipf("ssh connect failed: %v", err)
	}
	defer s.Disconnect()
	time.Sleep(1 * time.Second)

	// Fill the screen so the prompt sits at the bottom row, like a used session.
	r0 := mcp.NewRegistry()
	j0, err := r0.StartWithScreen(ptyAdapter{s: s, taps: s}, s.ID(), `seq 1 40; echo filler-done`, newlineFor(s), 10*time.Second, 0, 120, 30)
	if err == nil {
		time.Sleep(2 * time.Second)
		r0.Interrupt(j0.ID)
	}
	time.Sleep(500 * time.Millisecond)

	// The AI panel docks: replicate the app's SessionResize — snapshot the
	// prompt row from the old capture, replace the capture, then resize.
	// SSH never repaints after a resize, so the fresh capture stays blank and
	// the job falls back to the carried seed.
	carried := capScreen.PromptSeed()
	capScreen = mcp.NewScreen(54, 30)
	if err := s.Resize(54, 30); err != nil {
		t.Fatalf("resize: %v", err)
	}
	s.SetPendingSize(54, 30)
	time.Sleep(1 * time.Second)
	seed := capScreen.PromptSeed()
	t.Logf("carried=%q post-resize seed=%q", carried.Line, seed.Line)

	pty := ptyAdapter{s: s, taps: s}
	r := mcp.NewRegistry()
	cols, rows := sessionScreenSize(s)
	cmds := []string{
		`echo "=== 磁盘 ==="; lsblk -d -o NAME,SIZE,MODEL,ROTA 2>/dev/null; echo; df -hT | grep -v tmpfs; echo; echo "=== PCI 设备 ==="; lspci 2>/dev/null | head -15; echo; echo "=== 虚拟化标识 ==="; systemd-detect-virt 2>/dev/null || (dmidecode -t system 2>/dev/null | grep -E "Manufacturer|Product"); echo; echo "=== 网卡 ==="; ip -br addr 2>/dev/null | head -5`,
		`echo "second-cmd-$(date +%s)"; uname -a; uptime`,
	}
	for i, cmd := range cmds {
		useSeed := seed
		if useSeed.Line == "" {
			useSeed = carried
			useSeed.Y = 0
		}
		job, err := r.StartWithScreen(pty, s.ID(), cmd, newlineFor(s), 15*time.Second, 0, cols, rows, useSeed)
		if err != nil {
			t.Fatal(err)
		}
		var stdout []byte
		waitJob(t, job, 15*time.Second, &stdout)
		fmt.Printf("===== SSH CMD %d EMITTED STDOUT BEGIN =====\n%s===== SSH CMD %d EMITTED STDOUT END =====\n", i, string(stdout), i)
		r.Interrupt(job.ID)
		time.Sleep(500 * time.Millisecond)
	}
}

// waitJob blocks until the job leaves the running state or the deadline
// passes, and captures the final stdout into out when non-nil.
func waitJob(t *testing.T, job *mcp.Job, timeout time.Duration, out *[]byte) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var stdout []byte
	for {
		var state string
		stdout, _, _, state, _ = job.Snapshot()
		if state != mcp.StateRunning || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if out != nil {
		*out = stdout
	}
}

// ptyAdapter must forward the session's ExecFilterEncoding hint: the registry
// probes the adapter, not the session, and a dropped method silently disables
// the MSYS bash output filter (all jobs fall back to the plain wrapper).
type execFilterStub struct {
	session.Session
	filter string
}

func (s execFilterStub) ExecFilterEncoding() string { return s.filter }

func TestPtyAdapterForwardsExecFilterEncoding(t *testing.T) {
	p := ptyAdapter{s: execFilterStub{filter: "cp936"}}
	if got := p.ExecFilterEncoding(); got != "cp936" {
		t.Fatalf("adapter dropped the filter hint: %q", got)
	}
	if got := (ptyAdapter{s: execFilterStub{}}).ExecFilterEncoding(); got != "" {
		t.Fatalf("session without hint reported %q", got)
	}
}

type foregroundInterruptSession struct {
	*session.SSHSession
	writes   []string
	writeErr error
}

func (s *foregroundInterruptSession) Status() session.SessionStatus { return session.StatusConnected }
func (s *foregroundInterruptSession) Write(data []byte) error {
	s.writes = append(s.writes, string(data))
	return s.writeErr
}

func TestSendKeyInterruptReleasesForegroundLock(t *testing.T) {
	for _, tc := range []struct {
		name, text, control string
		writeFails          bool
	}{
		{name: "ctrl-c", control: "ctrl_c"},
		{name: "failed-ctrl-c", control: "ctrl_c", writeFails: true},
		{name: "ctrl-d", control: "ctrl_d"},
		{name: "enter", control: "enter"},
		{name: "text", text: "yes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &foregroundInterruptSession{SSHSession: session.NewSSHSession("network-cli")}
			a := &App{sessionManager: session.NewSessionManager()}
			a.sessionManager.Add(s)
			t.Cleanup(func() { a.removeCapture(s.ID()) })
			// The unknown shell has no completion marker. Wait for its execution
			// to time out before touching the session.
			id, err := a.StartForeground(s.ID(), "get system status", 1)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = a.InterruptForeground(id, "SIGINT") })
			job, _ := a.jobRegistry().Lookup(id)
			deadline := time.Now().Add(time.Second)
			for {
				_, _, _, state, _ := job.Snapshot()
				if state == mcp.StateTimeout {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("job did not time out")
				}
				time.Sleep(5 * time.Millisecond)
			}
			if tc.writeFails {
				s.writeErr = errors.New("session write failed")
			}
			err = a.SendKey(s.ID(), tc.text, tc.control, true)
			if err != s.writeErr {
				t.Fatalf("write error = %v, want %v", err, s.writeErr)
			}
			if tc.control == "ctrl_c" && s.writes[len(s.writes)-1] != "\x03" {
				t.Fatalf("Ctrl+C not sent: %q", s.writes)
			}
			s.writeErr = nil

			// Ctrl+C finishes the job immediately — even when the write fails —
			// so a wedged PTY can never hold the execution lock. Other keys leave
			// the job in place; the next command then supersedes it.
			if tc.control == "ctrl_c" {
				if _, _, _, st, jerr := job.Snapshot(); st != mcp.StateKilled || jerr != mcp.ErrInterrupted {
					t.Fatalf("job state=%q err=%v, want killed/%v", st, jerr, mcp.ErrInterrupted)
				}
			}
			next, err := a.StartForeground(s.ID(), "get system status", 1000)
			if err != nil {
				t.Fatalf("next command blocked: %v", err)
			}
			t.Cleanup(func() { _ = a.InterruptForeground(next, "SIGINT") })
			if tc.control != "ctrl_c" {
				if _, _, _, st, jerr := job.Snapshot(); st != mcp.StateKilled || jerr != mcp.ErrSuperseded {
					t.Fatalf("old job state=%q err=%v, want killed by takeover", st, jerr)
				}
			}
		})
	}
}

// TestSessionScreenSizeIgnoresUIOnlyConsoleSize guards the fix for the phantom
// configuration diff: a serial/raw-TCP console stores a pending size purely for
// UI consistency (Resize is a no-op, nothing is negotiated on the wire), so that
// size must never become the capture grid width. PTY sessions are the opposite
// case and must keep following the live pane.
func TestSessionScreenSizeIgnoresUIOnlyConsoleSize(t *testing.T) {
	serial := session.NewSerialSession("console")
	serial.SetPendingSize(44, 20)
	if c, r := sessionScreenSize(serial); c != screenCols || r != screenRows {
		t.Fatalf("serial grid = %dx%d, want the %dx%d fallback: a UI-only pane width must not wrap device output",
			c, r, screenCols, screenRows)
	}

	raw := session.NewTCPSession("raw")
	raw.SetPendingSize(44, 20)
	if c, r := sessionScreenSize(raw); c != screenCols || r != screenRows {
		t.Fatalf("raw TCP grid = %dx%d, want the %dx%d fallback", c, r, screenCols, screenRows)
	}

	// SSH negotiates a real PTY width; widening the grid here would misplace
	// remote repaints (see the screenCols comment).
	ssh := session.NewSSHSession("pty")
	ssh.SetPendingSize(54, 30)
	if c, r := sessionScreenSize(ssh); c != 54 || r != 30 {
		t.Fatalf("ssh grid = %dx%d, want the live PTY size 54x30", c, r)
	}
}

// TestSerialCaptureKeepsLongConfigLinesIntact reproduces the field failure at
// the emulator level (MSR1000 console, 2026-12-04): one 60-column Comware line
// captured through a 44-column pane grid splits into two rows, which made
// timdft_config_diff report phantom added/removed sections against an unwrapped
// baseline. Through the grid sessionScreenSize picks for a serial console the
// line must survive intact.
func TestSerialCaptureKeepsLongConfigLinesIntact(t *testing.T) {
	const line = " address range 240E:699:C501:C00::100 240E:699:C501:C00::1FF"
	const paneCols = 44
	if len(line) <= paneCols {
		t.Fatalf("fixture must exceed the narrow pane width: %d <= %d", len(line), paneCols)
	}

	narrow := mcp.NewScreen(paneCols, 20)
	narrow.Feed([]byte(line + "\r\n"))
	if parts := strings.Split(narrow.Text(), "\n"); len(parts) != 2 {
		t.Fatalf("44-column grid produced %d rows (%q), want the 2-row wrap that caused the bug", len(parts), parts)
	}

	s := session.NewSerialSession("console")
	s.SetPendingSize(paneCols, 20)
	cols, rows := sessionScreenSize(s)
	wide := mcp.NewScreen(cols, rows)
	wide.Feed([]byte(line + "\r\n"))
	if got := wide.Text(); got != line {
		t.Fatalf("serial capture = %q, want the single intact line %q", got, line)
	}
}

// Huawei commit-mode prompt "[*HUAWEI]" must normalize to the same device
// identity as user-view "<HUAWEI>": without stripping "*", the same device
// gets a second identity and its backups drift apart.
func TestVendorHostnameStripsCommitMarker(t *testing.T) {
	cases := map[string]string{
		"<H3C>":                      "H3C",
		"[H3C]":                      "H3C",
		"[H3C-GigabitEthernet0/0/1]": "H3C",
		"[~H3C]":                     "H3C",
		"[*HUAWEI]":                  "HUAWEI",
		"[HUAWEI-bgp]":               "HUAWEI-bgp", // non-interface view keeps full name (pre-existing)
		"R1#":                        "R1",
		"<FZ-FW>":                    "FZ-FW",
		"[*FZ-FW]":                   "FZ-FW",
		// prompt + echoed command on the same screen line
		"<H3C>display clock":                   "H3C",
		"[H3C]display clock":                   "H3C",
		"[H3C-GigabitEthernet0/0/1]display ip": "H3C",
	}
	for prompt, want := range cases {
		if got := vendorHostname(prompt); got != want {
			t.Errorf("vendorHostname(%q) = %q, want %q", prompt, got, want)
		}
	}
}

// F50: a resize recreates the capture emulator blank (SessionResize keeps only
// the prompt row in carriedSeed). A freshly connected SSH/telnet session must
// still resolve its device name, otherwise its change takes a session-scoped
// interlock key and another channel's device:<name> lock no longer blocks it.
func TestMcpDeviceNameFallsBackToCarriedSeedAfterResize(t *testing.T) {
	s := session.NewSSHSession("netdev")
	a := &App{sessionManager: session.NewSessionManager()}
	a.sessionManager.Add(s)
	t.Cleanup(func() { a.removeCapture(s.ID()) })

	cap := a.sessionCaptureFor(s)
	cap.mu.Lock()
	cap.carriedSeed = mcp.ScreenSeed{Line: "<H3C>"}
	cap.mu.Unlock()

	if got := a.mcpDeviceName(s.ID()); got != "H3C" {
		t.Fatalf("mcpDeviceName after resize = %q, want H3C from carriedSeed", got)
	}
}

// MCP connect on a browser connection asks the UI to open the embedded browser
// tab and blocks until McpBrowserOpened delivers the embedded session id (F52).
func TestMcpBrowserOpenedDeliversSessionID(t *testing.T) {
	a := &App{}
	ch := make(chan string, 1)
	mcpBrowserOpenWaiters.Lock()
	mcpBrowserOpenWaiters.m["req-1"] = ch
	mcpBrowserOpenWaiters.Unlock()
	t.Cleanup(func() {
		mcpBrowserOpenWaiters.Lock()
		delete(mcpBrowserOpenWaiters.m, "req-1")
		mcpBrowserOpenWaiters.Unlock()
	})
	a.McpBrowserOpened("req-1", "embedded-abc")
	select {
	case got := <-ch:
		if got != "embedded-abc" {
			t.Fatalf("delivered session id = %q, want embedded-abc", got)
		}
	default:
		t.Fatal("McpBrowserOpened did not deliver the session id")
	}
	a.McpBrowserOpened("unknown-request", "x") // unknown request ids are a no-op
}
