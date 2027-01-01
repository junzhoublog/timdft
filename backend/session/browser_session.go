package session

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// BrowserSession opens a real browser window (Edge/Chrome, WITH the address
// bar) for network-device web configuration. The user drives it like a normal
// browser — typing the device address themselves — while the same window is
// remote-controllable over CDP for the built-in AI panel and for external MCP
// agents.
//
// Each connection gets a persistent profile directory so device logins
// (cookies/session) survive reconnects. An optional start URL and optional
// device username/password (autofilled into the login page) come from the
// connection config.
type BrowserSession struct {
	baseSession

	mu         sync.Mutex
	cmd        *exec.Cmd
	url        string
	profileDir string
	cdpPort    int
	cdpURL     string
	done       chan struct{}
	embed      browserEmbedState
}

func NewBrowserSession(id string) *BrowserSession {
	return &BrowserSession{
		baseSession: baseSession{
			id:          id,
			sessionType: "browser",
			status:      StatusDisconnected,
		},
	}
}

// NewEmbeddedBrowserSession creates a session that does NOT launch a browser.
// It attaches to the TIMDFT WebView2's CDP port so the embedded browser tab's
// iframe is the controllable target for the browser_* tools (built-in AI / MCP).
func NewEmbeddedBrowserSession(id string, cdpPort int) *BrowserSession {
	s := NewBrowserSession(id)
	s.title = "内嵌浏览器"
	s.mu.Lock()
	s.cdpPort = cdpPort
	s.mu.Unlock()
	s.setStatus(StatusConnected)
	go s.discoverCDP(cdpPort)
	return s
}

// BrowserURL builds the optional start address from the connection config: a
// full URL in Host is used as-is; otherwise host[:port] becomes http://….
// Empty Host means "just open the browser" (the user types the address).
func BrowserURL(config ConnectionConfig) string {
	h := strings.TrimSpace(config.Host)
	if h == "" {
		return ""
	}
	if strings.HasPrefix(h, "http://") || strings.HasPrefix(h, "https://") {
		return h
	}
	if config.Port > 0 {
		return "http://" + net.JoinHostPort(h, strconv.Itoa(config.Port))
	}
	return "http://" + h
}

// hasLiveWindow reports whether the browser window launched by this session
// is still running (a process handle is held and the session is connected).
func (s *BrowserSession) hasLiveWindow() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cmd != nil && s.Status() == StatusConnected
}

// Connect launches the browser window (address bar included).
func (s *BrowserSession) Connect(config ConnectionConfig) error {
	// Idempotent while a window is live: CreateSession and SessionStart can
	// both drive Connect for the same browser session. A second Edge on the
	// same profile hands off to the running window and exits immediately,
	// which flips the session to disconnected via watch() while the first
	// window is still alive (F49).
	if s.hasLiveWindow() {
		return nil
	}
	exe, err := browserExecutable()
	if err != nil {
		s.setStatus(StatusError)
		return err
	}
	profileDir := browserProfileDir(config.ID)
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		s.setStatus(StatusError)
		return fmt.Errorf("browser profile dir: %w", err)
	}
	cdpPort, err := freeLocalPort()
	if err != nil {
		s.setStatus(StatusError)
		return fmt.Errorf("browser debugging port: %w", err)
	}
	target := BrowserURL(config)
	if target == "" {
		target = "about:blank"
	}
	args := []string{
		"--user-data-dir=" + profileDir,
		"--remote-debugging-port=" + strconv.Itoa(cdpPort),
		"--remote-allow-origins=*",
		// Device web UIs routinely use self-signed certificates; the
		// dedicated profile exists for that device, so don't stop at the
		// interstitial.
		"--ignore-certificate-errors",
		// On locked-down Windows machines (EDR / restricted tokens) Chrome's
		// network-service sandbox can fail to start, leaving pages stuck.
		"--disable-features=NetworkServiceSandbox",
		"--no-first-run",
		"--no-default-browser-check",
		"--new-window",
		target,
	}
	cmd := exec.Command(exe, args...)
	s.setStatus(StatusConnecting)
	if err := cmd.Start(); err != nil {
		s.setStatus(StatusError)
		return fmt.Errorf("browser start: %w", err)
	}
	done := make(chan struct{})
	s.mu.Lock()
	s.cmd = cmd
	s.url = target
	s.profileDir = profileDir
	s.cdpPort = cdpPort
	s.done = done
	s.mu.Unlock()
	if config.Name != "" {
		s.title = config.Name
	} else if config.Host != "" {
		s.title = config.Host
	} else {
		s.title = "Browser"
	}
	s.setStatus(StatusConnected)
	go s.watch(done)
	go s.discoverCDP(cdpPort)
	if config.User != "" || config.Password != "" {
		go s.injectCredentials(cdpPort, config.User, config.Password, done)
	}
	return nil
}

