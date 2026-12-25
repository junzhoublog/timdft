package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWiresharkHelperExtractedToRuntime(t *testing.T) {
	t.Setenv("TIMDFT_WIRESHARK_MCP_PATH", "")
	a := &App{dataDir: t.TempDir()}
	p := a.wiresharkMCPPath()
	if !strings.Contains(p, filepath.Join("runtime", "wireshark-mcp")) {
		t.Fatalf("helper path is not runtime-managed: %s", p)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("embedded helper was not extracted: %v", err)
	}
}
