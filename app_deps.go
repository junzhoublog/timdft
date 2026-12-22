package main

import (
	"os/exec"

	"github.com/junzhoublog/timdft/backend/session"
	"github.com/junzhoublog/timdft/backend/webviewembed"
)

// DepItem is one runtime-dependency probe result for the missing-dependency
// banner (browser tab + MCP settings).
type DepItem struct {
	Key    string `json:"key"` // node | playwright | browser | webview2
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// DependencyStatus is the probe snapshot consumed by DependencyBanner.vue.
type DependencyStatus struct {
	Items []DepItem `json:"items"`
}

// GetDependencyStatus probes the runtime dependencies that gate the browser /
// Playwright experience so the UI can show a visible banner with per-category
// install guidance instead of failing silently (missing npx / @playwright/mcp
// / browser kernel / WebView2 runtime previously only logged or blanked).
func (a *App) GetDependencyStatus() DependencyStatus {
	items := make([]DepItem, 0, 4)

	// Node.js / npx: required to launch @playwright/mcp.
	nodeOK := false
	if p, err := exec.LookPath("npx"); err == nil {
		nodeOK = true
		items = append(items, DepItem{Key: "node", OK: true, Detail: p})
	} else {
		items = append(items, DepItem{Key: "node", OK: false, Detail: err.Error()})
	}

	// @playwright/mcp internal client. Before any browser is opened the client
	// is not registered yet; that is "pending", not "missing" — it only counts
	// as missing when npx is absent or a registered client failed to connect.
	pw := DepItem{Key: "playwright", OK: nodeOK}
	if a.mcpClientStore != nil {
		cfgs, _ := a.mcpClientStore.Load()
		mgr := a.ensureMCPClient()
		for _, row := range mgr.Statuses(cfgs) {
			if row.Name != "playwright" {
				continue
			}
			pw.OK = row.Connected && row.Tools > 0
			pw.Detail = row.Error
			if pw.OK {
				pw.Detail = ""
			}
			break
		}
	}
	items = append(items, pw)

	// Standalone browser kernel (Edge/Chrome/Chromium) for window + CDP.
	if p, err := session.BrowserExecutablePath(); err == nil {
		items = append(items, DepItem{Key: "browser", OK: true, Detail: p})
	} else {
		items = append(items, DepItem{Key: "browser", OK: false, Detail: err.Error()})
	}

	// WebView2 Evergreen Runtime for the embedded child control.
	items = append(items, DepItem{Key: "webview2", OK: webviewembed.RuntimeAvailable()})

	return DependencyStatus{Items: items}
}