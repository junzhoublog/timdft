package main

import (
	"embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/junzhoublog/timdft/backend/log"
)

// The runtime/ folder is populated by package.ps1 with node.exe and the
// @playwright/mcp package tree. In dev builds it holds only .gitkeep, so the
// payload is empty and ensurePlaywrightClient falls back to npx.
//
//go:embed all:runtime
var bundledRuntimeFS embed.FS

var errNoBundledRuntime = errors.New("no bundled runtime payload")

var (
	runtimeOnce sync.Once
	runtimeRoot string
	runtimeErr  error
)

// bundledPlaywrightRuntime extracts the embedded Node.js + @playwright/mcp
// runtime into the data dir (once per app version) and returns the node
// executable and the @playwright/mcp CLI entry. The full Playwright toolset
// then works offline — no Node install and no npx/npm download on the user's
// machine. ok=false when the binary was built without the payload (dev).
func (a *App) bundledPlaywrightRuntime() (nodePath, cliPath string, ok bool) {
	root, err := a.extractBundledRuntime()
	if err != nil {
		if !errors.Is(err, errNoBundledRuntime) {
			log.Writef("bundled runtime: %v", err)
		}
		return "", "", false
	}
	nodePath = filepath.Join(root, "node", "node.exe")
	cliPath = filepath.Join(root, "playwright-mcp", "node_modules", "@playwright", "mcp", "cli.js")
	if !runtimeFileExists(nodePath) || !runtimeFileExists(cliPath) {
		return "", "", false
	}
	return nodePath, cliPath, true
}

func (a *App) extractBundledRuntime() (string, error) {
	runtimeOnce.Do(func() { runtimeRoot, runtimeErr = a.doExtractBundledRuntime() })
	return runtimeRoot, runtimeErr
}

func (a *App) doExtractBundledRuntime() (string, error) {
	hasPayload := false
	_ = fs.WalkDir(bundledRuntimeFS, "runtime", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && filepath.Base(p) != ".gitkeep" {
			hasPayload = true
		}
		return nil
	})
	if !hasPayload {
		return "", errNoBundledRuntime
	}

	root := filepath.Join(a.dataDir, "runtime")
	marker := filepath.Join(root, ".version")
	if b, err := os.ReadFile(marker); err == nil && string(b) == Version {
		return root, nil // already extracted for this version
	}
	if err := os.RemoveAll(root); err != nil {
		return "", err
	}
	err := fs.WalkDir(bundledRuntimeFS, "runtime", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(p, "runtime"), "/")
		if rel == "" || rel == ".gitkeep" {
			return nil
		}
		dst := filepath.Join(root, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		data, err := bundledRuntimeFS.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o644)
	})
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	_ = os.WriteFile(marker, []byte(Version), 0o644)
	return root, nil
}

func runtimeFileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}