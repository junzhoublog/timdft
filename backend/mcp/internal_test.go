package mcp

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// The built-in AI panel talks to TIMDFT through an in-process MCP session:
// list_sessions + the full browser toolset must be exposed there.
func TestInternalToolServerForBuiltinAI(t *testing.T) {
	s := NewServer(Env{
		ListSessions: func() []SessionSummary {
			return []SessionSummary{{ID: "b1", Type: "browser", Title: "设备 Web", Status: "connected", CDPPort: 9222}}
		},
		Policy:      func() Policy { return PolicyConfirmWrite },
		Audit:       func(AuditEntry) {},
		BrowserPort: func(string) (int, error) { return 0, context.DeadlineExceeded },
	})
	toolServer := s.InternalToolServer()
	st, ct := sdk.NewInMemoryTransports()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := toolServer.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "builtin-ai", Version: "1.0"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()

	tools, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, tool := range tools.Tools {
		got[tool.Name] = true
	}
	for _, name := range []string{"list_sessions", "browser_open", "browser_snapshot", "browser_click", "browser_fill", "browser_press", "browser_screenshot"} {
		if !got[name] {
			t.Errorf("internal tool %s missing (got %v)", name, got)
		}
	}

	res, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "list_sessions"})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("list_sessions error: %+v", res)
	}
	raw, _ := json.Marshal(res.StructuredContent)
	var out struct {
		Sessions []SessionSummary `json:"sessions"`
	}
	_ = json.Unmarshal(raw, &out)
	if len(out.Sessions) != 1 || out.Sessions[0].Type != "browser" || out.Sessions[0].CDPPort != 9222 {
		t.Fatalf("sessions = %+v", out.Sessions)
	}
}