package main

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/junzhoublog/timdft/backend/log"
)

const (
	playwrightMcpVersion = "0.0.88"
	playwrightVersion    = "1.66.1"
)

var (
	provMu      sync.Mutex
	provStarted bool
)

// playwrightPaths returns the data-dir locations for @playwright/mcp and the
// Playwright browser kernel (kept under dataDir/runtime so the install is
// self-contained and removable).
func (a *App) playwrightPaths() (pwRoot, cli, playwrightCli, browsersDir string) {
	pwRoot = filepath.Join(a.dataDir, "runtime", "playwright-mcp")
	cli = filepath.Join(pwRoot, "node_modules", "@playwright", "mcp", "cli.js")
	playwrightCli = filepath.Join(pwRoot, "node_modules", "playwright", "cli.js")
	browsersDir = filepath.Join(a.dataDir, "runtime", "ms-playwright")
	return
}

// startPlaywrightProvision kicks off (once) the background silent fetch of
// @playwright/mcp (+stable playwright/playwright-core) and, separately, the
// Chromium kernel, using the bundled node+npm. No UI prompt; failures only
// logged and retried on a later call. The MCP client is reconnected as soon as
// the (small) package install finishes — the (large) Chromium download runs
// after, so Playwright tools are usable while it downloads.
func (a *App) startPlaywrightProvision() {
	node, npmCli, ok := a.bundledNode()
	if !ok || a.dataDir == "" {
		return
	}
	provMu.Lock()
	if provStarted {
		provMu.Unlock()
		return
	}
	provStarted = true
	provMu.Unlock()

	go func() {
		log.Writef("playwright provision: starting (silent background fetch)")
		a.provisionMcp(node, npmCli)
		// cli.js may now exist: re-evaluate config and retry the failed client
		// slot (ensureConn drops a stale failed conn and redials).
		a.refreshPlaywrightRegistration()
		if mgr := a.ensureMCPClient(); mgr != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			mgr.Reload(ctx)
			cancel()
		}
		a.tryBridgePlaywright()
		// Large Chromium kernel download, after the client is connected.
		go a.provisionChromium(node)
	}()
}

// provisionMcp installs @playwright/mcp + stable playwright/playwright-core
// into dataDir/runtime/playwright-mcp (small, synchronous).
func (a *App) provisionMcp(node, npmCli string) {
	pwRoot, cli, _, browsers := a.playwrightPaths()
	if runtimeFileExists(cli) {
		return
	}
	if !runtimeFileExists(npmCli) {
		log.Writef("playwright provision: bundled npm-cli.js missing at %s", npmCli)
		return
	}
	env := append(os.Environ(),
		"PLAYWRIGHT_BROWSERS_PATH="+browsers,
		"PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1")
	args := []string{
		npmCli, "install", "--prefix", pwRoot,
		"@playwright/mcp@" + playwrightMcpVersion,
		"playwright@" + playwrightVersion,
		"playwright-core@" + playwrightVersion,
		"--no-audit", "--no-fund", "--loglevel=error",
	}
	if out, err := runProvisionCmd(node, env, args, 8*time.Minute); err != nil {
		log.Writef("playwright provision: npm install failed: %v: %s", err, out)
		return
	}
	log.Writef("playwright provision: @playwright/mcp installed")
}

// provisionChromium fetches the Playwright Chromium kernel into
// dataDir/runtime/ms-playwright (large, background).
func (a *App) provisionChromium(node string) {
	// 内嵌 WebView2 的 CDP 端点已可满足 playwright_* 工具（F3）：不再后台
	// 下载 316MB Chromium，避免受限网络下反复失败/耗时。仅无内嵌窗口
	// （server/headless）时才需要独立内核。
	if !serverMode && a.window != nil {
		// 清掉历史失败下载留下的 .links/__dirlock 残留（R4 收尾）。
		_, _, _, browsers := a.playwrightPaths()
		_ = os.RemoveAll(filepath.Join(browsers, ".links"))
		_ = os.RemoveAll(filepath.Join(browsers, "__dirlock"))
		log.Writef("playwright provision: chromium skipped (embedded WebView2 CDP)")
		return
	}
	_, _, pwCli, browsers := a.playwrightPaths()
	if !runtimeFileExists(pwCli) || chromiumInstalled(browsers) {
		return
	}
	env := append(os.Environ(), "PLAYWRIGHT_BROWSERS_PATH="+browsers)
	if out, err := runProvisionCmd(node, env, []string{pwCli, "install", "chromium"}, 20*time.Minute); err != nil {
		log.Writef("playwright provision: chromium install failed: %v: %s", err, out)
	} else {
		log.Writef("playwright provision: chromium installed")
	}
}

// chromiumInstalled reports whether a Playwright chromium-* build exists in
// the browsers dir.
func chromiumInstalled(browsersDir string) bool {
	entries, err := os.ReadDir(browsersDir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() && len(e.Name()) >= 8 && e.Name()[:8] == "chromium" {
			return true
		}
	}
	return false
}