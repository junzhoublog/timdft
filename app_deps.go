package main

import (
	"os/exec"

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

	// Node: bundled with the installer (offline). Dev builds fall back to npx.
	if _, _, ok := a.bundledNode(); ok {
		items = append(items, DepItem{Key: "node", OK: true, Detail: "bundled"})
	} else if p, err := exec.LookPath("npx"); err == nil {
		items = append(items, DepItem{Key: "node", OK: true, Detail: p})
	} else {
		items = append(items, DepItem{Key: "node", OK: false, Detail: err.Error()})
	}

	// @playwright/mcp: fetched silently on first use (bundled node+npm) — never
	// prompt the user; report as managed/OK.
	items = append(items, DepItem{Key: "playwright", OK: true, Detail: "auto-fetched on first use"})

	// Chromium kernel: fetched silently on first use by Playwright — same.
	items = append(items, DepItem{Key: "browser", OK: true, Detail: "auto-fetched on first use"})

	// WebView2 Evergreen Runtime for the embedded child control.
	items = append(items, DepItem{Key: "webview2", OK: webviewembed.RuntimeAvailable()})

	return DependencyStatus{Items: items}
}