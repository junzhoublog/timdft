package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/junzhoublog/timdft/backend/cdpbridge"
	"github.com/junzhoublog/timdft/backend/log"
	"github.com/junzhoublog/timdft/backend/mcp"
	"github.com/junzhoublog/timdft/backend/session"
	"github.com/junzhoublog/timdft/backend/store"
	"github.com/junzhoublog/timdft/backend/webviewembed"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Built-in AI ↔ browser wiring.
//
// The AI panel consumes external MCP servers through mcpclient.Manager. We
// register an IN-PROCESS MCP session with it so the same browser tools that
// external agents use over HTTP are available to the built-in AI chat as
// mcp__timdft__browser_* (plus list_sessions) — no MCP listener, token or
// external process required. The human opens a browser connection (a real
// browser window with an address bar) and then simply talks to the AI.

// internalBrowserPolicy keeps read-only browsing prompt-free for the built-in
// AI even when the external MCP endpoint is set to confirm every command.
// Write and dangerous actions still follow the configured approval policy.
func (a *App) internalBrowserPolicy() mcp.Policy {
	if p := a.mcpPolicy(); p != mcp.PolicyConfirmAll {
		return p
	}
	return mcp.PolicyConfirmWrite
}

func (a *App) registerBuiltinBrowserTools() error {
	env := a.mcpEnv()
	env.Policy = a.internalBrowserPolicy
	srv := mcp.NewServer(env)
	toolServer := srv.InternalToolServer()

	st, ct := sdkmcp.NewInMemoryTransports()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := toolServer.Connect(ctx, st, nil); err != nil {
		return err
	}
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "timdft-builtin-ai", Version: "1.0.0"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		return err
	}
	return a.ensureMCPClient().RegisterSession("timdft", cs)
}

// ensureBuiltinBrowserTools registers the in-process browser toolset once.
func (a *App) ensureBuiltinBrowserTools() {
	if serverMode {
		return
	}
	a.internalBrowserOnce.Do(func() {
		if err := a.registerBuiltinBrowserTools(); err != nil {
			log.Writef("builtin browser tools: %v", err)
		}
	})
}

// ── Embedded browser tab bindings (Windows) ─────────────────────────

func (a *App) browserSession(sessionID string) (*session.BrowserSession, error) {
	if a.sessionManager == nil {
		return nil, fmt.Errorf("session manager not initialized")
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return nil, fmt.Errorf("session %s not found", sessionID)
	}
	b, ok := s.(*session.BrowserSession)
	if !ok {
		return nil, fmt.Errorf("session %s is not a browser session", sessionID)
	}
	return b, nil
}

// BrowserEmbedRect shows the device-browser view at the rectangle reported by
// the tab content area (physical pixels relative to the app window's client
// area). A zero or negative size hides the view (tab switched away) while the
// browser keeps running.
func (a *App) BrowserEmbedRect(sessionID string, x, y, w, h int) error {
	b, err := a.browserSession(sessionID)
	if err != nil {
		return err
	}
	parent := uintptr(0)
	if a.window != nil {
		parent = uintptr(a.window.NativeWindow())
	}
	return b.EmbedIn(parent, x, y, w, h)
}

// BrowserUnembed moves the browser window back out to a normal desktop window.
func (a *App) BrowserUnembed(sessionID string) error {
	b, err := a.browserSession(sessionID)
	if err != nil {
		return err
	}
	return b.Unembed()
}

// BrowserReload reloads the device page in the browser window.
func (a *App) BrowserReload(sessionID string) error {
	b, err := a.browserSession(sessionID)
	if err != nil {
		return err
	}
	return b.Reload()
}

// BrowserNavigate loads a URL from the TIMDFT tab's own address bar.
func (a *App) BrowserNavigate(sessionID, url string) error {
	b, err := a.browserSession(sessionID)
	if err != nil {
		return err
	}
	return b.Navigate(url)
}

// BrowserCurrentURL reports the page's current address for the tab address bar.
func (a *App) BrowserCurrentURL(sessionID string) string {
	b, err := a.browserSession(sessionID)
	if err != nil {
		return ""
	}
	return b.CurrentURL()
}

