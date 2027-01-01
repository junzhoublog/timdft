package mcp

import (
	"fmt"
	"strings"
)

// AgentSkillContext is the graded, cross-layer skill context for one task.
//
// 知识库层与生成规范层是横切能力：网络配置与故障处理都会用到。但把三篇技能
// 全文一起灌进上下文会挤占设备回显与 Diff 结果的空间，所以这里分级——
// 主层给全文，支撑层只给具名指引（其核心小节已随共享规则每轮注入）。
type AgentSkillContext struct {
	Route AgentRoute `json:"route"`
	Text  string     `json:"text"`
	Chars int        `json:"chars"`
}

func (s *Server) skillFullText(skill string) string {
	if s.env.SkillRead != nil {
		if md, err := s.env.SkillRead(skill, "SKILL.md"); err == nil {
			return strings.TrimSpace(md)
		}
	}
	return ""
}

// BuildSkillContext composes the primary layer's full text plus a pointer to
// the supporting layers, whose core sections are already in the shared
// instructions. General tasks get nothing.
func (s *Server) BuildSkillContext(route AgentRoute) AgentSkillContext {
	if len(route.Layers) == 0 {
		return AgentSkillContext{Route: route}
	}
	var sb strings.Builder
	var supporting []string
	for i, layer := range route.Layers {
		skill := LayerSkill[layer]
		if skill == "" {
			continue
		}
		if i > 0 {
			// Supporting core sections are already in the shared instructions
			// injected every turn; repeating them here would duplicate several
			// thousand characters and crowd out device output and Diff results.
			supporting = append(supporting, skill)
			continue
		}
		body := s.skillFullText(skill)
		if body == "" {
			// Degraded mode: the skill file is unreadable. Fall back to the
			// shared core text so the primary layer still contributes.
			body, _ = s.layerCoreText(layer)
		}
		if body == "" {
			continue
		}
		sb.WriteString(fmt.Sprintf("[能力层 %s | 主层全文 | 技能 %s]\n", layer, skill))
		sb.WriteString(body)
	}
	if len(supporting) > 0 {
		if sb.Len() > 0 {
			sb.WriteString("\n\n")
		}
		sb.WriteString("[支撑能力层] " + strings.Join(supporting, "、") +
			" 的核心小节已随共享规则每轮注入，此处不重复下发。需要细则时读取对应技能全文。")
	}
	text := sb.String()
	return AgentSkillContext{Route: route, Text: text, Chars: len([]rune(text))}
}