// watch flips the session to disconnected when the browser window closes.
// Edge relaunches itself (compat-layer relaunch) on some setups: the process
// we started exits while the relaunched browser keeps the same CDP port. So a
// cmd.Wait() return only ends the session when CDP stops answering; otherwise
// the session stays connected and the endpoint is watched instead (F51).
func (s *BrowserSession) watch(done chan struct{}) {
	s.mu.Lock()
	cmd := s.cmd
	port := s.cdpPort
	s.mu.Unlock()
	if cmd != nil {
		_ = cmd.Wait()
	}
	close(done)
	s.mu.Lock()
	current := s.done == done
	s.mu.Unlock()
	if current && s.Status() == StatusConnected {
		if browserAlive(port) {
			s.watchCDPAlive(port, done)
			return
		}
		s.releaseEmbed()
		s.setStatus(StatusDisconnected)
	}
}

// browserAlive reports whether the CDP endpoint still answers — the browser
// window lives on even when the launched process handed over to a relaunch.
func browserAlive(port int) bool {
	if port <= 0 {
		return false
	}
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/json/version", port))
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// watchCDPAlive keeps the session connected while the browser still serves
// CDP after the launched process exited, and flips it to disconnected once the
// window is really gone (three consecutive misses).
func (s *BrowserSession) watchCDPAlive(port int, done chan struct{}) {
	missing := 0
	for {
		time.Sleep(time.Second)
		s.mu.Lock()
		current := s.done == done
		s.mu.Unlock()
		if !current || s.Status() != StatusConnected {
			return
		}
		if browserAlive(port) {
			missing = 0
			continue
		}
		missing++
		if missing >= 3 {
			s.releaseEmbed()
			s.setStatus(StatusDisconnected)
			return
		}
	}
}

// discoverCDP polls the DevTools endpoint until Chromium publishes its
// websocket URL (best-effort; the browser toolset checks it before use).
func (s *BrowserSession) discoverCDP(port int) {
	deadline := time.Now().Add(15 * time.Second)
	client := &http.Client{Timeout: 2 * time.Second}
	for time.Now().Before(deadline) {
		if s.Status() != StatusConnected {
			return
		}
		resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/json/version", port))
		if err == nil {
			var v struct {
				WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&v)
			resp.Body.Close()
			if v.WebSocketDebuggerURL != "" {
				s.mu.Lock()
				s.cdpURL = v.WebSocketDebuggerURL
				s.mu.Unlock()
				return
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// CDPURL reports the DevTools websocket endpoint once discovered ("" if the
// browser has not published it yet).
func (s *BrowserSession) CDPURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cdpURL
}

// URL reports the start address this session opened.
func (s *BrowserSession) URL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.url
}

// CDPPort reports the loopback DevTools port the browser was launched with.
func (s *BrowserSession) CDPPort() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cdpPort
}

// Navigate loads a URL in the browser window over CDP (the TIMDFT tab's own
// address bar). Accepts a bare host and prefixes http:// when no scheme given.
func (s *BrowserSession) Navigate(raw string) error {
	target := strings.TrimSpace(raw)
	if target == "" {
		return fmt.Errorf("url is required")
	}
	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		target = "http://" + target
	}
	port := s.CDPPort()
	if port <= 0 {
		return fmt.Errorf("browser is not running")
	}
	ws := browserPageWSURL(port)
	if ws == "" {
		return fmt.Errorf("browser page is not reachable over CDP")
	}
	if _, err := cdpPageCall(ws, "Page.navigate", map[string]any{"url": target}); err != nil {
		return err
	}
	s.mu.Lock()
	s.url = target
	s.mu.Unlock()
	return nil
}

// Reload reloads the current page over CDP.
func (s *BrowserSession) Reload() error {
	port := s.CDPPort()
	if port <= 0 {
		return fmt.Errorf("browser is not running")
	}
	ws := browserPageWSURL(port)
	if ws == "" {
		return fmt.Errorf("browser page is not reachable over CDP")
	}
	_, err := cdpPageEval(ws, "location.reload(); 'ok'")
	return err
}

// CurrentURL reports the page's current address over CDP (for the tab's
// address bar). Returns "" when not reachable.
func (s *BrowserSession) CurrentURL() string {
	port := s.CDPPort()
	if port <= 0 {
		return ""
	}
	ws := browserPageWSURL(port)
	if ws == "" {
		return ""
	}
	u, err := cdpPageEval(ws, "location.href")
	if err != nil {
		return ""
	}
	return u
}

// cdpPageCall performs one non-evaluate CDP method on a fresh websocket.
func cdpPageCall(wsURL, method string, params map[string]any) (json.RawMessage, error) {
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if err := conn.WriteJSON(map[string]any{"id": 1, "method": method, "params": params}); err != nil {
		return nil, err
	}
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return nil, err
		}
		var msg struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &msg) != nil || msg.ID != 1 {
			continue
		}
		if msg.Error != nil {
			return nil, fmt.Errorf("cdp: %s", msg.Error.Message)
		}
		return msg.Result, nil
	}
}