// RegisterEmbeddedBrowser registers a session attached to the TIMDFT WebView2's
// CDP port (no external browser launched), so the embedded iframe becomes the
// controllable target for the built-in AI / MCP browser_* tools. Only registers
// when the WebView2 actually exposes a reachable DevTools endpoint; otherwise
// returns an error and the caller falls back to the external controllable window.
func (a *App) RegisterEmbeddedBrowser() (string, error) {
	if a.webviewCDPPort <= 0 {
		return "", fmt.Errorf("webview CDP port unavailable")
	}
	if !webviewCDPReachable(a.webviewCDPPort) {
		return "", fmt.Errorf("webview CDP not exposed; use the external controllable window")
	}
	if a.sessionManager == nil {
		return "", fmt.Errorf("session manager not initialized")
	}
	id := "embedded-" + uuid.New().String()
	a.sessionManager.Add(session.NewEmbeddedBrowserSession(id, a.webviewCDPPort))
	return id, nil
}

// webviewCDPReachable probes the WebView2 DevTools endpoint.
func webviewCDPReachable(port int) bool {
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/json/version", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var v struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if json.NewDecoder(resp.Body).Decode(&v) != nil {
		return false
	}
	return v.WebSocketDebuggerURL != ""
}

// ensureCDPProxy starts a fixed-port local proxy (9222+) forwarding to the
// active browser's CDP port, giving @playwright/mcp a stable --cdp-endpoint.
func (a *App) ensureCDPProxy() *cdpbridge.Proxy {
	a.cdpProxyOnce.Do(func() {
		for port := 9222; port <= 9232; port++ {
			if p := cdpbridge.Start(port); p != nil {
				a.cdpProxy = p
				return
			}
		}
	})
	return a.cdpProxy
}

// ensurePlaywrightClient registers @playwright/mcp as an MCP client pointed at
// the fixed CDP proxy, so the built-in AI gains the full Playwright toolset on
// the same (logged-in) browser window.
func (a *App) ensurePlaywrightClient() {
	a.playwrightOnce.Do(func() {
		a.refreshPlaywrightRegistration()
		if _, _, ok := a.bundledNode(); ok {
			// Silent background fetch of @playwright/mcp + Chromium kernel
			// (bundled node+npm used; no user prompt).
			a.startPlaywrightProvision()
		}
	})
	// The stdio client connects asynchronously; once its tools are discovered,
	// bridge them onto the TIMDFT MCP server so external agents also get the
	// full Playwright toolset. Poll until bridged (covers startup + restart).
	// Only one poll goroutine ever runs (ensurePlaywrightClient is called on
	// every browser tool call; spawning a 90s goroutine each time would leak).
	if playwrightPollStarted.CompareAndSwap(false, true) {
		go func() {
			for i := 0; i < 90; i++ {
				if a.tryBridgePlaywright() {
					return
				}
				time.Sleep(time.Second)
			}
		}()
	}
}

// refreshPlaywrightRegistration (re)writes the "playwright" MCP client config
// when it doesn't already match the resolved command/args. Idempotent; called
// at first use and again after background provisioning so the client connects
// with the bundled node + fetched cli.js (or npx fallback in dev builds).
func (a *App) refreshPlaywrightRegistration() {
	proxy := a.ensureCDPProxy()
	if proxy == nil || a.mcpClientStore == nil {
		return
	}
	endpoint := fmt.Sprintf("http://127.0.0.1:%d", proxy.Port())
	var command string
	var args []string
	if node, _, ok := a.bundledNode(); ok {
		_, cli, _, _ := a.playwrightPaths()
		command = node
		args = []string{cli, "--cdp-endpoint", endpoint}
	} else {
		npx, err := exec.LookPath("npx")
		if err != nil {
			npx = "npx"
		}
		command = npx
		args = []string{"-y", "@playwright/mcp@latest", "--cdp-endpoint", endpoint}
	}
	if cfgs, err := a.mcpClientStore.Load(); err == nil {
		for _, c := range cfgs {
			if c.Name != "playwright" || c.Command != command || len(c.Args) != len(args) {
				continue
			}
			match := true
			for i := range args {
				if c.Args[i] != args[i] {
					match = false
					break
				}
			}
			if match {
				return // already configured
			}
		}
	}
	cfg := store.MCPClientConfig{
		Name:      "playwright",
		Transport: store.MCPTransportStdio,
		Command:   command,
		Args:      args,
		Enabled:   true,
	}
	if err := a.SaveMCPClient(cfg); err != nil {
		log.Writef("playwright mcp client register: %v", err)
	}
}

