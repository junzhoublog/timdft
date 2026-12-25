package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerSkillTools installs the TIMDFT skills tool group: the built-in
// telecom I&M skills (netcfg-studio / serial-console-ops /
// survey-delivery-fault-kb) are readable through MCP so an external agent
// can consult their rules (e.g. the five-step configuration discipline).
func (s *Server) registerSkillTools(srv *mcp.Server) {
	addTool(s, srv, &mcp.Tool{
		Name: "timdft_skill_list",
		Description: "List the skills installed in TIMDFT (built-in telecom I&M skills plus user skills): name, description, whether built-in, reference/script counts.",
	}, s.toolSkillList)

	addTool(s, srv, &mcp.Tool{
		Name: "timdft_skill_read",
		Description: "Read a file inside an installed skill (SKILL.md by default, or a references/… path from timdft_skill_list). Used to consult a skill's rules before acting.",
	}, s.toolSkillRead)
}

// ── Inputs / outputs ─────────────────────────────────────────────────

type skillListOut struct {
	Skills []SkillMeta `json:"skills"`
}

type skillReadIn struct {
	Name    string `json:"name" jsonschema:"skill name from timdft_skill_list"`
	Path    string `json:"path,omitempty" jsonschema:"file inside the skill (default SKILL.md; e.g. references/examples/huawei-switch.md)"`
}

type skillReadOut struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

func (s *Server) toolSkillList(ctx context.Context, req *mcp.CallToolRequest, in struct{}) (*mcp.CallToolResult, skillListOut, error) {
	if s.env.SkillsList == nil {
		return nil, skillListOut{}, fmt.Errorf("skills are not available on this build")
	}
	skills, err := s.env.SkillsList()
	if err != nil {
		return nil, skillListOut{}, err
	}
	s.opsAppend("timdft_skill_list", fmt.Sprintf("%d skills", len(skills)), "ok")
	return nil, skillListOut{Skills: skills}, nil
}

func (s *Server) toolSkillRead(ctx context.Context, req *mcp.CallToolRequest, in skillReadIn) (*mcp.CallToolResult, skillReadOut, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, skillReadOut{}, fmt.Errorf("name is required")
	}
	if s.env.SkillRead == nil {
		return nil, skillReadOut{}, fmt.Errorf("skills are not available on this build")
	}
	content, err := s.env.SkillRead(in.Name, in.Path)
	if err != nil {
		return nil, skillReadOut{}, err
	}
	s.opsAppend("timdft_skill_read", in.Name+"/"+in.Path, "ok")
	return nil, skillReadOut{Path: in.Path, Content: content}, nil
}