func (s *BrowserSession) Write(data []byte) error {
	// The browser window takes keyboard input directly; there is no terminal stream.
	return nil
}

func (s *BrowserSession) Disconnect() error {
	s.releaseEmbed()
	s.mu.Lock()
	cmd := s.cmd
	done := s.done
	cdpURL := s.cdpURL
	s.cmd = nil
	s.mu.Unlock()
	// Ask the browser to close cleanly first so cookies / localStorage / the
	// device login are flushed to the persistent profile.
	graceful := false
	if cdpURL != "" {
		graceful = cdpBrowserClose(cdpURL)
	}
	if graceful && done != nil {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			graceful = false
		}
	}
	if !graceful && cmd != nil && cmd.Process != nil {
		killBrowserProcess(cmd.Process.Pid)
		if done != nil {
			select {
			case <-done:
			case <-time.After(3 * time.Second):
			}
		}
	}
	s.mu.Lock()
	s.cdpURL = ""
	s.mu.Unlock()
	s.setStatus(StatusDisconnected)
	return nil
}

// cdpBrowserClose asks Chrome to shut down cleanly over the browser-level
// DevTools websocket (Browser.close flushes profile state).
func cdpBrowserClose(wsURL string) bool {
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	if err := conn.WriteJSON(map[string]any{"id": 1, "method": "Browser.close"}); err != nil {
		return false
	}
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, _, _ = conn.ReadMessage()
	return true
}

func (s *BrowserSession) Resize(cols, rows int) error {
	s.SetPendingSize(cols, rows)
	return nil
}

func (s *BrowserSession) IsConnected() bool {
	return s.Status() == StatusConnected
}

// ── Credential autofill (device login page) ─────────────────────────

