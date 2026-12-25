package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/junzhoublog/timdft/backend/log"
)

// The helper ships inside TIMDFT like the bundled Node runtime, but still runs
// as a separate stdio process. It is extracted on first use into the data dir.
//
//go:embed all:build/wireshark-mcp
var wiresharkHelperFS embed.FS

const wiresharkHelperEmbedPath = "build/wireshark-mcp/wireshark-mcp.exe"

var wiresharkHelperMu sync.Mutex

// ensureWiresharkHelper materializes the embedded helper under a content-hash
// name so an older running helper is never overwritten in place.
func (a *App) ensureWiresharkHelper() string {
	if a.dataDir == "" {
		return ""
	}
	data, err := fs.ReadFile(wiresharkHelperFS, wiresharkHelperEmbedPath)
	if err != nil || len(data) == 0 {
		return ""
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	root := filepath.Join(a.dataDir, "runtime", "wireshark-mcp")
	target := filepath.Join(root, "wireshark-mcp-"+hash[:12]+".exe")
	marker := filepath.Join(root, ".version")

	wiresharkHelperMu.Lock()
	defer wiresharkHelperMu.Unlock()
	if b, err := os.ReadFile(marker); err == nil && string(b) == hash {
		if st, err := os.Stat(target); err == nil && !st.IsDir() {
			return target
		}
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		log.Writef("wireshark helper runtime: %v", err)
		return ""
	}
	tmp := target + ".tmp"
	_ = os.Remove(tmp)
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		log.Writef("wireshark helper extract: %v", err)
		return ""
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		log.Writef("wireshark helper install: %v", err)
		return ""
	}
	_ = os.WriteFile(marker, []byte(hash), 0o644)
	return target
}
