package mcp

import (
	"strings"
	"testing"
)

// Both extraction entry points must go through layerSpecs, so the shared
// instructions and the graded skill context cannot drift apart.
func TestLayerCoreTextFeedsBothEntryPoints(t *testing.T) {
	s := NewServer(Env{SkillRead: fakeSkillRead(t)})
	instructions := s.buildInstructions()
	for _, layer := range []string{LayerKB, LayerGeneration, LayerDiscipline} {
		text, ok := s.layerCoreText(layer)
		if !ok || text == "" {
			t.Fatalf("layer %s: extraction failed", layer)
		}
		if !strings.Contains(instructions, text) {
			t.Errorf("layer %s core text is not embedded in the shared instructions", layer)
		}
		if LayerSkill[layer] != layerSpecs[layer].Skill {
			t.Errorf("layer %s: LayerSkill and layerSpecs disagree", layer)
		}
	}
}

// With unreadable skills both entry points fall back to the same constants the
// instructions use, so the degraded mode stays consistent too.
func TestLayerCoreTextFallbackIsShared(t *testing.T) {
	s := NewServer(Env{})
	for layer, want := range map[string]string{
		LayerKB:         knowledgeFallback,
		LayerGeneration: generationFallback,
		LayerDiscipline: disciplineInstructionsFallback,
	} {
		text, ok := s.layerCoreText(layer)
		if ok || text != strings.TrimSpace(want) {
			t.Errorf("layer %s fallback = %q ok=%v", layer, text, ok)
		}
	}
}
