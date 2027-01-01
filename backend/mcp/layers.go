package mcp

import (
	"sort"
	"strings"
)

// layerSpec is the single source of truth for how a capability layer maps to a
// skill and which part of that skill's SKILL.md becomes the embedded core text.
//
// Both the shared instructions (instructions.go) and the graded skill context
// (skillcontext.go) extract through this table. Before it existed the same
// heading markers were hardcoded in both files while skill-manifest.json
// declared coreSections independently, so editing a heading could silently
// desynchronize three representations. TestLayerSpecsMatchSkillManifests (root
// package) now asserts the declared sections equal the manifest's coreSections
// and actually exist in SKILL.md.
type layerSpec struct {
	Layer    string
	Skill    string
	Sections []string // heading texts without the "## " prefix, in document order
	End      string   // heading that terminates the extraction range
	Fallback string   // shared constant used when the skill file is unreadable
}

var layerSpecs = map[string]layerSpec{
	LayerKB: {
		Layer:    LayerKB,
		Skill:    "survey-delivery-fault-kb",
		Sections: []string{"检索策略"},
		End:      "## 数据边界",
		Fallback: knowledgeFallback,
	},
	LayerGeneration: {
		Layer:    LayerGeneration,
		Skill:    "netcfg-studio",
		Sections: []string{"工作流（每次生成必走四步）"},
		End:      "## 红线",
		Fallback: generationFallback,
	},
	LayerDiscipline: {
		Layer:    LayerDiscipline,
		Skill:    "serial-console-ops",
		Sections: []string{"改配置五步法", "回退不等于复原"},
		End:      "## 批量脚本",
		Fallback: disciplineInstructionsFallback,
	},
}

// LayerSpecInfo is the exported view of one layer spec, used by the
// cross-package contract test that compares it against the real skill files.
type LayerSpecInfo struct {
	Layer    string   `json:"layer"`
	Skill    string   `json:"skill"`
	Sections []string `json:"sections"`
	End      string   `json:"end"`
}

// LayerSpecs returns every layer spec in a stable order.
func LayerSpecs() []LayerSpecInfo {
	out := make([]LayerSpecInfo, 0, len(layerSpecs))
	for _, sp := range layerSpecs {
		out = append(out, LayerSpecInfo{Layer: sp.Layer, Skill: sp.Skill, Sections: sp.Sections, End: sp.End})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Layer < out[j].Layer })
	return out
}

func (sp layerSpec) startMarker() string { return "## " + sp.Sections[0] }

// layerCoreText extracts the layer's core text from the current skill file.
// ok is false when the file or the markers were unavailable and the shared
// fallback constant was used instead — callers that decorate the extracted text
// with a heading need to know which path produced it.
func (s *Server) layerCoreText(layer string) (string, bool) {
	sp, known := layerSpecs[layer]
	if !known {
		return "", false
	}
	if s.env.SkillRead != nil {
		if md, err := s.env.SkillRead(sp.Skill, "SKILL.md"); err == nil {
			if sec := extractSkillSection(md, sp.startMarker(), sp.End); sec != "" {
				return sec, true
			}
		}
	}
	return strings.TrimSpace(sp.Fallback), false
}
