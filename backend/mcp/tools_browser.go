package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ── Browser toolset (device web UI over CDP) ─────────────────────────
//
// A browser connection (new-connection type "browser") opens a real browser
// window (address bar included) with a persistent profile. These tools drive
// that same window over the DevTools protocol — both for external MCP agents
// and, through the in-process internal tool server, for the built-in AI
// panel: snapshot the page, navigate, click, fill inputs, press keys,
// screenshot. The human sees the window and signs in (or the profile already
// carries the login).
//
// Discipline: every state-changing action is graded and goes through
// gateExec (server-side approval); page text is fed into the observed-output
// buffer so the echoed rule covers commands copied out of page content.

type browserSessionIn struct {
	SessionID string `json:"session_id,omitempty" jsonschema:"optional — defaults to the only open browser session; otherwise a session id from list_sessions (type browser)"`
}

type browserElement struct {
	Ref     string `json:"ref"`
	Tag     string `json:"tag"`
	Type    string `json:"type,omitempty"`
	Name    string `json:"name,omitempty"`
	Value   string `json:"value,omitempty"`
	Checked bool   `json:"checked,omitempty"`
}

type browserSnapshotOut struct {
	Title        string           `json:"title"`
	URL          string           `json:"url"`
	Text         string           `json:"text,omitempty"`
	Elements     []browserElement `json:"elements"`
	SaveReminder string           `json:"save_reminder,omitempty"`
}

type browserClickIn struct {
	SessionID string `json:"session_id,omitempty" jsonschema:"optional — defaults to the only open browser session"`
	Ref       string `json:"ref" jsonschema:"element ref from browser_snapshot (e.g. e3)"`
}

type browserFillIn struct {
	SessionID string `json:"session_id,omitempty" jsonschema:"optional — defaults to the only open browser session"`
	Ref       string `json:"ref" jsonschema:"input ref from browser_snapshot (e.g. e5)"`
	Text      string `json:"text" jsonschema:"text to put in the field"`
}

type browserPressIn struct {
	SessionID string `json:"session_id,omitempty" jsonschema:"optional — defaults to the only open browser session"`
	Key       string `json:"key" jsonschema:"key to press: enter, tab, escape, backspace, delete, arrowup, arrowdown, arrowleft, arrowright, home, end, pageup, pagedown"`
}

type browserOpenIn struct {
	SessionID string `json:"session_id,omitempty" jsonschema:"optional — defaults to the only open browser session"`
	URL       string `json:"url" jsonschema:"http(s) URL to open in the browser window"`
}

type browserActionOut struct {
	OK       bool   `json:"ok"`
	Ref      string `json:"ref,omitempty"`
	Name     string `json:"name,omitempty"`
	Note     string `json:"note,omitempty"`
	Reminder string `json:"reminder,omitempty"`
	Error    string `json:"error,omitempty"`
}

type browserScreenshotOut struct {
	Path string `json:"path"`
}

// registerBrowserTools is called from registerTools and from the built-in AI's
// internal tool server; the toolset exists only when the environment can
// resolve a browser session's CDP port.
func (s *Server) registerBrowserTools(srv *mcp.Server) {
	if s.env.BrowserPort == nil {
		return
	}
	addTool(s, srv, &mcp.Tool{
		Name: "browser_snapshot",
		Description: "Read the page open in a browser session: title, url, visible text and the interactive " +
			"elements (links/buttons/inputs) with their refs. Use the refs with browser_click / browser_fill. " +
			"Read-only. The session must be a live browser connection (list_sessions, type browser — the user signed in " +
			"in the visible window or the persistent profile already carries the login).",
	}, s.toolBrowserSnapshot)
	addTool(s, srv, &mcp.Tool{
		Name: "browser_open",
		Description: "Open an http(s) URL in the browser session's window (e.g. a network device's web UI), keeping the " +
			"window's existing login/cookies. Waits for the page to load. Read-only navigation; it does not change " +
			"device state. Use browser_snapshot afterwards to see the page.",
	}, s.toolBrowserOpen)
	addTool(s, srv, &mcp.Tool{
		Name: "browser_click",
		Description: "Click an element by ref (from browser_snapshot) in the browser session using real mouse events " +
			"(mousedown / pointer / hover handlers fire; falls back to a DOM click if coordinates are unavailable). " +
			"Disruptive targets (reboot / factory reset / format …), state-changing labels (save / apply / submit / delete …) " +
			"and their Chinese equivalents are graded dangerous/write-level and follow the approval policy. " +
			"After changing device settings in a device web UI, click the page's save control (保存) to persist the configuration — " +
			"unsaved configuration is lost on reboot.",
	}, s.toolBrowserClick)
	addTool(s, srv, &mcp.Tool{
		Name: "browser_fill",
		Description: "Put text into an input/textarea/select element by ref (from browser_snapshot) in the browser " +
			"session. Dispatches input/change events like real typing. Does not submit.",
	}, s.toolBrowserFill)
	addTool(s, srv, &mcp.Tool{
		Name: "browser_press",
		Description: "Press a key (enter, tab, escape, backspace, delete, arrows, home, end, pageup, pagedown) in the " +
			"browser session's page. Enter is graded write-level (it may submit a form).",
	}, s.toolBrowserPress)
	addTool(s, srv, &mcp.Tool{
		Name: "browser_screenshot",
		Description: "Capture a PNG screenshot of the browser session's page. Saves it to a local file and also returns " +
			"the image itself as MCP image content. Read-only.",
	}, s.toolBrowserScreenshot)
}

