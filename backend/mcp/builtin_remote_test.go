package mcp

import (
	"context"
	"strings"
	"testing"
)

// F69: the built-in AI calls mcp__playwright__* / mcp__wireshark__* directly
// through the mcpclient manager (no bridge). RunBuiltinRemoteTool must apply
// the same grading + approval gate as the external bridge.
func TestRunBuiltinRemoteToolGate(t *testing.T) {
	var approved []string
	s := &Server{env: Env{
		Policy:  func() Policy { return PolicyConfirmWrite },
		Approve: func(req ApprovalRequest) error { approved = append(approved, req.Command); return nil },
		Audit:   func(AuditEntry) {},
	}}
	call := func(ctx context.Context, name string, args map[string]any) (string, error) { return "ok", nil }
	ctx := context.Background()

	// read-level wireshark analysis: no approval under confirm_write
	if _, err := s.RunBuiltinRemoteTool(ctx, "wireshark", "status", nil, call); err != nil {
		t.Fatal(err)
	}
	if len(approved) != 0 {
		t.Fatalf("read tool must not prompt: %v", approved)
	}
	// capture_live is write-level and must prompt (label carries wireshark_ prefix)
	if _, err := s.RunBuiltinRemoteTool(ctx, "wireshark", "capture_live", map[string]any{"interface": "4"}, call); err != nil {
		t.Fatal(err)
	}
	if len(approved) != 1 || !strings.Contains(approved[0], "wireshark_capture_live") {
		t.Fatalf("capture_live must prompt with wireshark_capture_live label: %v", approved)
	}
	// playwright evaluate is dangerous-level
	if _, err := s.RunBuiltinRemoteTool(ctx, "playwright", "browser_evaluate", map[string]any{"function": "() => 1"}, call); err != nil {
		t.Fatal(err)
	}
	if len(approved) != 2 || !strings.Contains(approved[1], "playwright_browser_evaluate") {
		t.Fatalf("browser_evaluate must prompt: %v", approved)
	}
}

// F69: F66 read-only exemption still applies to the built-in wireshark path
// under confirm_dangerous (read never prompts on either path).
func TestRunBuiltinRemoteToolReadExemptUnderDangerous(t *testing.T) {
	prompts := 0
	s := &Server{env: Env{
		Policy:  func() Policy { return PolicyConfirmDangerous },
		Approve: func(ApprovalRequest) error { prompts++; return nil },
		Audit:   func(AuditEntry) {},
	}}
	call := func(ctx context.Context, name string, args map[string]any) (string, error) { return "ok", nil }
	if _, err := s.RunBuiltinRemoteTool(context.Background(), "wireshark", "analyze_errors", map[string]any{"file_path": "x.pcapng"}, call); err != nil {
		t.Fatal(err)
	}
	if prompts != 0 {
		t.Fatalf("read wireshark tool prompted under confirm_dangerous: %d", prompts)
	}
}

// F69: Playwright click grading uses the snapshot label lookup for built-in
// calls too — a bland element description on a "重启" ref is still dangerous.
func TestRunBuiltinRemoteToolPlaywrightClickLabel(t *testing.T) {
	var approved []string
	s := &Server{env: Env{
		Policy:  func() Policy { return PolicyConfirmDangerous },
		Approve: func(req ApprovalRequest) error { approved = append(approved, req.Command); return nil },
		Audit:   func(AuditEntry) {},
	}}
	snap := "- button \"重启\" [ref=e12]\n"
	call := func(ctx context.Context, name string, args map[string]any) (string, error) {
		if name == "browser_snapshot" {
			return snap, nil
		}
		return "clicked", nil
	}
	_, err := s.RunBuiltinRemoteTool(context.Background(), "playwright", "browser_click",
		map[string]any{"target": "e12", "element": "普通按钮"}, call)
	if err != nil {
		t.Fatal(err)
	}
	if len(approved) != 1 || !strings.Contains(approved[0], "重启") {
		t.Fatalf("click on a disruptive label must prompt as dangerous: %v", approved)
	}
}

// F69: session_id on a built-in Playwright call focuses that browser session
// and is stripped before forwarding.
func TestRunBuiltinRemoteToolPlaywrightSessionFocus(t *testing.T) {
	focused := 0
	s := &Server{env: Env{
		Policy:  func() Policy { return PolicyBypass },
		Approve: func(ApprovalRequest) error { return nil },
		Audit:   func(AuditEntry) {},
		ListSessions: func() []SessionSummary {
			return []SessionSummary{{ID: "b1", Type: "browser", Status: "connected", CDPPort: 9001}}
		},
		BrowserPort:  func(sid string) (int, error) { return 9001, nil },
		BrowserFocus: func(port int) { focused = port },
	}}
	var seen map[string]any
	call := func(ctx context.Context, name string, args map[string]any) (string, error) {
		seen = args
		return "ok", nil
	}
	args := map[string]any{"session_id": "b1", "url": "http://x"}
	if _, err := s.RunBuiltinRemoteTool(context.Background(), "playwright", "browser_navigate", args, call); err != nil {
		t.Fatal(err)
	}
	if focused != 9001 {
		t.Fatalf("focused port = %d, want 9001", focused)
	}
	if _, ok := seen["session_id"]; ok {
		t.Fatalf("session_id must be stripped before forwarding: %v", seen)
	}
}

// F69: the standalone wireshark helper (built-in AI, bare tool names) must not
// advertise wireshark_-prefixed names in its chain descriptions.
func TestWiresharkChainDescBareNamesForStandalone(t *testing.T) {
	if d := wiresharkChainDesc("capture_guide", ""); strings.Contains(d, "wireshark_") {
		t.Fatalf("bare description still carries the wireshark_ prefix: %s", d)
	}
	if d := wiresharkChainDesc("capture_guide", "wireshark_"); !strings.Contains(d, "wireshark_status") {
		t.Fatalf("external description must keep the wireshark_ prefix: %s", d)
	}
}
