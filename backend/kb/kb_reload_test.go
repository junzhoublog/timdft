package kb

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeKBOverride(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestDiskOverridesRefreshKnowledgeCaches(t *testing.T) {
	SetDataDir("")
	if err := Load(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	SetDataDir(dir)
	t.Cleanup(func() {
		SetDataDir("")
		_ = Load()
	})

	writeKBOverride(t, dir, "kb_data.json", `{"meta":{"built":"v1"},"chapters":[{"id":"99","title":"测试","pages":[1],"subsections":[{"id":"99-01","chapter":"测试","title":"旧标题","pages":[1],"lines":[{"p":1,"t":"蜗牛"}]}]}]}`)
	writeKBOverride(t, dir, "synonyms.json", `{"卡顿":["卡顿","蜗牛"]}`)
	section, err := Show("99-01")
	if err != nil || section.Title != "旧标题" {
		t.Fatalf("first disk override = %+v, %v", section, err)
	}
	hits, err := Search("卡顿", "and", "", 5)
	if err != nil || len(hits) != 1 {
		t.Fatalf("synonym search = %+v, %v", hits, err)
	}

	writeKBOverride(t, dir, "attachments_index.json", `{"attachments":[]}`)
	writeKBOverride(t, dir, "attachments_docs.json", `{"docs":[{"name":"手册","content":"旧附件"}]}`)
	if docs, err := DocsSearch("旧附件", 5); err != nil || len(docs) != 1 {
		t.Fatalf("first docs override = %+v, %v", docs, err)
	}
	writeKBOverride(t, dir, "image_desc.json", `{"descs":{"img-1":"旧图"}}`)
	if images, err := ImagesSearch("旧图", 5); err != nil || len(images) != 1 {
		t.Fatalf("first image override = %+v, %v", images, err)
	}

	writeKBOverride(t, dir, "kb_data.json", `{"meta":{"built":"v2"},"chapters":[{"id":"99","title":"测试","pages":[1],"subsections":[{"id":"99-01","chapter":"测试","title":"新标题","pages":[1],"lines":[{"p":1,"t":"更新后"}]}]}]}`)
	section, err = Show("99-01")
	if err != nil || section.Title != "新标题" || !strings.Contains(section.Text, "更新后") {
		t.Fatalf("reloaded section = %+v, %v", section, err)
	}
	writeKBOverride(t, dir, "attachments_docs.json", `{"docs":[{"name":"手册","content":"新附件"}]}`)
	if docs, err := DocsSearch("新附件", 5); err != nil || len(docs) != 1 {
		t.Fatalf("reloaded docs = %+v, %v", docs, err)
	}
	writeKBOverride(t, dir, "image_desc.json", `{"descs":{"img-1":"新图"}}`)
	if images, err := ImagesSearch("新图", 5); err != nil || len(images) != 1 {
		t.Fatalf("reloaded images = %+v, %v", images, err)
	}
}
