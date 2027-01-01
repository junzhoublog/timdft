package mcp

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Pre-handler failures used to leave no audit trace at all, which made a client
// side "command failed" impossible to diagnose. These lock the new records in.
func TestPreHandlerFailuresAreAudited(t *testing.T) {
	var mu sync.Mutex
	var entries []AuditEntry
	srv := NewServer(Env{
		Policy:       func() Policy { return PolicyBypass },
		ExecMode:     func() string { return ModeBackground },
		ListSessions: func() []SessionSummary { return []SessionSummary{{ID: "s1"}} },
		Audit: func(e AuditEntry) {
			mu.Lock()
			entries = append(entries, e)
			mu.Unlock()
		},
	})
	token, hash := GenerateToken()
	srv.SetTokens(map[string]TokenInfo{hash: {Name: "audit-agent"}})
	if err := srv.Start(0, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)
	url := "http://127.0.0.1:" + strconv.Itoa(srv.Port()) + "/mcp"

	snapshot := func() []AuditEntry {
		mu.Lock()
		defer mu.Unlock()
		return append([]AuditEntry(nil), entries...)
	}
	post := func(bearer, origin string) int {
		req, err := http.NewRequest(http.MethodPost, url, strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}

	// Missing token: distinguishable from a wrong token, and never logs it.
	if code := post("", ""); code != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d", code)
	}
	// Invalid token.
	if code := post("not-a-real-token", ""); code != http.StatusUnauthorized {
		t.Fatalf("invalid token status = %d", code)
	}
	// Bad Origin with an otherwise valid token.
	if code := post(token, "http://evil.example"); code != http.StatusForbidden {
		t.Fatalf("bad origin status = %d", code)
	}

	got := snapshot()
	if len(got) != 3 {
		t.Fatalf("expected 3 rejection entries, got %d: %+v", len(got), got)
	}
	for i, want := range []string{"missing bearer token", "invalid or revoked bearer token", "invalid Origin header"} {
		if !strings.Contains(got[i].Error, want) {
			t.Errorf("entry %d error = %q, want it to contain %q", i, got[i].Error, want)
		}
		if got[i].Token != "unauthenticated" {
			t.Errorf("entry %d token = %q, want unauthenticated", i, got[i].Token)
		}
	}
	// No credential material may ever reach the log.
	for _, e := range got {
		if strings.Contains(e.Error, token) || strings.Contains(e.Token, token) ||
			strings.Contains(e.Error, "not-a-real-token") {
			t.Fatalf("audit leaked token material: %+v", e)
		}
	}
}

// An unknown tool name is audited, and a normal successful call does not produce
// a rejection entry (no double-recording).
func TestUnknownToolAuditedAndSuccessNotDoubleRecorded(t *testing.T) {
	var mu sync.Mutex
	var entries []AuditEntry
	srv := NewServer(Env{
		Policy:       func() Policy { return PolicyBypass },
		ExecMode:     func() string { return ModeBackground },
		ListSessions: func() []SessionSummary { return []SessionSummary{{ID: "s1"}} },
		Audit: func(e AuditEntry) {
			mu.Lock()
			entries = append(entries, e)
			mu.Unlock()
		},
	})
	token, hash := GenerateToken()
	srv.SetTokens(map[string]TokenInfo{hash: {Name: "audit-agent"}})
	if err := srv.Start(0, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "audit-client", Version: "1.0"}, nil)
	transport := &mcp.StreamableClientTransport{Endpoint: "http://127.0.0.1:" + strconv.Itoa(srv.Port()) + "/mcp"}
	transport.HTTPClient = &http.Client{Transport: tokenTransport{rt: http.DefaultTransport, token: token}}
	cs, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer cs.Close()

	if _, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "no_such_tool"}); err == nil {
		t.Fatal("unknown tool must fail")
	}
	if _, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_sessions"}); err != nil {
		t.Fatalf("list_sessions: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	var unknown, rejections int
	for _, e := range entries {
		if strings.Contains(e.Error, "unknown tool") {
			unknown++
			if e.Token != "audit-agent" {
				t.Errorf("unknown-tool entry must carry the resolved client name, got %q", e.Token)
			}
		}
		if e.Tool == "(auth)" || e.Tool == "(http)" {
			rejections++
		}
	}
	if unknown != 1 {
		t.Fatalf("expected exactly 1 unknown-tool entry, got %d in %+v", unknown, entries)
	}
	if rejections != 0 {
		t.Fatalf("authenticated successful calls must not add transport rejections: %+v", entries)
	}
}
