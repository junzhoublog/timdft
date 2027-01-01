package mcp

import (
	"context"
	"strings"
	"testing"
)

// skillReadServer serves one mutable body so a test can change the file content
// between reads.
func skillReadServer(body *string) *Server {
	return NewServer(Env{SkillRead: func(name, relPath string) (string, error) { return *body, nil }})
}

// Re-reading an unchanged file must not resend the full text to the same client,
// but force, a different client, and changed content all still get it.
func TestSkillReadDeduplicatesPerClient(t *testing.T) {
	body := "# Skill\n\nFULL RULES BODY\n"
	s := skillReadServer(&body)
	ctx := context.WithValue(context.Background(), tokenNameContextKey{}, "ext-a")
	in := skillReadIn{Name: "netcfg-studio"}

	_, first, err := s.toolSkillRead(ctx, nil, in)
	if err != nil || first.AlreadyRead || !strings.Contains(first.Content, "FULL RULES BODY") || first.ContentHash == "" {
		t.Fatalf("first read = %+v, err = %v", first, err)
	}
	_, second, err := s.toolSkillRead(ctx, nil, in)
	if err != nil || !second.AlreadyRead || strings.Contains(second.Content, "FULL RULES BODY") {
		t.Fatalf("second read must be a short notice: %+v, err = %v", second, err)
	}
	if second.ContentHash != first.ContentHash {
		t.Fatal("content hash must be stable across reads")
	}
	if !strings.Contains(second.Content, "force=true") {
		t.Fatal("the notice must say how to get the content again")
	}

	_, forced, err := s.toolSkillRead(ctx, nil, skillReadIn{Name: "netcfg-studio", Force: true})
	if err != nil || forced.AlreadyRead || !strings.Contains(forced.Content, "FULL RULES BODY") {
		t.Fatalf("force read = %+v, err = %v", forced, err)
	}

	ctxB := context.WithValue(context.Background(), tokenNameContextKey{}, "ext-b")
	_, other, err := s.toolSkillRead(ctxB, nil, in)
	if err != nil || other.AlreadyRead || !strings.Contains(other.Content, "FULL RULES BODY") {
		t.Fatalf("a different client must get full content: %+v, err = %v", other, err)
	}

	body = "# Skill\n\nUPDATED BODY\n"
	_, changed, err := s.toolSkillRead(ctx, nil, in)
	if err != nil || changed.AlreadyRead || !strings.Contains(changed.Content, "UPDATED BODY") {
		t.Fatalf("changed content must be resent in full: %+v, err = %v", changed, err)
	}

	// path="" and path="SKILL.md" name the same read.
	_, norm, err := s.toolSkillRead(ctx, nil, skillReadIn{Name: "netcfg-studio", Path: "SKILL.md"})
	if err != nil || !norm.AlreadyRead {
		t.Fatalf("normalized path must dedup: %+v, err = %v", norm, err)
	}
}

// The in-process built-in session has no token name and keeps its own dedup, so
// the server must not withhold content from it.
func TestSkillReadNotDeduplicatedForBuiltIn(t *testing.T) {
	body := "# Skill\n\nFULL RULES BODY\n"
	s := skillReadServer(&body)
	in := skillReadIn{Name: "netcfg-studio"}
	for i := 0; i < 2; i++ {
		_, out, err := s.toolSkillRead(context.Background(), nil, in)
		if err != nil || out.AlreadyRead || !strings.Contains(out.Content, "FULL RULES BODY") {
			t.Fatalf("built-in read %d = %+v, err = %v", i, out, err)
		}
	}
}
