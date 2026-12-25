package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junzhoublog/timdft/backend/mcp"
	"github.com/junzhoublog/timdft/backend/mcpclient"
	"github.com/junzhoublog/timdft/backend/store"
	"github.com/junzhoublog/timdft/backend/wireshark"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRefreshWiresharkRegistration(t *testing.T) {
	a := &App{dataDir: t.TempDir()}
	t.Setenv("TIMDFT_WIRESHARK_MCP_PATH", `C:\test\wireshark-mcp.exe`)
	a.ensureMCPClient()
	a.refreshWiresharkRegistration()
	cfgs, err := a.mcpClientStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfgs) != 1 {
		t.Fatalf("configs = %+v", cfgs)
	}
	cfg := cfgs[0]
	if cfg.Name != "wireshark" || cfg.Command != `C:\test\wireshark-mcp.exe` || cfg.Transport != store.MCPTransportStdio || !cfg.Enabled || len(cfg.Args) != 0 {
		t.Fatalf("wireshark config = %+v", cfg)
	}
}

func TestWiresharkBridgeInternalAndExternalTools(t *testing.T) {
	t.Setenv("TIMDFT_TSHARK_PATH", filepath.Join(t.TempDir(), "not-installed.exe"))
	a := &App{dataDir: t.TempDir()}

	toolServer := mcp.NewServer(mcp.Env{Wireshark: wireshark.NewService()}).WiresharkToolServer()
	st, ct := sdkmcp.NewInMemoryTransports()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := toolServer.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "bridge-test", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	if err := a.ensureMCPClient().RegisterSession("wireshark", cs); err != nil {
		t.Fatal(err)
	}
	if err := a.ensureMCPServer().Start(0, false); err != nil {
		t.Fatal(err)
	}
	defer a.ensureMCPServer().Stop()
	const token = "audit-token"
	a.ensureMCPServer().SetTokens(map[string]mcp.TokenInfo{mcp.HashToken(token): {Name: "audit"}})
	if !a.tryBridgeWireshark() {
		t.Fatal("wireshark bridge did not register")
	}

	internal := a.ensureMCPClient().ListTools()
	if len(internal) != 12 {
		t.Fatalf("internal tools = %d, want 12", len(internal))
	}
	for _, tool := range internal {
		if !strings.HasPrefix(tool.QualifiedName, "mcp__wireshark__") {
			t.Errorf("unexpected built-in AI tool name: %s", tool.QualifiedName)
		}
	}

	external := mcpclient.NewManager(store.NewMCPClientStore(t.TempDir()))
	cfg := store.MCPClientConfig{
		Name:      "external-test",
		Transport: store.MCPTransportStreamableHTTP,
		URL:       fmt.Sprintf("http://127.0.0.1:%d/mcp", a.ensureMCPServer().Port()),
		Headers:   map[string]string{"Authorization": "Bearer " + token},
	}
	tools, err := external.TestConnection(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, tool := range tools {
		if strings.HasPrefix(tool.Name, "wireshark_") {
			found++
		}
	}
	if found != 12 {
		t.Fatalf("external wireshark tools = %d, want 12", found)
	}

	// Re-bridging after an MCP restart must restore the same tools on the new SDK server.
	a.ensureMCPServer().Stop()
	if err := a.ensureMCPServer().Start(0, false); err != nil {
		t.Fatal(err)
	}
	if !a.tryBridgeWireshark() {
		t.Fatal("wireshark bridge was not restored after MCP restart")
	}
	cfg.URL = fmt.Sprintf("http://127.0.0.1:%d/mcp", a.ensureMCPServer().Port())
	tools, err = external.TestConnection(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	found = 0
	for _, tool := range tools {
		if strings.HasPrefix(tool.Name, "wireshark_") {
			found++
		}
	}
	if found != 12 {
		t.Fatalf("wireshark tools after MCP restart = %d, want 12", found)
	}
}

// TestWiresharkStdioProcess is an opt-in integration check with the real helper
// binary. Set TIMDFT_WIRESHARK_MCP_PATH to the freshly built executable.
func TestWiresharkStdioProcess(t *testing.T) {
	if os.Getenv("TIMDFT_WIRESHARK_MCP_PATH") == "" {
		t.Skip("set TIMDFT_WIRESHARK_MCP_PATH to the helper binary for stdio integration")
	}
	t.Setenv("TIMDFT_TSHARK_PATH", filepath.Join(t.TempDir(), "not-installed.exe"))
	a := &App{dataDir: t.TempDir()}
	defer a.ensureMCPClient().CloseAll()
	a.refreshWiresharkRegistration()
	var tools []mcpclient.DiscoveredTool
	var err error
	deadline := time.Now().Add(10 * time.Second)
	for {
		tools, err = a.ListMCPTools()
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, tool := range tools {
			if tool.Server == "wireshark" {
				count++
			}
		}
		if count == 12 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("stdio wireshark tools = %d, want 12 (all=%d)", count, len(tools))
		}
		time.Sleep(100 * time.Millisecond)
	}
	out, err := a.CallMCPTool("mcp__wireshark__status", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "dependency_missing") || !strings.Contains(out, "wireshark.org") {
		t.Fatalf("unexpected stdio status: %s", out)
	}
	a.ensureMCPClient().CloseAll()
	if _, err := a.CallMCPTool("mcp__wireshark__status", map[string]any{}); err == nil {
		t.Fatal("status unexpectedly succeeded after CloseAll")
	}
}
