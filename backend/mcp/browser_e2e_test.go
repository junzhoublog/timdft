package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junzhoublog/timdft/backend/session"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// mockDevicePage is a minimal network-device web UI: login form, then a
// config form with a state-changing Save button. The login is remembered in
// localStorage so a reconnect on the same profile lands on the config page.
const mockDevicePage = `<!doctype html>
<html><head><meta charset="utf-8"><title>设备登录</title></head>
<body>
  <div id="login">
    <input id="user" name="username" placeholder="用户名">
    <input id="pass" type="password" name="password" placeholder="密码">
    <button id="loginBtn" onclick="doLogin()">登录</button>
  </div>
  <div id="cfg" style="display:none">
    <h1>设备配置</h1>
    <input id="hostname" name="hostname" value="old-name">
    <select id="mode" name="mode"><option value="a">A</option><option value="b">B</option></select>
    <button id="saveBtn" onclick="doSave()">保存</button>
    <button id="mdBtn" onmousedown="onDown()" onclick="onUp()">鼠标测试</button>
    <pre>参考命令: interface Vlan-interface1</pre>
    <div id="result"></div>
  </div>
  <script>
    function showCfg() {
      document.getElementById('login').style.display = 'none';
      document.getElementById('cfg').style.display = 'block';
      document.title = '设备配置';
    }
    function doLogin() {
      if (document.getElementById('user').value === 'admin' && document.getElementById('pass').value === 'secret') {
        localStorage.setItem('timdft_logged', 'admin');
        window.__logged = 'admin';
        showCfg();
      } else {
        document.getElementById('result').textContent = '登录失败';
      }
    }
    (function () { if (localStorage.getItem('timdft_logged')) { window.__logged = 'admin'; showCfg(); } })();
    function onDown() { document.getElementById('result').textContent = 'down'; }
    function onUp() { document.getElementById('result').textContent += '+click'; }
    function doSave() {
      document.getElementById('result').textContent =
        '已保存:' + document.getElementById('hostname').value + ':' + window.__logged + ':' + document.getElementById('mode').value;
      document.title = '已保存';
    }
  </script>
</body></html>`