// browserSaveReminder is attached to write-level browser action responses: a
// device web UI keeps the running configuration in memory until the page's
// save control is clicked, so an unsaved configuration is lost on reboot.
const browserSaveReminder = "如果这一步改动了设备配置，记得在页面上点「保存」保存配置（未保存的配置重启后会丢失）。"

const browserSnapshotSaveReminder = "页面上有未保存的配置改动：请点击页面上的「保存」按钮保存配置，否则重启后会丢失。"

// browserSaveState remembers, per browser session, whether a write-level
// action has happened since the last save click.
var browserSaveState = struct {
	sync.Mutex
	unsaved map[string]bool
}{unsaved: map[string]bool{}}

func markBrowserUnsaved(sessionID string) {
	if sessionID == "" {
		return
	}
	browserSaveState.Lock()
	browserSaveState.unsaved[sessionID] = true
	browserSaveState.Unlock()
}

func clearBrowserUnsaved(sessionID string) {
	if sessionID == "" {
		return
	}
	browserSaveState.Lock()
	delete(browserSaveState.unsaved, sessionID)
	browserSaveState.Unlock()
}

func browserUnsaved(sessionID string) bool {
	if sessionID == "" {
		return false
	}
	browserSaveState.Lock()
	defer browserSaveState.Unlock()
	return browserSaveState.unsaved[sessionID]
}

// browserSaveClick reports whether a clicked label is the web UI's own save
// control (保存 / 保存配置 / Save …) — the action that persists the config.
func browserSaveClick(name string) bool {
	return strings.Contains(name, "保存") || strings.Contains(strings.ToLower(name), "save")
}

// browserSignOutClick reports labels that end a web session (注销 / Logout):
// they are graded write-level but do not change device configuration.
func browserSignOutClick(name string) bool {
	l := strings.ToLower(name)
	return strings.Contains(name, "注销") || strings.Contains(l, "logout") || strings.Contains(l, "log out") || strings.Contains(l, "sign out")
}

func (s *Server) browserWS(sessionID string) (string, error) {
	if s.env.BrowserPort == nil {
		return "", fmt.Errorf("browser tools are unavailable on this build")
	}
	resolved, err := s.resolveBrowserSessionID(sessionID)
	if err != nil {
		return "", err
	}
	port, err := s.env.BrowserPort(resolved)
	if err != nil {
		return "", err
	}
	// Point the shared CDP proxy at THIS session before any Playwright/bridged
	// call so multiple embedded browsers don't all drive the last-attached one.
	if s.env.BrowserFocus != nil {
		s.env.BrowserFocus(port)
	}
	return browserPageWS(port)
}