// injectCredentials fills the device login form with the connection's saved
// username/password once a page with a visible password field shows up. Values
// go through the native value setter with input/change events so JS-framework
// login pages pick them up; they are never logged and never returned to AI
// callers (password inputs are excluded from snapshots).
func (s *BrowserSession) injectCredentials(port int, user, pass string, done chan struct{}) {
	deadline := time.Now().Add(30 * time.Second)
	wsURL := ""
	for time.Now().Before(deadline) {
		select {
		case <-done:
			return
		default:
		}
		if s.Status() != StatusConnected {
			return
		}
		if wsURL == "" {
			wsURL = browserPageWSURL(port)
		}
		if wsURL != "" {
			res, _ := cdpPageEval(wsURL, credentialFillJS(user, pass))
			if res == "filled" {
				return // login form filled; stop polling
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// browserPageWSURL returns the DevTools websocket URL of the active page
// target (preferring an http(s) page over about:blank).
func browserPageWSURL(port int) string {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/json/list", port))
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var pages []struct {
		Type                 string `json:"type"`
		URL                  string `json:"url"`
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if json.NewDecoder(resp.Body).Decode(&pages) != nil {
		return ""
	}
	for _, p := range pages {
		if p.Type == "page" && p.WebSocketDebuggerURL != "" && (strings.HasPrefix(p.URL, "http://") || strings.HasPrefix(p.URL, "https://")) {
			return p.WebSocketDebuggerURL
		}
	}
	return ""
}

// cdpPageEval runs one JS expression over a fresh CDP websocket and returns
// the string value of the result.
func cdpPageEval(wsURL, expr string) (string, error) {
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if err := conn.WriteJSON(map[string]any{
		"id": 1, "method": "Runtime.evaluate",
		"params": map[string]any{"expression": expr, "returnByValue": true, "awaitPromise": true},
	}); err != nil {
		return "", err
	}
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return "", err
		}
		var msg struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &msg) != nil || msg.ID != 1 {
			continue
		}
		if msg.Error != nil {
			return "", fmt.Errorf("cdp: %s", msg.Error.Message)
		}
		var r struct {
			Result struct {
				Value json.RawMessage `json:"value"`
			} `json:"result"`
			ExceptionDetails *struct {
				Text string `json:"text"`
			} `json:"exceptionDetails"`
		}
		if json.Unmarshal(msg.Result, &r) != nil {
			return "", fmt.Errorf("cdp: bad result")
		}
		if r.ExceptionDetails != nil {
			return "", fmt.Errorf("page script: %s", r.ExceptionDetails.Text)
		}
		var out string
		if json.Unmarshal(r.Result.Value, &out) == nil {
			return out, nil
		}
		return string(r.Result.Value), nil
	}
}

// credentialFillJS builds the login-form autofill script. Credentials are
// embedded as JSON string literals (no interpolation of raw text).
func credentialFillJS(user, pass string) string {
	u, _ := json.Marshal(user)
	p, _ := json.Marshal(pass)
	return fmt.Sprintf(`(function(){
  var user=%s, pwd=%s;
  function vis(el){if(!el)return false;var r=el.getBoundingClientRect();return r.width>0&&r.height>0;}
  function set(el,v){try{el.focus({preventScroll:true});}catch(e){}var proto=el.tagName==='TEXTAREA'?window.HTMLTextAreaElement.prototype:window.HTMLInputElement.prototype;var d=Object.getOwnPropertyDescriptor(proto,'value');if(d&&d.set){d.set.call(el,v)}else{el.value=v}el.dispatchEvent(new Event('input',{bubbles:true}));el.dispatchEvent(new Event('change',{bubbles:true}));}
  var pass=null, pw=document.querySelectorAll('input[type=password]');
  for(var i=0;i<pw.length;i++){if(vis(pw[i])){pass=pw[i];break;}}
  if(!pass)return 'none';
  if(pwd && pwd!=='' && pass.value===''){set(pass,pwd);}
  if(user && user!==''){
    var inputs=document.querySelectorAll('input'), best=null;
    for(var j=0;j<inputs.length;j++){var el=inputs[j], t=(el.type||'text').toLowerCase();if(t==='password'||t==='hidden'||t==='checkbox'||t==='radio'||t==='submit'||t==='button'||!vis(el))continue;if(el.compareDocumentPosition(pass)&Node.DOCUMENT_POSITION_FOLLOWING){best=el;}}
    if(!best){for(var k=0;k<inputs.length;k++){var e2=inputs[k], t2=(e2.type||'text').toLowerCase();if(t2!=='password'&&t2!=='hidden'&&t2!=='checkbox'&&t2!=='radio'&&t2!=='submit'&&t2!=='button'&&vis(e2)){best=e2;break;}}}
    if(best && best.value===''){set(best,user);}
  }
  return pass.value===''?'wait':'filled';
})()`, string(u), string(p))
}

// ── helpers ─────────────────────────────────────────────────────────

func browserExecutable() (string, error) {
	exists := func(p string) bool {
		st, err := os.Stat(p)
		return err == nil && !st.IsDir()
	}
	var paths []string
	switch runtime.GOOS {
	case "windows":
		// Edge is the default; Chrome/Chromium cover machines where Edge is
		// absent or only a per-user (LocalAppData) install exists.
		for _, rel := range []string{
			filepath.Join("Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join("Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join("Chromium", "Application", "chrome.exe"),
		} {
			for _, root := range []string{
				os.Getenv("ProgramFiles(x86)"),
				os.Getenv("ProgramFiles"),
				os.Getenv("LOCALAPPDATA"),
			} {
				if root != "" {
					paths = append(paths, filepath.Join(root, rel))
				}
			}
		}
	case "darwin":
		paths = append(paths,
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		)
	default:
		paths = append(paths,
			"/usr/bin/microsoft-edge", "/usr/bin/google-chrome",
			"/usr/bin/chromium", "/usr/bin/chromium-browser", "/snap/bin/chromium",
		)
	}
	for _, p := range paths {
		if exists(p) {
			return p, nil
		}
	}
	for _, name := range []string{"msedge", "microsoft-edge", "google-chrome", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("no browser found (install Microsoft Edge or Chrome)")
}

// BrowserExecutablePath exposes standalone-browser discovery for dependency
// diagnostics (the missing-dependency banner). Returns the resolved executable
// path, or an error describing what to install.
func BrowserExecutablePath() (string, error) { return browserExecutable() }

func browserProfileDir(connID string) string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	if connID == "" {
		connID = "default"
	}
	safe := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, connID)
	return filepath.Join(base, "TIMDFT", "browser-profiles", safe)
}

func freeLocalPort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func killBrowserProcess(pid int) {
	if pid <= 0 {
		return
	}
	if runtime.GOOS == "windows" {
		if err := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F").Run(); err == nil {
			return
		}
	}
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
}

// probeBrowser checks that the start address answers over HTTP(S), when one is
// configured (self-signed certificates accepted). With no start address the
// browser simply opens to its address bar, so there is nothing to probe.
func probeBrowser(config ConnectionConfig) (string, error) {
	target := BrowserURL(config)
	if target == "" {
		return "browser: opens a browser window; type the device address in its address bar", nil
	}
	client := &http.Client{
		Timeout: 8 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	resp, err := client.Get(target)
	if err != nil {
		return "", fmt.Errorf("browser: %w", err)
	}
	resp.Body.Close()
	return fmt.Sprintf("browser: %s reachable (HTTP %d)", target, resp.StatusCode), nil
}
