package mcp

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The built-in AI receives the shared rules every turn from its own frontend,
// so it is never gated. Read-only tools are never gated either: blocking a
// diagnostic query would break normal troubleshooting.
func TestRulesGateSkipsBuiltInAndReadOnly(t *testing.T) {
	s := NewServer(Env{})
	if _, blocked := s.enforceRulesReceipt(context.Background(), nil, "timdft_exec"); blocked {
		t.Fatal("in-process built-in session must not be gated")
	}
	ext := context.WithValue(context.Background(), tokenNameContextKey{}, "ext")
	for _, tool := range []string{
		"list_sessions", "timdft_kb_search", "timdft_kb_query", "timdft_skill_read",
		"timdft_netcfg_validate", "timdft_agent_bootstrap", "timdft_agent_route",
		"uniterm_capture", "timdft_config_diff",
	} {
		if _, blocked := s.enforceRulesReceipt(ext, nil, tool); blocked {
			t.Errorf("read-only tool %s must not be gated", tool)
		}
	}
	res, blocked := s.enforceRulesReceipt(ext, nil, "timdft_script")
	if !blocked || res == nil || !res.IsError {
		t.Fatal("write tool must be blocked without a current receipt")
	}
	text := toolResultText(res)
	if !strings.Contains(text, "timdft_agent_bootstrap") || !strings.Contains(text, s.currentRulesVersion()) {
		t.Fatalf("rejection must name the next step and the required rules version:\n%s", text)
	}
	// The full rules belong to the bootstrap response the client must fetch
	// next; repeating them here would send the same text twice per round trip.
	if strings.Contains(text, "五步法") {
		t.Fatalf("rejection must not repeat the full rules:\n%s", text)
	}
	if n := len([]rune(text)); n > 400 {
		t.Fatalf("rejection must stay short, got %d chars", n)
	}
}

// A receipt is bound to a rules version, not to the connection: editing a skill
// file changes the version and re-arms the gate for every client.
func TestRulesReceiptFollowsRulesVersion(t *testing.T) {
	md := "# s\n\n## 改配置五步法\nA\n\n## 回退不等于复原\nB\n\n## 批量脚本\nC\n"
	s := NewServer(Env{SkillRead: func(name, relPath string) (string, error) { return md, nil }})
	ctx := context.WithValue(context.Background(), tokenNameContextKey{}, "ext")

	v1 := s.currentRulesVersion()
	if _, blocked := s.enforceRulesReceipt(ctx, nil, "timdft_exec"); !blocked {
		t.Fatal("expected a block before any receipt")
	}
	s.noteRulesReceipt(ctx, v1)
	if _, blocked := s.enforceRulesReceipt(ctx, nil, "timdft_exec"); blocked {
		t.Fatal("a current receipt must unblock the write tool")
	}

	md = strings.Replace(md, "\nA\n", "\nA2\n", 1)
	v2 := s.currentRulesVersion()
	if v2 == v1 {
		t.Fatal("rules version must change when the skill file changes")
	}
	if _, blocked := s.enforceRulesReceipt(ctx, nil, "timdft_exec"); !blocked {
		t.Fatal("a stale receipt must block again after a rules change")
	}
	s.noteRulesReceipt(ctx, v2)
	if _, blocked := s.enforceRulesReceipt(ctx, nil, "timdft_exec"); blocked {
		t.Fatal("a refreshed receipt must unblock again")
	}
}

