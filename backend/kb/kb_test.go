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
