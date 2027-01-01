package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// F56: bridged Playwright tools keep their read/write grading, with a few
// calls promoted to dangerous-level: a click whose element description names a
// disruptive action, arbitrary page JS / Playwright code, and accepting a page
// dialog.
func TestBridgeRiskDangerousPromotions(t *testing.T) {
	cases := []struct {
		name string
		args map[string]any
		want RiskClass
	}{
		// unchanged read / write grading
		{"browser_snapshot", nil, RiskRead},
		{"browser_take_screenshot", nil, RiskRead},
		{"browser_console_messages", nil, RiskRead},
		{"browser_network_requests", nil, RiskRead},
		{"browser_tabs", nil, RiskRead},
		{"browser_navigate", map[string]any{"url": "http://192.168.99.254"}, RiskWrite},
		{"browser_fill_form", nil, RiskWrite},
		{"browser_press_key", map[string]any{"key": "Enter"}, RiskWrite},
		// dangerous promotions
		{"browser_click", map[string]any{"element": "重启", "target": "e3"}, RiskDangerous},
		{"browser_click", map[string]any{"element": "恢复出厂设置"}, RiskDangerous},
		{"browser_click", map[string]any{"element": "Factory Reset"}, RiskDangerous},
		{"browser_click", map[string]any{"element": "保存"}, RiskWrite},
		{"browser_click", map[string]any{"element": "系统工具"}, RiskWrite},
		{"browser_click", map[string]any{"target": "e3"}, RiskWrite},
		{"browser_evaluate", map[string]any{"function": "() => 1"}, RiskDangerous},
		{"browser_run_code_unsafe", map[string]any{"code": "async (page) => {}"}, RiskDangerous},
		{"browser_handle_dialog", map[string]any{"accept": true}, RiskDangerous},
		{"browser_handle_dialog", map[string]any{"accept": false}, RiskWrite},
		{"browser_handle_dialog", nil, RiskWrite},
	}
	for _, c := range cases {
		if got := bridgeRisk(c.name, c.args); got != c.want {
			t.Errorf("bridgeRisk(%q, %v) = %v, want %v", c.name, c.args, got, c.want)
		}
	}
}

// F58: the click label is resolved from the Playwright snapshot by its ref, so
// a bland caller-supplied element description cannot dodge dangerous grading.
func TestSnapshotRefLabel(t *testing.T) {
	snap := "### Snapshot r1\n```yaml\n- generic [active]:\n  - link \"重新登录\" [ref=e8] [cursor=pointer]:\n    - /url: /\n  - button \"重启\" [ref=e12]\n```"
	call := func(ctx context.Context, name string, args map[string]any) (string, error) { return snap, nil }
	ctx := context.Background()
	if got := snapshotRefLabel(ctx, call, "e12"); got != "重启" {
		t.Fatalf("snapshotRefLabel(e12) = %q, want 重启", got)
	}
	if got := snapshotRefLabel(ctx, call, "e8"); got != "重新登录" {
		t.Fatalf("snapshotRefLabel(e8) = %q, want 重新登录", got)
	}
	if got := snapshotRefLabel(ctx, call, "e1"); got != "" {
		t.Fatalf("snapshotRefLabel(e1) = %q, want no partial ref match", got)
	}
}

// F58: a session_id argument on a bridged Playwright call focuses that browser
// session on the shared CDP proxy and is stripped before forwarding.
func TestFocusPlaywrightSessionArg(t *testing.T) {
	focusedPort := 0
	s := &Server{env: Env{
		ListSessions: func() []SessionSummary {
			return []SessionSummary{{ID: "b1", Type: "browser", Status: "connected", CDPPort: 9001}}
		},
		BrowserPort: func(sid string) (int, error) {
			if sid == "b1" {
				return 9001, nil
			}
			return 0, fmt.Errorf("not a browser session")
		},
		BrowserFocus: func(port int) { focusedPort = port },
	}}
	args := map[string]any{"session_id": "b1", "element": "重启"}
	sid, err := s.focusPlaywrightSessionArg(args)
	if err != nil || sid != "b1" {
		t.Fatalf("focusPlaywrightSessionArg = %q, %v", sid, err)
	}
	if focusedPort != 9001 {
		t.Fatalf("focused port = %d, want 9001", focusedPort)
	}
	if _, ok := args["session_id"]; ok {
		t.Fatal("session_id must be stripped before forwarding to the Playwright server")
	}
	if args["element"] != "重启" {
		t.Fatalf("other args must be preserved: %v", args)
	}
}

