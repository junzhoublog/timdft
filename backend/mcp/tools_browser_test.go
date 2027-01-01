package mcp

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestClassifyBrowserTarget(t *testing.T) {
	dangerous := []string{"恢复出厂设置", "重启", "重启设备", "重置", "格式化", "清空配置", "Factory Reset", "Reboot", "Restart", "Format", "Reset", "Wipe"}
	for _, n := range dangerous {
		if got := classifyBrowserTarget(n); got != RiskDangerous {
			t.Errorf("classifyBrowserTarget(%q) = %v, want dangerous", n, got)
		}
	}
	write := []string{"保存", "应用", "确定", "提交", "删除", "恢复", "注销", "Save", "Apply", "Submit", "Delete", "确定并保存", "Logout"}
	for _, n := range write {
		if got := classifyBrowserTarget(n); got != RiskWrite {
			t.Errorf("classifyBrowserTarget(%q) = %v, want write", n, got)
		}
	}
	read := []string{"刷新", "查询", "查看", "下一条", "Next", "Refresh", "View", "", "OK", "登录"}
	for _, n := range read {
		if got := classifyBrowserTarget(n); got != RiskRead {
			t.Errorf("classifyBrowserTarget(%q) = %v, want read", n, got)
		}
	}
}

func TestGateExecDangerousBrowserClickPromptsUnderDangerousPolicy(t *testing.T) {
	prompts := 0
	s := NewServer(Env{
		Policy: func() Policy { return PolicyConfirmDangerous },
		Approve: func(req ApprovalRequest) error {
			prompts++
			return nil
		},
		Audit: func(AuditEntry) {},
	})
	ctx := context.Background()
	if err := s.gateExec(ctx, nil, "s1", "browser_click e1 重启", classifyBrowserTarget("重启")); err != nil {
		t.Fatalf("dangerous click: %v", err)
	}
	if prompts != 1 {
		t.Fatalf("dangerous click prompts = %d, want 1 under confirm_dangerous", prompts)
	}
	if err := s.gateExec(ctx, nil, "s1", "browser_click e2 保存", classifyBrowserTarget("保存")); err != nil {
		t.Fatalf("write click: %v", err)
	}
	if prompts != 1 {
		t.Fatalf("write click prompts = %d, want unchanged (write is below dangerous policy)", prompts)
	}
}

func TestBrowserRefValidation(t *testing.T) {
	for _, ok := range []string{"e0", "e12", "e999"} {
		if !browserRefRe.MatchString(ok) {
			t.Errorf("ref %q should be valid", ok)
		}
	}
	for _, bad := range []string{"", "e", "x1", "e1;alert(1)", "e1\"]"} {
		if browserRefRe.MatchString(bad) {
			t.Errorf("ref %q must be rejected", bad)
		}
	}
}

func TestResolveBrowserSessionIDSingleSessionFallback(t *testing.T) {
	mk := func(rows ...SessionSummary) *Server {
		return NewServer(Env{
			ListSessions: func() []SessionSummary { return rows },
			BrowserPort: func(sid string) (int, error) {
				for _, r := range rows {
					if r.Type == "browser" && r.ID == sid {
						if r.Status != "connected" {
							return 0, fmt.Errorf("browser session is not connected")
						}
						return 9222, nil
					}
				}
				return 0, fmt.Errorf("not a browser session: %s", sid)
			},
		})
	}
	one := SessionSummary{ID: "b1", Type: "browser", Status: "connected", CDPPort: 9222}
	if got, err := mk(one).resolveBrowserSessionID(""); err != nil || got != "b1" {
		t.Fatalf("omitted session_id: got %q, err %v", got, err)
	}
	if got, err := mk(one).resolveBrowserSessionID("stale-ssh-session"); err != nil || got != "b1" {
		t.Fatalf("stale id with one browser session: got %q, err %v", got, err)
	}
	if _, err := mk().resolveBrowserSessionID(""); err == nil {
		t.Fatal("no browser session should error")
	}
	if _, err := mk().resolveBrowserSessionID("nope"); err == nil {
		t.Fatal("explicit stale id without any browser session should error")
	}
	two := mk(
		SessionSummary{ID: "b1", Type: "browser", Status: "connected", CDPPort: 9222},
		SessionSummary{ID: "b2", Type: "browser", Status: "connected", CDPPort: 9223},
	)
	if got, err := two.resolveBrowserSessionID("b2"); err != nil || got != "b2" {
		t.Fatalf("explicit id among two: got %q, err %v", got, err)
	}
	if _, err := two.resolveBrowserSessionID(""); err == nil {
		t.Fatal("two browser sessions without session_id should error")
	}

	// F48: a disconnected browser row keeps its last cdpPort but is NOT live
	// — it must neither be offered as a choice nor hide the real error of an
	// explicitly named dead session.
	deadLive := mk(
		SessionSummary{ID: "dead", Type: "browser", Status: "disconnected", CDPPort: 9222},
		SessionSummary{ID: "live1", Type: "browser", Status: "connected", CDPPort: 9223},
	)
	if got, err := deadLive.resolveBrowserSessionID(""); err != nil || got != "live1" {
		t.Fatalf("disconnected browser session must not count as live: got %q, err %v", got, err)
	}
	if _, err := deadLive.resolveBrowserSessionID("dead"); err == nil || !strings.Contains(err.Error(), "not usable") {
		t.Fatalf("explicit disconnected browser id should report why it is unusable, got %v", err)
	}
	if _, err := mk(
		SessionSummary{ID: "dead", Type: "browser", Status: "disconnected", CDPPort: 9222},
	).resolveBrowserSessionID(""); err == nil {
		t.Fatal("only a disconnected browser session must report no browser session is open")
	}
}

func TestBrowserKeysIncludeEnter(t *testing.T) {
	k, ok := browserKeys["enter"]
	if !ok || k.Key != "Enter" || k.VK != 13 {
		t.Fatalf("enter key mapping broken: %+v ok=%v", k, ok)
	}
	if _, ok := browserKeys["tab"]; !ok {
		t.Fatal("tab key missing")
	}
}

func TestBrowserSaveReminderHelpers(t *testing.T) {
	for _, n := range []string{"保存", "保存配置", "Save", "Save changes", "确定并保存"} {
		if !browserSaveClick(n) {
			t.Errorf("browserSaveClick(%q) = false, want true", n)
		}
	}
	for _, n := range []string{"刷新", "登录", "系统工具"} {
		if browserSaveClick(n) {
			t.Errorf("browserSaveClick(%q) = true, want false", n)
		}
	}
	if !browserSignOutClick("注销") || !browserSignOutClick("Logout") {
		t.Error("sign-out labels must be excluded from the unsaved reminder")
	}
	markBrowserUnsaved("sid-save-test")
	if !browserUnsaved("sid-save-test") {
		t.Fatal("session must be marked unsaved after a write-level click")
	}
	clearBrowserUnsaved("sid-save-test")
	if browserUnsaved("sid-save-test") {
		t.Fatal("session must be clean after the save click")
	}
}