// tryBridgePlaywright re-exposes the internal Playwright client's tools on the
// TIMDFT MCP server (prefix playwright_) for external agents. Returns true once
// at least one tool is bridged.
func (a *App) tryBridgePlaywright() bool {
	mgr := a.ensureMCPClient()
	var specs []mcp.RemoteToolSpec
	for _, t := range mgr.ListTools() {
		if t.Server == "playwright" {
			specs = append(specs, mcp.RemoteToolSpec{Name: t.Name, Description: t.Description})
		}
	}
	if len(specs) == 0 {
		return false
	}
	a.ensureMCPServer().BridgeRemoteTools("playwright_", specs, func(ctx context.Context, name string, args map[string]any) (string, error) {
		return a.ensureMCPClient().CallTool(ctx, "mcp__playwright__"+name, args)
	})
	return true
}

// ── Embedded WebView2 child control (smooth + full-featured) ─────────

type embeddedEntry struct {
	view      *webviewembed.View
	sessionID string
}

var embeddedViews = struct {
	sync.Mutex
	m map[string]*embeddedEntry
}{m: map[string]*embeddedEntry{}}

// playwrightPollStarted guards a single bridge-poll goroutine.
var playwrightPollStarted atomic.Bool

func freeLoopbackPort() int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0
	}
	p := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return p
}

// EmbeddedWebviewAttach creates (or reuses) a WebView2 child control for the
// panel at the given physical-pixel rect, registers a CDP-attached browser
// session, and optionally navigates. Returns the session id for AI/MCP tools.
func (a *App) EmbeddedWebviewAttach(panelID string, x, y, w, h int, url string) (string, error) {
	if a.window == nil || a.sessionManager == nil {
		return "", fmt.Errorf("app not ready")
	}
	embeddedViews.Lock()
	defer embeddedViews.Unlock()
	if e, ok := embeddedViews.m[panelID]; ok {
		e.view.SetRect(x, y, w, h)
		e.view.Show()
		if url != "" {
			e.view.Navigate(url)
		}
		return e.sessionID, nil
	}
	port := freeLoopbackPort()
	if port == 0 {
		return "", fmt.Errorf("no free CDP port")
	}
	profile := filepath.Join(a.dataDir, "browser-profiles", "emb-"+panelID)
	parent := uintptr(a.window.NativeWindow())
	v, err := webviewembed.Create(parent, x, y, w, h, profile, port)
	if err != nil {
		return "", err
	}
	id := "embedded-" + uuid.New().String()
	a.sessionManager.Add(session.NewEmbeddedBrowserSession(id, port))
	embeddedViews.m[panelID] = &embeddedEntry{view: v, sessionID: id}
	if p := a.ensureCDPProxy(); p != nil {
		p.SetTarget(port)
	}
	a.ensurePlaywrightClient()
	if url != "" {
		v.Navigate(url)
	}
	return id, nil
}

// EmbeddedWebviewRect repositions/resizes the panel's embedded control.
func (a *App) EmbeddedWebviewRect(panelID string, x, y, w, h int) {
	embeddedViews.Lock()
	e := embeddedViews.m[panelID]
	embeddedViews.Unlock()
	if e != nil {
		e.view.SetRect(x, y, w, h)
	}
}

// EmbeddedWebviewNavigate loads a URL in the panel's embedded control.
func (a *App) EmbeddedWebviewNavigate(panelID, url string) {
	embeddedViews.Lock()
	e := embeddedViews.m[panelID]
	embeddedViews.Unlock()
	if e != nil {
		e.view.Navigate(url)
	}
}

// EmbeddedWebviewShow shows/hides the control on tab switch.
func (a *App) EmbeddedWebviewShow(panelID string, show bool) {
	embeddedViews.Lock()
	e := embeddedViews.m[panelID]
	embeddedViews.Unlock()
	if e != nil {
		if show {
			e.view.Show()
		} else {
			e.view.Hide()
		}
	}
}

// EmbeddedWebviewSnapshot returns a freeze-frame PNG data URL of the panel's
// embedded browser, shown in the browser area while main-webview overlays
// (menus/dialogs) are open so the page stays visible under them.
func (a *App) EmbeddedWebviewSnapshot(panelID string) (string, error) {
	embeddedViews.Lock()
	e := embeddedViews.m[panelID]
	embeddedViews.Unlock()
	if e == nil {
		return "", fmt.Errorf("no embedded view for panel %s", panelID)
	}
	return e.view.SnapshotDataURL()
}

// EmbeddedWebviewDestroy tears down the panel's control and session.
func (a *App) EmbeddedWebviewDestroy(panelID string) {
	embeddedViews.Lock()
	e := embeddedViews.m[panelID]
	delete(embeddedViews.m, panelID)
	embeddedViews.Unlock()
	if e != nil {
		e.view.Destroy()
		if a.sessionManager != nil {
			_ = a.sessionManager.Close(e.sessionID)
		}
	}
}