// resolveBrowserSessionID makes session_id optional for the AI: an explicit
// live browser session wins; otherwise the only connected browser session is
// used. A stale id (unknown session) falls back the same way when exactly one
// connected browser session exists; an explicit id that names a browser
// session which is not connected reports why it is unusable.
// Only connected sessions count as live: a closed browser window keeps its
// last cdpPort in the session row, and counting those made a dead window look
// like a second open browser session (F48).
func (s *Server) resolveBrowserSessionID(sessionID string) (string, error) {
	sid := strings.TrimSpace(sessionID)
	if sid != "" {
		_, err := s.env.BrowserPort(sid)
		if err == nil {
			return sid, nil
		}
		if s.env.ListSessions != nil {
			for _, row := range s.env.ListSessions() {
				if row.ID == sid && row.Type == "browser" {
					return "", fmt.Errorf("browser session %s is not usable: %v", sid, err)
				}
			}
		}
	}
	var live []SessionSummary
	if s.env.ListSessions != nil {
		for _, row := range s.env.ListSessions() {
			if row.Type == "browser" && row.Status == "connected" {
				live = append(live, row)
			}
		}
	}
	switch len(live) {
	case 1:
		return live[0].ID, nil
	case 0:
		if sid != "" {
			return "", fmt.Errorf("session %s is not a live browser session, and no browser session is open — open a Browser connection first", sid)
		}
		return "", fmt.Errorf("no browser session is open — open a Browser connection first (新建连接 → 终端 → 浏览器)")
	default:
		ids := make([]string, 0, len(live))
		for _, row := range live {
			ids = append(ids, row.ID)
		}
		return "", fmt.Errorf("multiple browser sessions are open (%s) — pass session_id", strings.Join(ids, ", "))
	}
}

func (s *Server) toolBrowserSnapshot(ctx context.Context, req *mcp.CallToolRequest, in browserSessionIn) (*mcp.CallToolResult, browserSnapshotOut, error) {
	if err := s.gateExec(ctx, req, in.SessionID, "browser_snapshot", RiskRead); err != nil {
		return nil, browserSnapshotOut{}, err
	}
	ws, err := s.browserWS(in.SessionID)
	if err != nil {
		s.audit(ctx, req, "browser_snapshot", in.SessionID, "", nil, err)
		return nil, browserSnapshotOut{}, err
	}
	raw, err := browserEval(ws, browserSnapshotJS)
	if err != nil {
		s.audit(ctx, req, "browser_snapshot", in.SessionID, "", nil, err)
		return nil, browserSnapshotOut{}, err
	}
	var out browserSnapshotOut
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, browserSnapshotOut{}, fmt.Errorf("browser snapshot decode: %w", err)
	}
	if out.Elements == nil {
		out.Elements = []browserElement{}
	}
	// Anti-injection: page text joins the observed-output buffer, so a command
	// the agent copies out of the page later trips the echoed rule.
	s.noteObservedOutput(out.Text, "")
	s.audit(ctx, req, "browser_snapshot", in.SessionID, out.URL, nil, nil)
	if sid, rerr := s.resolveBrowserSessionID(in.SessionID); rerr == nil && browserUnsaved(sid) {
		out.SaveReminder = browserSnapshotSaveReminder
	}
	return nil, out, nil
}

func (s *Server) toolBrowserOpen(ctx context.Context, req *mcp.CallToolRequest, in browserOpenIn) (*mcp.CallToolResult, browserActionOut, error) {
	target := strings.TrimSpace(in.URL)
	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		return nil, browserActionOut{}, fmt.Errorf("url must start with http:// or https://")
	}
	if err := s.gateExec(ctx, req, in.SessionID, "browser_open "+target, RiskRead); err != nil {
		return nil, browserActionOut{}, err
	}
	ws, err := s.browserWS(in.SessionID)
	if err != nil {
		s.audit(ctx, req, "browser_open", in.SessionID, target, nil, err)
		return nil, browserActionOut{}, err
	}
	if err := cdpNavigate(ws, target, 10*time.Second); err != nil {
		s.audit(ctx, req, "browser_open", in.SessionID, target, nil, err)
		return nil, browserActionOut{}, err
	}
	s.audit(ctx, req, "browser_open", in.SessionID, target, nil, nil)
	return nil, browserActionOut{OK: true, Note: "opened " + target}, nil
}

