package mcp

import (
	"context"
	"encoding/json"
	"testing"
)

// O10: kb_docs used to send content AND lines[] (content is the join of lines)
// plus pages AND kb_pages — the payload was roughly doubled for no information.
// It must send content + pages only.
func TestKBDocsWireShapeOmitsDuplicates(t *testing.T) {
	s := &Server{env: Env{}}
	_, out, err := s.toolKBDocs(context.Background(), nil, kbDocsIn{Query: "FTTR"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Docs) == 0 {
		t.Fatal("want at least one hit for FTTR")
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var shape struct {
		Docs []map[string]json.RawMessage `json:"docs"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		t.Fatal(err)
	}
	for _, d := range shape.Docs {
		if _, ok := d["lines"]; ok {
			t.Fatal("kb_docs still sends lines[] alongside content")
		}
		if _, ok := d["kb_pages"]; ok {
			t.Fatal("kb_docs still sends kb_pages alongside pages")
		}
		if _, ok := d["content"]; !ok {
			t.Fatal("kb_docs lost content")
		}
		if _, ok := d["name"]; !ok {
			t.Fatal("kb_docs lost name")
		}
	}
}

// O10: empty results must be [] (not null) across the kb tools.
func TestKBToolsEmptyResultsAreArrays(t *testing.T) {
	s := &Server{env: Env{}}
	const noHit = "zzzz不存在的词xyz"

	_, sr, err := s.toolKBSearch(context.Background(), nil, kbSearchIn{Query: noHit})
	if err != nil {
		t.Fatal(err)
	}
	if sr.Hits == nil {
		t.Fatal("kb_search empty hits must be [], not nil")
	}
	_, q, err := s.toolKBQuery(context.Background(), nil, kbQueryIn{Query: noHit})
	if err != nil {
		t.Fatal(err)
	}
	if q.Hits == nil {
		t.Fatal("kb_query empty hits must be [], not nil")
	}
	_, d, err := s.toolKBDocs(context.Background(), nil, kbDocsIn{Query: noHit})
	if err != nil {
		t.Fatal(err)
	}
	if d.Docs == nil {
		t.Fatal("kb_docs empty docs must be [], not nil")
	}
	if d.Names == nil {
		t.Fatal("kb_docs empty names must be [], not nil")
	}
	_, im, err := s.toolKBImages(context.Background(), nil, kbImagesIn{Query: noHit})
	if err != nil {
		t.Fatal(err)
	}
	if im.Images == nil {
		t.Fatal("kb_images empty images must be [], not nil")
	}
}
