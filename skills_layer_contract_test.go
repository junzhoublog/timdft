package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/junzhoublog/timdft/backend/mcp"
)

// The layer→skill→section table in backend/mcp/layers.go is the single source
// for extraction. This contract ties it to the real skill packages: the declared
// sections must equal the manifest's coreSections, and both markers must exist
// in SKILL.md with every declared section inside the range. Editing a heading
// therefore fails here instead of silently desynchronizing the representations.
func TestLayerSpecsMatchSkillManifests(t *testing.T) {
	specs := mcp.LayerSpecs()
	if len(specs) != 3 {
		t.Fatalf("expected three capability layers, got %d", len(specs))
	}
	for _, sp := range specs {
		raw, err := builtinSkillsFS.ReadFile("skills/" + sp.Skill + "/skill-manifest.json")
		if err != nil {
			t.Fatalf("%s: %v", sp.Skill, err)
		}
		var doc struct {
			Layers       []string `json:"layers"`
			CoreSections []string `json:"coreSections"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("%s: %v", sp.Skill, err)
		}
		if len(doc.Layers) != 1 || doc.Layers[0] != sp.Layer {
			t.Errorf("%s manifest layers = %v, spec layer = %s", sp.Skill, doc.Layers, sp.Layer)
		}
		if strings.Join(doc.CoreSections, "|") != strings.Join(sp.Sections, "|") {
			t.Errorf("%s coreSections = %v, layer spec sections = %v", sp.Skill, doc.CoreSections, sp.Sections)
		}

		mdRaw, err := builtinSkillsFS.ReadFile("skills/" + sp.Skill + "/SKILL.md")
		if err != nil {
			t.Fatalf("%s: %v", sp.Skill, err)
		}
		md := string(mdRaw)
		start := "## " + sp.Sections[0]
		i := strings.Index(md, start)
		if i < 0 {
			t.Errorf("%s: start marker %q not found in SKILL.md", sp.Skill, start)
			continue
		}
		j := strings.Index(md[i+len(start):], sp.End)
		if j < 0 {
			t.Errorf("%s: end marker %q not found after %q", sp.Skill, sp.End, start)
			continue
		}
		section := md[i : i+len(start)+j]
		if strings.TrimSpace(section) == "" {
			t.Errorf("%s: extraction range is empty", sp.Skill)
		}
		for _, name := range sp.Sections {
			if !strings.Contains(section, "## "+name) {
				t.Errorf("%s: declared section %q lies outside the extraction range", sp.Skill, name)
			}
		}
	}
}
