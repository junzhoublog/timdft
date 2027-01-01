package kb

import (
	"strings"
	"testing"
)

func TestLoadAndSearch(t *testing.T) {
	if err := Load(); err != nil {
		t.Fatalf("load failed: %v", err)
	}
	secs, err := Sections()
	if err != nil {
		t.Fatalf("sections failed: %v", err)
	}
	if len(secs) < 80 {
		t.Fatalf("want 80+ sections, got %d", len(secs))
	}

	// AND search: both terms must appear.
	hits, err := Search("云电脑 打印机", "and", "", 5)
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	found := false
	for _, h := range hits {
		if h.SectionID == "02-01" {
			found = true
		}
	}
	if !found {
		t.Errorf("AND search missed 02-01 (云电脑/打印机): %+v", hits)
	}

	// Chapter filter.
	hits, err = Search("打印机", "or", "02", 10)
	if err != nil {
		t.Fatalf("chapter-filtered search failed: %v", err)
	}
	for _, h := range hits {
		if !strings.Contains(h.Chapter, "云") {
			t.Errorf("chapter filter leaked: %+v", h)
		}
	}

	// OR search finds at least one hit for a common term.
	hits, err = Search("二层环路", "or", "", 5)
	if err != nil {
		t.Fatalf("or search failed: %v", err)
	}
	if len(hits) == 0 {
		t.Error("OR search for 二层环路 found nothing")
	}
}

func TestShow(t *testing.T) {
	if err := Load(); err != nil {
		t.Fatalf("load failed: %v", err)
	}
	s, err := Show("02-01")
	if err != nil {
		t.Fatalf("show failed: %v", err)
	}
	if !strings.Contains(s.Text, "usb重定向") {
		t.Errorf("section text missing content: %q", s.Text[:100])
	}
	if len(s.Attachments) == 0 {
		t.Error("02-01 should carry attachment references")
	}
	if _, err := Show("99-99"); err == nil {
		t.Error("unknown section should error")
	}
}

func TestQueryThreeLibraries(t *testing.T) {
	hits, err := Query("云电脑", 3)
	if err != nil {
		t.Fatalf("query failed: %v", err)
	}
	libs := map[string]bool{}
	for _, h := range hits {
		libs[h.Library] = true
	}
	if !libs["main"] {
		t.Error("three-library query missed the main library")
	}
}

func TestDocsAndImages(t *testing.T) {
	docs, err := DocsSearch("打印机", 3)
	if err != nil {
		t.Fatalf("docs search failed: %v", err)
	}
	if len(docs) == 0 {
		t.Error("attachment search found nothing for 打印机")
	}
	imgs, err := ImagesSearch("拓扑", 3)
	if err != nil {
		t.Fatalf("images search failed: %v", err)
	}
	if len(imgs) == 0 {
		t.Error("image semantic search found nothing for 拓扑")
	}
}

// F29: attachments_docs.json stores document bodies as lines[] — DocsSearch
// must search the body text (not just the attachment name) and return a
// non-empty Content with pages.
func TestDocsSearchSearchesBodyText(t *testing.T) {
	docs, err := DocsSearch("读图转录", 5)
	if err != nil {
		t.Fatalf("docs search failed: %v", err)
	}
	if len(docs) == 0 {
		t.Fatal("body-only term 读图转录 matched no document (lines[] content not searched)")
	}
	for _, d := range docs {
		if strings.TrimSpace(d.Content) == "" {
			t.Errorf("doc %q has empty Content", d.Name)
		}
	}

	fttr, err := DocsSearch("FTTR", 5)
	if err != nil {
		t.Fatalf("docs search FTTR failed: %v", err)
	}
	if len(fttr) == 0 {
		t.Fatal("FTTR matched no document")
	}
	for _, d := range fttr {
		if strings.TrimSpace(d.Content) == "" {
			t.Errorf("FTTR doc %q has empty Content", d.Name)
		}
		if len(d.Pages) == 0 {
			t.Errorf("FTTR doc %q lost its pages (kb_pages not mapped)", d.Name)
		}
	}
}

// An attachments hit in the three-library query must carry a snippet built
// from the document body (it was always empty while Content was blank).
func TestQueryAttachmentHitHasSnippet(t *testing.T) {
	hits, err := Query("旁挂", 2)
	if err != nil {
		t.Fatalf("query failed: %v", err)
	}
	seen := false
	for _, h := range hits {
		if h.Library != "attachments" {
			continue
		}
		seen = true
		if strings.TrimSpace(h.Snippet) == "" {
			t.Errorf("attachment hit %q has empty snippet", h.Name)
		}
	}
	if !seen {
		t.Fatal("three-library query returned no attachments hit for 旁挂")
	}
}

// Both stored shapes stay supported: lines[] (current data) and a flat
// content string (older data / tests).
func TestAttDocNormalizeSupportsBothShapes(t *testing.T) {
	lines := AttDoc{Name: "x", KbPages: []int{1, 2}, Lines: []AttDocLine{{P: 1, T: "第一行"}, {P: 2, T: "第二行"}}}
	lines.normalize()
	if lines.Content != "第一行\n第二行" {
		t.Errorf("lines content = %q", lines.Content)
	}
	if len(lines.Pages) != 2 || lines.Pages[0] != 1 || lines.Pages[1] != 2 {
		t.Errorf("pages backfill = %v, want kb_pages", lines.Pages)
	}

	flat := AttDoc{Name: "y", Content: "保留的正文"}
	flat.normalize()
	if flat.Content != "保留的正文" {
		t.Errorf("flat content was overwritten: %q", flat.Content)
	}
}