// F58: bridged playwright clicks/snapshots carry the same F53 save reminder
// state as the native browser tools.
func TestPlaywrightAfterCallSaveReminder(t *testing.T) {
	s := &Server{}
	t.Cleanup(func() { clearBrowserUnsaved("sid-pw") })
	out := s.playwrightAfterCall("browser_click", "应用", "sid-pw", "clicked")
	if !strings.Contains(out, "保存") {
		t.Fatalf("write-level bridge click must append the save reminder: %q", out)
	}
	if !browserUnsaved("sid-pw") {
		t.Fatal("session must be marked unsaved after a write-level bridge click")
	}
	snap := s.playwrightAfterCall("browser_snapshot", "", "sid-pw", "page text")
	if !strings.Contains(snap, browserSnapshotSaveReminder) {
		t.Fatalf("bridge snapshot must carry the save reminder while unsaved: %q", snap)
	}
	s.playwrightAfterCall("browser_click", "保存", "sid-pw", "clicked")
	if browserUnsaved("sid-pw") {
		t.Fatal("save click must clear the unsaved state")
	}
}

// F67: bridged tools re-expose the remote tool's own input schema so external
// agents see real parameter names (e.g. capture_live's interface) instead of
// an empty object schema; malformed remote schemas fall back to the legacy
// behavior instead of panicking the SDK.
func TestBridgeInputSchema(t *testing.T) {
	good := map[string]any{"type": "object", "properties": map[string]any{"interface": map[string]any{"type": "string"}}}
	if bridgeInputSchema(good) == nil {
		t.Fatal("valid remote object schema must be passed through")
	}
	for _, bad := range []any{nil, map[string]any{}, map[string]any{"type": "array"}, map[string]any{"properties": map[string]any{}}, "x", 42} {
		if got := bridgeInputSchema(bad); got != nil {
			t.Errorf("bridgeInputSchema(%v) = %v, want nil fallback", bad, got)
		}
	}
	if got := bridgeInputSchema(&jsonschema.Schema{Type: "object"}); got == nil {
		t.Error("typed object schema must be passed through")
	}
	if got := bridgeInputSchema(&jsonschema.Schema{Type: "string"}); got != nil {
		t.Error("non-object typed schema must fall back to nil")
	}
}

// F67: end-to-end over an in-memory MCP connection — tools/list on the bridged
// server must carry the remote parameters and required fields; specs without a
// usable schema still register with the legacy empty-object schema.
func TestBridgeRemoteToolsExposesRemoteInputSchema(t *testing.T) {
	sdkSrv := sdk.NewServer(&sdk.Implementation{Name: "bridge-test", Version: "1"}, nil)
	s := &Server{}
	s.sdk = sdkSrv
	call := func(ctx context.Context, name string, args map[string]any) (string, error) { return "ok", nil }
	s.BridgeRemoteTools("wireshark_", []RemoteToolSpec{
		{Name: "capture_live", Description: "capture", InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"interface": map[string]any{"type": "string", "description": "interface name or numeric id"},
				"duration":  map[string]any{"type": "integer"},
			},
			"required": []string{"interface"},
		}},
		{Name: "status", Description: "no schema", InputSchema: nil},
		{Name: "broken", Description: "bad schema", InputSchema: map[string]any{"type": "array"}},
	}, call)
	tools := contractTools(t, sdkSrv)
	live := tools["wireshark_capture_live"]
	if live == nil {
		t.Fatal("wireshark_capture_live not bridged")
	}
	raw, _ := json.Marshal(live.InputSchema)
	text := string(raw)
	for _, want := range []string{"interface", "duration", "required"} {
		if !strings.Contains(text, want) {
			t.Errorf("bridged schema missing %q: %s", want, text)
		}
	}
	for _, name := range []string{"wireshark_status", "wireshark_broken"} {
		if tools[name] == nil {
			t.Errorf("%s must still register with the legacy fallback schema", name)
		}
	}
}

// F61: the Playwright snapshot uses frame-prefixed refs (f1e36) when the page
// lives in an iframe; the ref lookup must accept them.
func TestPlaywrightRefReAndFramedLabelLookup(t *testing.T) {
	for _, ok := range []string{"e3", "f1e36", "f12e7"} {
		if !playwrightRefRe.MatchString(ok) {
			t.Errorf("playwrightRefRe(%q) = false, want true", ok)
		}
	}
	for _, bad := range []string{"", "x1", "e1;alert(1)", "f1e"} {
		if playwrightRefRe.MatchString(bad) {
			t.Errorf("playwrightRefRe(%q) = true, want false", bad)
		}
	}
	snap := "### Snapshot r2\n- button \"登录\" [ref=f1e36] [cursor=pointer]\n"
	call := func(ctx context.Context, name string, args map[string]any) (string, error) { return snap, nil }
	label := (&Server{}).playwrightClickLabel(context.Background(), call, map[string]any{"element": "重启", "target": "f1e36"})
	if label != "登录" {
		t.Fatalf("playwrightClickLabel = %q, want 登录 (frame-prefixed ref must resolve)", label)
	}
}
