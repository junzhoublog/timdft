package main

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/junzhoublog/timdft/backend/log"
	"github.com/junzhoublog/timdft/backend/mcp"
	"github.com/junzhoublog/timdft/backend/store"
)

var (
	wiresharkOnce        sync.Once
	wiresharkPollStarted atomic.Bool
)

// wiresharkMCPPath resolves the runtime-managed stdio helper. The override is
// useful for development and tests; production extracts the embedded helper.
func (a *App) wiresharkMCPPath() string {
	if p := os.Getenv("TIMDFT_WIRESHARK_MCP_PATH"); p != "" {
		return p
	}
	if p := a.ensureWiresharkHelper(); p != "" {
		return p
	}
	exe, err := os.Executable()
	if err != nil {
		return "wireshark-mcp.exe"
	}
	return filepath.Join(filepath.Dir(exe), "wireshark-mcp.exe")
}

// ensureWiresharkClient registers the external helper and starts one bounded
// bridge poll, mirroring ensurePlaywrightClient without downloading Wireshark.
func (a *App) ensureWiresharkClient() {
	wiresharkOnce.Do(a.refreshWiresharkRegistration)
	if wiresharkPollStarted.CompareAndSwap(false, true) {
		go func() {
			for i := 0; i < 90; i++ {
				if a.tryBridgeWireshark() {
					return
				}
				time.Sleep(time.Second)
			}
		}()
	}
}

func (a *App) refreshWiresharkRegistration() {
	if a.mcpClientStore == nil {
		return
	}
	command := a.wiresharkMCPPath()
	if cfgs, err := a.mcpClientStore.Load(); err == nil {
		for _, c := range cfgs {
			if c.Name == "wireshark" && c.Command == command && c.Transport == store.MCPTransportStdio && c.Enabled && len(c.Args) == 0 {
				return
			}
		}
	}
	cfg := store.MCPClientConfig{
		Name:      "wireshark",
		Transport: store.MCPTransportStdio,
		Command:   command,
		Enabled:   true,
	}
	if err := a.SaveMCPClient(cfg); err != nil {
		log.Writef("wireshark mcp client register: %v", err)
	}
}

// tryBridgeWireshark re-exposes the helper's tools on the TIMDFT MCP endpoint,
// preserving the external wireshark_* names while the built-in AI uses
// mcp__wireshark__*, exactly like the Playwright bridge.
func (a *App) tryBridgeWireshark() bool {
	if a.mcpServer == nil || !a.mcpServer.Running() {
		return false
	}
	mgr := a.ensureMCPClient()
	var specs []mcp.RemoteToolSpec
	for _, t := range mgr.ListTools() {
		if t.Server == "wireshark" {
			specs = append(specs, mcp.RemoteToolSpec{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema})
		}
	}
	if len(specs) == 0 {
		return false
	}
	a.ensureMCPServer().BridgeRemoteTools("wireshark_", specs, func(ctx context.Context, name string, args map[string]any) (string, error) {
		return a.ensureMCPClient().CallTool(ctx, "mcp__wireshark__"+name, args)
	})
	return true
}