// TestBrowserMCPEndToEnd covers the whole "open a browser, then let the agent
// configure the device" flow with a REAL browser window: launched with no
// start URL (about:blank — the user would type the address), the agent does
// browser_open to a self-signed HTTPS device page, signs in with the injected
// credentials, clicks/fills, and the login persists across reconnects.
func TestBrowserMCPEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("launches a real browser window")
	}

	page := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(mockDevicePage))
	}))
	defer page.Close()

	sessionID := fmt.Sprintf("mcp-browser-e2e-%d", time.Now().UnixNano())
	profileDir := browserProfileDirForTest(sessionID)
	t.Cleanup(func() { _ = os.RemoveAll(profileDir) })

	// No Host: the browser opens with an empty address bar; the agent (or the
	// user) navigates to the device afterwards.
	cfg := session.ConnectionConfig{ID: sessionID, Name: "设备 Web 配置", User: "admin", Password: "secret"}
	var curMu sync.Mutex
	cur := session.NewBrowserSession(sessionID)
	if err := cur.Connect(cfg); err != nil {
		t.Skipf("no browser available on this machine: %v", err)
	}
	t.Cleanup(func() {
		curMu.Lock()
		b := cur
		curMu.Unlock()
		_ = b.Disconnect()
	})
	current := func() *session.BrowserSession {
		curMu.Lock()
		defer curMu.Unlock()
		return cur
	}
	waitForCDP(t, current())

	var mu sync.Mutex
	var approvals []ApprovalRequest
	deny := false
	env := Env{
		Sessions: func(id string) (SSHExecutor, bool) {
			if id == "ssh-1" {
				return fakeExecutor{}, true
			}
			return nil, false
		},
		Commands: func(string) (string, SSHExecutor, bool) { return "", nil, false },
		BrowserPort: func(sid string) (int, error) {
			if sid != sessionID {
				return 0, fmt.Errorf("session %s is not a browser session", sid)
			}
			if p := current().CDPPort(); p > 0 {
				return p, nil
			}
			return 0, fmt.Errorf("browser debugging endpoint not ready")
		},
		ListSessions: func() []SessionSummary {
			b := current()
			return []SessionSummary{{ID: sessionID, Type: "browser", Title: "设备 Web 配置", Status: string(b.Status()), CDPPort: b.CDPPort()}}
		},
		ListConnections: func() []ConnectionSummary {
			return []ConnectionSummary{{ID: sessionID, Name: "核心交换机 Web", Type: "browser"}}
		},
		Approve: func(req ApprovalRequest) error {
			mu.Lock()
			approvals = append(approvals, req)
			denyThis := deny
			mu.Unlock()
			if denyThis {
				return fmt.Errorf("denied by test")
			}
			return nil
		},
		Policy: func() Policy { return PolicyConfirmWrite },
		Audit:  func(AuditEntry) {},
	}
	srv := NewServer(env)
	token, hash := GenerateToken()
	srv.SetTokens(map[string]TokenInfo{hash: {Name: "e2e-agent"}})
	grantRulesReceipt(srv, "e2e-agent")
	if err := srv.Start(0, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	client := sdk.NewClient(&sdk.Implementation{Name: "e2e-agent", Version: "1.0"}, nil)
	transport := &sdk.StreamableClientTransport{Endpoint: "http://127.0.0.1:" + fmt.Sprint(srv.Port()) + "/mcp"}
	transport.HTTPClient = &http.Client{Transport: tokenTransport{rt: http.DefaultTransport, token: token}}
	cs, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatalf("mcp connect: %v", err)
	}
	defer cs.Close()

	call := func(name string, args map[string]any) (*sdk.CallToolResult, error) {
		t.Helper()
		return cs.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: args})
	}
	mustOK := func(name string, args map[string]any, out any) *sdk.CallToolResult {
		t.Helper()
		res, err := call(name, args)
		if err != nil {
			t.Fatalf("%s: protocol error: %v", name, err)
		}
		if res.IsError {
			t.Fatalf("%s: tool error: %s", name, toolResultText(res))
		}
		if out != nil {
			raw, _ := json.Marshal(res.StructuredContent)
			if err := json.Unmarshal(raw, out); err != nil {
				t.Fatalf("%s: decode %s: %v", name, raw, err)
			}
		}
		return res
	}
	snap := func() browserSnapshotOut {
		t.Helper()
		var out browserSnapshotOut
		mustOK("browser_snapshot", map[string]any{"session_id": sessionID}, &out)
		return out
	}
	refOf := func(s browserSnapshotOut, pred func(browserElement) bool) string {
		t.Helper()
		for _, e := range s.Elements {
			if pred(e) {
				return e.Ref
			}
		}
		t.Fatalf("no element matched in snapshot: %+v", s.Elements)
		return ""
	}
	approvalCount := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(approvals)
	}

	// 1. Discovery: the browser session is listed with its CDP port.
	var sessionsOut struct {
		Sessions []SessionSummary `json:"sessions"`
	}
	mustOK("list_sessions", nil, &sessionsOut)
	if len(sessionsOut.Sessions) != 1 || sessionsOut.Sessions[0].Type != "browser" || sessionsOut.Sessions[0].CDPPort <= 0 {
		t.Fatalf("list_sessions = %+v", sessionsOut.Sessions)
	}

	// 2. browser_open: the agent navigates the (initially blank) browser to
	// the device web UI.
	mustOK("browser_open", map[string]any{"session_id": sessionID, "url": page.URL}, nil)

	// 3. Credential injection: the saved username/password get filled into
	// the login form; the password value never appears in a snapshot.
	var s0 browserSnapshotOut
	deadline := time.Now().Add(10 * time.Second)
	for {
		s0 = snap()
		userVal := ""
		passVal := ""
		for _, e := range s0.Elements {
			if strings.Contains(e.Name, "secret") || strings.Contains(e.Value, "secret") {
				t.Fatalf("password value leaked in snapshot: %+v", s0.Elements)
			}
			if e.Tag == "input" && e.Type == "text" {
				userVal = e.Value
			}
			if e.Type == "password" {
				passVal = e.Value
			}
		}
		if s0.Title == "设备登录" && userVal == "admin" {
			if passVal != "" {
				t.Fatalf("password value leaked in snapshot: %+v", s0.Elements)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("credentials were not injected: title=%q url=%q text=%q elements=%+v", s0.Title, s0.URL, s0.Text, s0.Elements)
		}
		time.Sleep(250 * time.Millisecond)
	}
	loginRef := refOf(s0, func(e browserElement) bool { return e.Tag == "button" && e.Name == "登录" })

	// 4. Click 登录 with the injected credentials (read-level: no prompt).
	mustOK("browser_click", map[string]any{"session_id": sessionID, "ref": loginRef}, nil)
	s1 := snap()
	if s1.Title != "设备配置" || !strings.Contains(s1.Text, "设备配置") {
		t.Fatalf("login did not succeed: title=%q text=%q", s1.Title, s1.Text)
	}

	// 5. Native mouse click: this button reacts to mousedown; el.click() alone
	// would never produce "down+click".
	mdRef := refOf(s1, func(e browserElement) bool { return e.Tag == "button" && e.Name == "鼠标测试" })
	mustOK("browser_click", map[string]any{"session_id": sessionID, "ref": mdRef}, nil)
	s1 = snap()
	if !strings.Contains(s1.Text, "down+click") {
		t.Fatalf("native mouse click (mousedown) did not fire: %q", s1.Text)
	}

	// 6. Fill the config form (input + select) — still read-level.
	hostRef := refOf(s1, func(e browserElement) bool { return e.Tag == "input" && e.Name == "old-name" })
	modeRef := refOf(s1, func(e browserElement) bool { return e.Tag == "select" })
	saveRef := refOf(s1, func(e browserElement) bool { return e.Tag == "button" && e.Name == "保存" })
	mustOK("browser_fill", map[string]any{"session_id": sessionID, "ref": hostRef, "text": "core-sw-01"}, nil)
	mustOK("browser_fill", map[string]any{"session_id": sessionID, "ref": modeRef, "text": "b"}, nil)
	if got := approvalCount(); got != 0 {
		t.Fatalf("read-level calls prompted for approval: %d", got)
	}

	// 7. Click 保存: write-level → approval required.
	var clickOut browserActionOut
	mustOK("browser_click", map[string]any{"session_id": sessionID, "ref": saveRef}, &clickOut)
	if clickOut.Name != "保存" {
		t.Fatalf("save click name = %q (stale ref collision?)", clickOut.Name)
	}
	if got := approvalCount(); got != 1 {
		t.Fatalf("approvals = %d, want 1 (the Save click)", got)
	}
	mu.Lock()
	saveApproval := approvals[0]
	mu.Unlock()
	if !strings.Contains(saveApproval.Command, "browser_click") || !strings.Contains(saveApproval.Command, "保存") || saveApproval.Client != "e2e-agent" {
		t.Fatalf("approval = %+v", saveApproval)
	}
	s2 := snap()
	if s2.Title != "已保存" || !strings.Contains(s2.Text, "已保存:core-sw-01:admin:b") {
		t.Fatalf("save result missing: title=%q text=%q", s2.Title, s2.Text)
	}

	// 8. Echoed rule: a command copied out of page text needs confirmation
	// even though it grades read-level on its own.
	mustOK("exec_command", map[string]any{"sessionId": "ssh-1", "command": "interface Vlan-interface1"}, nil)
	mu.Lock()
	echoPrompted := false
	for _, a := range approvals[1:] {
		if strings.Contains(a.Command, "interface Vlan-interface1") {
			echoPrompted = true
		}
	}
	mu.Unlock()
	if !echoPrompted || approvalCount() < 2 {
		t.Fatalf("echoed page text did not force approval: approvals=%+v", approvals)
	}

	// 9. Denied approval blocks the write: page state stays put.
	mu.Lock()
	deny = true
	mu.Unlock()
	hostRef2 := refOf(s2, func(e browserElement) bool { return e.Tag == "input" && e.Name == "core-sw-01" })
	mustOK("browser_fill", map[string]any{"session_id": sessionID, "ref": hostRef2, "text": "blocked-name"}, nil)
	res, err := call("browser_click", map[string]any{"session_id": sessionID, "ref": saveRef})
	if err != nil {
		t.Fatalf("denied click: protocol error %v", err)
	}
	if !res.IsError {
		t.Fatalf("denied click should fail, got %+v", res)
	}
	s3 := snap()
	if strings.Contains(s3.Text, "blocked-name") {
		t.Fatalf("denied save still applied: %q", s3.Text)
	}
	mu.Lock()
	deny = false
	mu.Unlock()

	// 10. Stale refs surface a clear tool error instead of a silent OK.
	res, err = call("browser_click", map[string]any{"session_id": sessionID, "ref": "e999"})
	if err != nil {
		t.Fatalf("stale ref: protocol error %v", err)
	}
	if !res.IsError || !strings.Contains(toolResultText(res), "no longer on the page") {
		t.Fatalf("stale ref result = %+v (%s)", res, toolResultText(res))
	}

	// 11. Screenshot: PNG file AND embedded image content.
	var shot browserScreenshotOut
	shotRes := mustOK("browser_screenshot", map[string]any{"session_id": sessionID}, &shot)
	png, err := os.ReadFile(shot.Path)
	if err != nil || len(png) < 8 || string(png[:4]) != "\x89PNG" {
		t.Fatalf("screenshot %q not a PNG: err=%v len=%d", shot.Path, err, len(png))
	}
	_ = os.Remove(shot.Path)
	foundImage := false
	for _, c := range shotRes.Content {
		if img, ok := c.(*sdk.ImageContent); ok && img.MIMEType == "image/png" && len(img.Data) > 8 {
			foundImage = true
		}
	}
	if !foundImage {
		t.Fatalf("screenshot result has no embedded image content: %+v", shotRes.Content)
	}

	// 12. session_id is optional for AI callers: with one open browser session,
	// omitting it (or passing a stale id) resolves to that session.
	mustOK("browser_snapshot", nil, nil)
	mustOK("browser_snapshot", map[string]any{"session_id": "nope"}, nil)

	// 13. Persistent login: close the window, reopen the same connection
	// profile — the device page lands on the config page without signing in.
	time.Sleep(2500 * time.Millisecond) // give Chrome time to flush localStorage
	curMu.Lock()
	old := cur
	b2 := session.NewBrowserSession(sessionID)
	cur = b2
	curMu.Unlock()
	_ = old.Disconnect()
	if err := b2.Connect(cfg); err != nil {
		t.Fatalf("reconnect: %v", err)
	}
	waitForCDP(t, b2)
	mustOK("browser_open", map[string]any{"session_id": sessionID, "url": page.URL}, nil)
	var s4 browserSnapshotOut
	deadline = time.Now().Add(10 * time.Second)
	for {
		s4 = snap()
		if s4.Title == "设备配置" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("login did not persist across reconnect: title=%q text=%q", s4.Title, s4.Text)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func toolResultText(res *sdk.CallToolResult) string {
	var sb strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*sdk.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	return sb.String()
}

// browserProfileDirForTest mirrors browserProfileDir (unexported to this
// package) so the test can remove the throwaway profile afterwards.
func browserProfileDirForTest(connID string) string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		return ""
	}
	safe := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, connID)
	return filepath.Join(base, "TIMDFT", "browser-profiles", safe)
}

func waitForCDP(t *testing.T, b *session.BrowserSession) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if b.CDPURL() != "" {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("browser CDP endpoint was not published (status=%s, port=%d)", b.Status(), b.CDPPort())
}
