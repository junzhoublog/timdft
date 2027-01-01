package mcp

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Tokens identify the calling client for approvals and audit. They carry no
// per-tool permission profile: every client sees the same toolset, and the
// approval policy (plus the anti-injection echoed rule) decides what needs
// confirmation. This matches the built-in AI, which never had scope gating.
func TestAuthMiddlewareCarriesTokenName(t *testing.T) {
	const token = "test-token"
	s := NewServer(Env{})
	s.SetTokens(map[string]TokenInfo{HashToken(token): {Name: "reader"}})
	var gotName string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotName, _ = r.Context().Value(tokenNameContextKey{}).(string)
		w.WriteHeader(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/mcp", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res := httptest.NewRecorder()
	s.authMiddleware(next).ServeHTTP(res, req)
	if res.Code != http.StatusNoContent || gotName != "reader" {
		t.Fatalf("status=%d name=%q", res.Code, gotName)
	}
}