type browserClickTarget struct {
	Hit  bool    `json:"hit"`
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

func (s *Server) toolBrowserClick(ctx context.Context, req *mcp.CallToolRequest, in browserClickIn) (*mcp.CallToolResult, browserActionOut, error) {
	if !browserRefRe.MatchString(in.Ref) {
		return nil, browserActionOut{}, fmt.Errorf("ref must be an element ref like e3 from browser_snapshot")
	}
	ws, err := s.browserWS(in.SessionID)
	if err != nil {
		return nil, browserActionOut{}, err
	}
	// Scroll the target into view and read its label and on-screen center in
	// one pass: the label decides the risk grade, the center drives the
	// native mouse click.
	raw, err := browserEval(ws, fmt.Sprintf(
		`(function(){var el=document.querySelector('[data-timdft-ref="%s"]');if(!el)return JSON.stringify({hit:false});el.scrollIntoView({block:'center'});var r=el.getBoundingClientRect();var name=((el.innerText||el.value||el.getAttribute('aria-label')||el.name||el.title||'')+'').replace(/\s+/g,' ').trim().slice(0,80);return JSON.stringify({hit:r.width>0&&r.height>0,name:name,x:r.left+r.width/2,y:r.top+r.height/2})})()`, in.Ref))
	if err != nil {
		return nil, browserActionOut{}, err
	}
	var target browserClickTarget
	if err := json.Unmarshal([]byte(raw), &target); err != nil || !target.Hit {
		return nil, browserActionOut{}, fmt.Errorf("element %s is no longer on the page — take a fresh browser_snapshot", in.Ref)
	}
	name := target.Name
	risk := classifyBrowserTarget(name)
	if err := s.gateExec(ctx, req, in.SessionID, "browser_click "+in.Ref+" "+name, risk); err != nil {
		return nil, browserActionOut{}, err
	}
	// Prefer native CDP mouse events at the element's center: unlike
	// el.click() they fire mousedown / pointer / hover handlers that dropdown
	// and canvas menus rely on. Fall back to a DOM click only if the
	// coordinates could not be dispatched.
	clicked := false
	if target.X > 0 && target.Y > 0 {
		if err := cdpMouseClick(ws, target.X, target.Y); err == nil {
			clicked = true
		}
	}
	if !clicked {
		if _, err := browserEval(ws, fmt.Sprintf(
			`(function(){var el=document.querySelector('[data-timdft-ref="%s"]');if(!el)return 'missing';el.click();return 'clicked'})()`, in.Ref)); err != nil {
			// A click that navigates destroys the JS context — the click still happened.
			if !strings.Contains(err.Error(), "context") {
				return nil, browserActionOut{}, err
			}
		}
	}
	waitPageSettled(ws, 2*time.Second)
	s.audit(ctx, req, "browser_click", in.SessionID, in.Ref+" "+name, nil, nil)
	out := browserActionOut{OK: true, Ref: in.Ref, Name: name, Note: "clicked"}
	if sid, rerr := s.resolveBrowserSessionID(in.SessionID); rerr == nil {
		switch {
		case browserSaveClick(name):
			clearBrowserUnsaved(sid)
		case risk >= RiskWrite && !browserSignOutClick(name):
			// Write-level click without a label match still likely changed
			// settings: remind the AI to click the page's save control.
			markBrowserUnsaved(sid)
			out.Reminder = browserSaveReminder
		}
	}
	return nil, out, nil
}

func (s *Server) toolBrowserFill(ctx context.Context, req *mcp.CallToolRequest, in browserFillIn) (*mcp.CallToolResult, browserActionOut, error) {
	if !browserRefRe.MatchString(in.Ref) {
		return nil, browserActionOut{}, fmt.Errorf("ref must be an element ref like e3 from browser_snapshot")
	}
	if err := s.gateExec(ctx, req, in.SessionID, "browser_fill "+in.Ref, RiskRead); err != nil {
		return nil, browserActionOut{}, err
	}
	ws, err := s.browserWS(in.SessionID)
	if err != nil {
		return nil, browserActionOut{}, err
	}
	val, _ := json.Marshal(in.Text)
	res, err := browserEval(ws, fmt.Sprintf(
		`(function(){var el=document.querySelector('[data-timdft-ref="%s"]');if(!el)return 'missing';el.focus();if(el.tagName==='SELECT'){var v=%s,opt=null;for(var i=0;i<el.options.length;i++){var o=el.options[i];if(o.value===v){opt=o;break}}if(!opt){for(var j=0;j<el.options.length;j++){var o2=el.options[j];if(o2.text.trim()===v.trim()){opt=o2;break}}}if(!opt){var avail=[];for(var k=0;k<el.options.length;k++){avail.push(el.options[k].text.trim()+'='+el.options[k].value)}return 'no-option:'+avail.join('|')}el.value=opt.value}else{var p=el.tagName==='TEXTAREA'?window.HTMLTextAreaElement.prototype:window.HTMLInputElement.prototype;var d=Object.getOwnPropertyDescriptor(p,'value');if(d&&d.set){d.set.call(el,%s)}else{el.value=%s}}el.dispatchEvent(new Event('input',{bubbles:true}));el.dispatchEvent(new Event('change',{bubbles:true}));return 'filled'})()`,
		in.Ref, string(val), string(val), string(val)))
	if err != nil {
		return nil, browserActionOut{}, err
	}
	if res == "missing" {
		return nil, browserActionOut{}, fmt.Errorf("element %s is no longer on the page — take a fresh browser_snapshot", in.Ref)
	}
	if strings.HasPrefix(res, "no-option:") {
		return nil, browserActionOut{}, fmt.Errorf("no option matching %q (available: %s)", in.Text, strings.TrimPrefix(res, "no-option:"))
	}
	s.audit(ctx, req, "browser_fill", in.SessionID, in.Ref, nil, nil)
	return nil, browserActionOut{OK: true, Ref: in.Ref, Note: "filled"}, nil
}

func (s *Server) toolBrowserPress(ctx context.Context, req *mcp.CallToolRequest, in browserPressIn) (*mcp.CallToolResult, browserActionOut, error) {
	k, ok := browserKeys[strings.ToLower(strings.TrimSpace(in.Key))]
	if !ok {
		return nil, browserActionOut{}, fmt.Errorf("unsupported key %q", in.Key)
	}
	risk := RiskRead
	if k.Key == "Enter" {
		risk = RiskWrite
	}
	if err := s.gateExec(ctx, req, in.SessionID, "browser_press "+k.Key, risk); err != nil {
		return nil, browserActionOut{}, err
	}
	ws, err := s.browserWS(in.SessionID)
	if err != nil {
		return nil, browserActionOut{}, err
	}
	down := map[string]any{
		"type": "keyDown", "key": k.Key, "code": k.Code,
		"windowsVirtualKeyCode": k.VK, "nativeVirtualKeyCode": k.VK,
	}
	if k.Key == "Enter" {
		down["text"] = "\r"
	}
	if _, err := cdpCall(ws, "Input.dispatchKeyEvent", down); err != nil {
		return nil, browserActionOut{}, err
	}
	up := map[string]any{
		"type": "keyUp", "key": k.Key, "code": k.Code,
		"windowsVirtualKeyCode": k.VK, "nativeVirtualKeyCode": k.VK,
	}
	if _, err := cdpCall(ws, "Input.dispatchKeyEvent", up); err != nil {
		return nil, browserActionOut{}, err
	}
	s.audit(ctx, req, "browser_press", in.SessionID, k.Key, nil, nil)
	return nil, browserActionOut{OK: true, Note: "pressed " + k.Key}, nil
}

func (s *Server) toolBrowserScreenshot(ctx context.Context, req *mcp.CallToolRequest, in browserSessionIn) (*mcp.CallToolResult, browserScreenshotOut, error) {
	if err := s.gateExec(ctx, req, in.SessionID, "browser_screenshot", RiskRead); err != nil {
		return nil, browserScreenshotOut{}, err
	}
	ws, err := s.browserWS(in.SessionID)
	if err != nil {
		return nil, browserScreenshotOut{}, err
	}
	raw, err := cdpCall(ws, "Page.captureScreenshot", map[string]any{"format": "png"})
	if err != nil {
		return nil, browserScreenshotOut{}, err
	}
	var r struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(raw, &r); err != nil || r.Data == "" {
		return nil, browserScreenshotOut{}, fmt.Errorf("screenshot: empty response")
	}
	img, err := base64.StdEncoding.DecodeString(r.Data)
	if err != nil {
		return nil, browserScreenshotOut{}, fmt.Errorf("screenshot decode: %w", err)
	}
	path := filepath.Join(os.TempDir(), fmt.Sprintf("timdft-browser-%d.png", time.Now().UnixNano()))
	if err := os.WriteFile(path, img, 0o600); err != nil {
		return nil, browserScreenshotOut{}, fmt.Errorf("screenshot save: %w", err)
	}
	s.audit(ctx, req, "browser_screenshot", in.SessionID, path, nil, nil)
	res := &mcp.CallToolResult{Content: []mcp.Content{
		&mcp.TextContent{Text: path},
		&mcp.ImageContent{Data: img, MIMEType: "image/png"},
	}}
	return res, browserScreenshotOut{Path: path}, nil
}

// ── CDP plumbing ────────────────────────────────────────────────────

var browserRefRe = regexp.MustCompile(`^e[0-9]+$`)

type browserKeyInfo struct {
	Key  string
	Code string
	VK   int
}

var browserKeys = map[string]browserKeyInfo{
	"enter":      {"Enter", "Enter", 13},
	"tab":        {"Tab", "Tab", 9},
	"escape":     {"Escape", "Escape", 27},
	"esc":        {"Escape", "Escape", 27},
	"backspace":  {"Backspace", "Backspace", 8},
	"delete":     {"Delete", "Delete", 46},
	"arrowup":    {"ArrowUp", "ArrowUp", 38},
	"arrowdown":  {"ArrowDown", "ArrowDown", 40},
	"arrowleft":  {"ArrowLeft", "ArrowLeft", 37},
	"arrowright": {"ArrowRight", "ArrowRight", 39},
	"home":       {"Home", "Home", 36},
	"end":        {"End", "End", 35},
	"pageup":     {"PageUp", "PageUp", 33},
	"pagedown":   {"PageDown", "PageDown", 34},
}

// classifyBrowserTarget grades a click target by its visible label: labels
// that suggest a disruptive state change (reboot / factory reset / format …)
// are dangerous-level, other state-changing labels are write-level, and
// everything else is read-level. The approval policy decides which grades
// prompt.
func classifyBrowserTarget(name string) RiskClass {
	low := strings.ToLower(strings.TrimSpace(name))
	if low == "" {
		return RiskRead
	}
	for _, w := range []string{
		"恢复出厂", "格式化", "清空", "初始化", "重置", "重启", "关机", "擦除",
		"factory reset", "factory-reset", "reboot", "restart", "format", "wipe", "erase", "shutdown", "reset",
	} {
		if strings.Contains(low, w) {
			return RiskDangerous
		}
	}
	for _, w := range []string{
		"保存", "应用", "确定", "确认", "提交", "删除", "移除",
		"恢复", "上线", "下线", "禁用", "启用", "注销", "退出",
		"save", "apply", "submit", "delete", "remove", "restore", "confirm",
		"logout", "disable", "enable", "commit", "clear",
	} {
		if strings.Contains(low, w) {
			return RiskWrite
		}
	}
	return RiskRead
}

type browserPageTarget struct {
	Type                 string `json:"type"`
	URL                  string `json:"url"`
	Title                string `json:"title"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

// browserPageWS returns the DevTools websocket URL of the device page target
// (preferring an http(s) page over about:blank / devtools pages).
func browserPageWS(port int) (string, error) {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/json/list", port))
	if err != nil {
		return "", fmt.Errorf("browser devtools endpoint: %w", err)
	}
	defer resp.Body.Close()
	var pages []browserPageTarget
	if err := json.NewDecoder(resp.Body).Decode(&pages); err != nil {
		return "", fmt.Errorf("browser devtools endpoint: %w", err)
	}
	// Embedded mode: the device page lives in an <iframe> inside the TIMDFT
	// WebView2. Prefer that iframe target so navigation/snapshot act on the
	// device page, not the app UI.
	for _, p := range pages {
		if p.Type == "iframe" && p.WebSocketDebuggerURL != "" {
			return p.WebSocketDebuggerURL, nil
		}
	}
	for _, p := range pages {
		if p.Type == "page" && p.WebSocketDebuggerURL != "" && strings.HasPrefix(p.URL, "http") && !strings.Contains(p.URL, "wails") {
			return p.WebSocketDebuggerURL, nil
		}
	}
	for _, p := range pages {
		if p.Type == "page" && p.WebSocketDebuggerURL != "" && strings.HasPrefix(p.URL, "http") {
			return p.WebSocketDebuggerURL, nil
		}
	}
	for _, p := range pages {
		if p.Type == "page" && p.WebSocketDebuggerURL != "" {
			return p.WebSocketDebuggerURL, nil
		}
	}
	return "", fmt.Errorf("no browser page target (is the device web page open in the browser window?)")
}

// cdpConn is a reused DevTools websocket for one page target. Calls are
// serialized per connection (mu); ids increment so stale responses/events are
// skipped. On any I/O error the connection is dropped and redialed next call.
type cdpConn struct {
	mu   sync.Mutex
	conn *websocket.Conn
	id   int
}

var cdpConns sync.Map // wsURL -> *cdpConn

// cdpCall performs one DevTools protocol request, reusing a persistent
// websocket per page target instead of dialing on every call.
func cdpCall(wsURL, method string, params map[string]any) (json.RawMessage, error) {
	v, _ := cdpConns.LoadOrStore(wsURL, &cdpConn{})
	cc := v.(*cdpConn)
	cc.mu.Lock()
	defer cc.mu.Unlock()
	if cc.conn == nil {
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			return nil, fmt.Errorf("browser cdp dial: %w", err)
		}
		cc.conn = conn
		cc.id = 0
	}
	cc.id++
	id := cc.id
	_ = cc.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := cc.conn.WriteJSON(map[string]any{"id": id, "method": method, "params": params}); err != nil {
		cc.drop()
		return nil, fmt.Errorf("browser cdp write: %w", err)
	}
	_ = cc.conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	for {
		_, data, err := cc.conn.ReadMessage()
		if err != nil {
			cc.drop()
			return nil, fmt.Errorf("browser cdp read: %w", err)
		}
		var msg struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &msg) != nil || msg.ID != id {
			continue // protocol event / stale response
		}
		if msg.Error != nil {
			return nil, fmt.Errorf("browser cdp: %s", msg.Error.Message)
		}
		return msg.Result, nil
	}
}

func (cc *cdpConn) drop() {
	if cc.conn != nil {
		_ = cc.conn.Close()
		cc.conn = nil
	}
}

// cdpNavigate opens target in the page over one websocket and waits for the
// page's load event (or timeout) so a follow-up browser_snapshot sees the new
// page, not the one that was there before the navigation committed. A slow
// device UI that misses the deadline is still counted as opened.
func cdpNavigate(wsURL, target string, timeout time.Duration) error {
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return fmt.Errorf("browser cdp dial: %w", err)
	}
	defer conn.Close()
	nextID := 0
	call := func(method string, params map[string]any) (json.RawMessage, error) {
		nextID++
		id := nextID
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := conn.WriteJSON(map[string]any{"id": id, "method": method, "params": params}); err != nil {
			return nil, fmt.Errorf("browser cdp write: %w", err)
		}
		for {
			_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
			_, data, err := conn.ReadMessage()
			if err != nil {
				return nil, fmt.Errorf("browser cdp read: %w", err)
			}
			var msg struct {
				ID     int             `json:"id"`
				Result json.RawMessage `json:"result"`
				Error  *struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			if json.Unmarshal(data, &msg) != nil || msg.ID != id {
				continue
			}
			if msg.Error != nil {
				return nil, fmt.Errorf("browser cdp: %s", msg.Error.Message)
			}
			return msg.Result, nil
		}
	}
	// Page.enable makes the target emit Page.loadEventFired.
	if _, err := call("Page.enable", nil); err != nil {
		return err
	}
	raw, err := call("Page.navigate", map[string]any{"url": target})
	if err != nil {
		return err
	}
	var nav struct {
		ErrorText string `json:"errorText"`
	}
	_ = json.Unmarshal(raw, &nav)
	if nav.ErrorText != "" {
		return fmt.Errorf("browser open: %s", nav.ErrorText)
	}
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil
		}
		_ = conn.SetReadDeadline(time.Now().Add(remaining))
		_, data, err := conn.ReadMessage()
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				return nil
			}
			// The socket closed (e.g. a cross-process navigation): the open
			// request already succeeded, so the caller can proceed.
			return nil
		}
		var ev struct {
			Method string `json:"method"`
		}
		if json.Unmarshal(data, &ev) == nil && ev.Method == "Page.loadEventFired" {
			return nil
		}
	}
}

// cdpMouseClick dispatches a real left-button click at viewport coordinates.
// Once mousePressed is accepted the click is considered delivered: a release
// error usually means the page navigated mid-click.
func cdpMouseClick(wsURL string, x, y float64) error {
	if _, err := cdpCall(wsURL, "Input.dispatchMouseEvent", map[string]any{
		"type": "mouseMoved", "x": x, "y": y,
	}); err != nil {
		return err
	}
	if _, err := cdpCall(wsURL, "Input.dispatchMouseEvent", map[string]any{
		"type": "mousePressed", "x": x, "y": y, "button": "left", "buttons": 1, "clickCount": 1,
	}); err != nil {
		return err
	}
	_, _ = cdpCall(wsURL, "Input.dispatchMouseEvent", map[string]any{
		"type": "mouseReleased", "x": x, "y": y, "button": "left", "buttons": 0, "clickCount": 1,
	})
	return nil
}

// waitPageSettled waits briefly for the document to reach readyState complete
// after an action (clicks may have started a navigation). A slow page that
// misses the deadline is left for the caller's next snapshot.
func waitPageSettled(wsURL string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	time.Sleep(120 * time.Millisecond) // let a click-triggered navigation commit
	for time.Now().Before(deadline) {
		state, err := browserEval(wsURL, "document.readyState")
		if err == nil && state == "complete" {
			return
		}
		time.Sleep(120 * time.Millisecond)
	}
}

// browserEval runs a JS expression in the page and returns its string value.
func browserEval(wsURL, expr string) (string, error) {
	raw, err := cdpCall(wsURL, "Runtime.evaluate", map[string]any{
		"expression": expr, "returnByValue": true, "awaitPromise": true,
	})
	if err != nil {
		return "", err
	}
	var r struct {
		Result struct {
			Type  string          `json:"type"`
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return "", err
	}
	if r.ExceptionDetails != nil {
		return "", fmt.Errorf("page script error: %s", r.ExceptionDetails.Text)
	}
	if len(r.Result.Value) == 0 {
		return "", nil
	}
	var s string
	if json.Unmarshal(r.Result.Value, &s) == nil {
		return s, nil
	}
	return string(r.Result.Value), nil
}

// browserSnapshotJS tags visible interactive elements with data-timdft-ref
// attributes and returns title/url/text/elements. Password input values are
// never returned (not even through the element name). Old refs are cleared
// first: a hidden element from an earlier snapshot (e.g. the login button
// after login) would otherwise keep its stale ref and collide with the newly
// numbered visible element that reuses the same ref.
const browserSnapshotJS = `(function(){
  var stale = document.querySelectorAll('[data-timdft-ref]');
  for (var j = 0; j < stale.length; j++) { try { stale[j].removeAttribute('data-timdft-ref'); } catch (e) {} }
  var els = document.querySelectorAll('a,button,input,select,textarea,[role=button],[role=link],[onclick]');
  var items = [], n = 0;
  for (var i = 0; i < els.length && n < 200; i++) {
    var el = els[i];
    var r = el.getBoundingClientRect();
    if (r.width === 0 && r.height === 0) continue;
    var ref = 'e' + n++;
    try { el.setAttribute('data-timdft-ref', ref); } catch (e) {}
    var rawName = (el.type === 'password') ? '' : (el.value || '');
    var name = (el.innerText || rawName || el.placeholder || el.getAttribute('aria-label') || el.name || el.title || '') + '';
    name = name.replace(/\s+/g, ' ').trim().slice(0, 80);
    var val = (el.type === 'password') ? '' : ((el.value || '') + '').slice(0, 60);
    items.push({ ref: ref, tag: el.tagName.toLowerCase(), type: el.type || '', name: name, value: val, checked: !!el.checked });
  }
  var body = (document.body && document.body.innerText) ? document.body.innerText : '';
  return JSON.stringify({ title: document.title || '', url: location.href, text: body.slice(0, 6000), elements: items });
})()`