func TestRequiresRulesReceiptCoverage(t *testing.T) {
	for _, tool := range []string{
		"connect", "timdft_exec", "exec_command", "uniterm_send_key",
		"uniterm_interrupt", "interrupt_command", "upload_file", "download_file",
		"timdft_script", "timdft_backup", "timdft_save_gate", "timdft_netops_run",
		"timdft_topology", "timdft_topology_preview", "timdft_drawio_library",
		"browser_click", "browser_fill", "browser_press",
		"playwright_browser_navigate", "wireshark_capture_live",
	} {
		if !requiresRulesReceipt(tool) {
			t.Errorf("write tool %s must require a rules receipt", tool)
		}
	}
	for _, tool := range []string{
		"list_sessions", "list_connections", "uniterm_exec_result", "get_command_output",
		"uniterm_capture", "uniterm_collect_output", "list_remote_dir",
		"timdft_config_diff", "timdft_audit", "timdft_kb_search", "timdft_kb_show",
		"timdft_kb_query", "timdft_kb_docs", "timdft_kb_images",
		"timdft_skill_list", "timdft_skill_read", "timdft_netcfg_validate",
		"timdft_agent_bootstrap", "timdft_agent_route",
		"timdft_netops_ping", "timdft_netops_subnet",
		"browser_open", "browser_snapshot", "browser_screenshot",
		"playwright_browser_snapshot", "wireshark_status", "wireshark_analyze_pcap",
	} {
		if requiresRulesReceipt(tool) {
			t.Errorf("read-only tool %s must not require a rules receipt", tool)
		}
	}
}

func TestLayerReminderKeepsStructuredOutput(t *testing.T) {
	type payload struct {
		Hits []string `json:"hits"`
	}
	res := appendLayerReminder(nil, payload{Hits: []string{"13-05"}}, kbLayerReminder)
	if len(res.Content) != 2 {
		t.Fatalf("content blocks = %d, want 2", len(res.Content))
	}
	first, ok := res.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(first.Text, "13-05") {
		t.Fatal("the structured JSON text was lost")
	}
	last, ok := res.Content[1].(*mcp.TextContent)
	if !ok || last.Text != kbLayerReminder {
		t.Fatal("the layer reminder must be the trailing block")
	}
	if res.IsError {
		t.Fatal("a reminder must not mark the result as an error")
	}
	if layerReminder("timdft_kb_search") == "" || layerReminder("timdft_netcfg_validate") == "" {
		t.Fatal("KB and NetCfg read tools must carry their layer reminder")
	}
	if layerReminder("timdft_exec") != "" {
		t.Fatal("write tools must not carry a read-tool reminder")
	}
}

// End-to-end over HTTP: the gate is wired into addTool, so a real external
// client is blocked on its first write, receives the rules in the rejection,
// and passes after calling bootstrap.
func TestWriteToolBlockedUntilBootstrapOverHTTP(t *testing.T) {
	env := Env{
		Sessions:     func(id string) (SSHExecutor, bool) { return fakeExecutor{}, id == "s1" },
		Commands:     func(id string) (string, SSHExecutor, bool) { return "", nil, false },
		ListSessions: func() []SessionSummary { return []SessionSummary{{ID: "s1"}} },
		Approve:      func(ApprovalRequest) error { return nil },
		Audit:        func(AuditEntry) {},
		Policy:       func() Policy { return PolicyBypass },
		// The gate is mode-independent; pin background so exec_command exists.
		ExecMode: func() string { return ModeBackground },
	}
	srv := NewServer(env)
	token, hash := GenerateToken()
	srv.SetTokens(map[string]TokenInfo{hash: {Name: "gate-agent"}})
	if err := srv.Start(0, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "gate-client", Version: "1.0"}, nil)
	transport := &mcp.StreamableClientTransport{Endpoint: "http://127.0.0.1:" + strconv.Itoa(srv.Port()) + "/mcp"}
	transport.HTTPClient = &http.Client{Transport: tokenTransport{rt: http.DefaultTransport, token: token}}
	cs, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer cs.Close()

	args := map[string]any{"sessionId": "s1", "command": "echo hello"}
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "exec_command", Arguments: args})
	if err != nil {
		t.Fatalf("exec before bootstrap: %v", err)
	}
	if !res.IsError {
		t.Fatal("exec must be blocked before the client fetches the rules")
	}
	if text := toolResultText(res); !strings.Contains(text, "timdft_agent_bootstrap") {
		t.Fatalf("rejection must name the next step:\n%s", text)
	}

	if _, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "timdft_agent_bootstrap"}); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	res2, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "exec_command", Arguments: args})
	if err != nil {
		t.Fatalf("exec after bootstrap: %v", err)
	}
	if res2.IsError {
		t.Fatalf("exec must pass after bootstrap:\n%s", toolResultText(res2))
	}
}
