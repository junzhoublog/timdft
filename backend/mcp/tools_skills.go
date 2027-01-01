package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerSkillTools installs the TIMDFT skills tool group: the built-in
// telecom I&M skills (netcfg-studio / serial-console-ops /
// survey-delivery-fault-kb) are readable through MCP so an external agent
// can consult their rules (e.g. the five-step configuration discipline).
func (s *Server) registerSkillTools(srv *mcp.Server) {
	addAuditedTool(s, srv, &mcp.Tool{
		Name:        "timdft_skill_list",
		Description: "List the skills installed in TIMDFT (built-in telecom I&M skills plus user skills): name, description, whether built-in, reference/script counts.",
	}, s.toolSkillList)

	addAuditedTool(s, srv, &mcp.Tool{
		Name: "timdft_skill_read",
		Description: "Read a file inside an installed skill (SKILL.md by default, or a references/… path from timdft_skill_list). " +
			"Used to consult a skill's rules before acting. Re-reading the same unchanged file returns a short notice instead of the full text; " +
			"pass force=true to get the content again (e.g. after context compaction).",
	}, s.toolSkillRead)
}

// ── Inputs / outputs ──────────────────────────────────────────────────

type skillListOut struct {
	Skills []SkillMeta `json:"skills"`
}

type skillReadIn struct {
	Name  string `json:"name" jsonschema:"skill name from timdft_skill_list"`
	Path  string `json:"path,omitempty" jsonschema:"file inside the skill (default SKILL.md; e.g. references/examples/huawei-switch.md)"`
	Force bool   `json:"force,omitempty" jsonschema:"resend the full content even if this client already read the same unchanged file"`
}

type skillReadOut struct {
	Path        string `json:"path"`
	Content     string `json:"content"`
	ContentHash string `json:"content_hash,omitempty"`
	AlreadyRead bool   `json:"already_read,omitempty"`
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
	digest := sha256.Sum256([]byte(content))
	hash := hex.EncodeToString(digest[:])
	// Normalize the key so path="" and path="SKILL.md" are the same read.
	key := in.Name + "/" + strings.TrimSpace(in.Path)
	if strings.TrimSpace(in.Path) == "" {
		key = in.Name + "/SKILL.md"
	}
	client := tokenClient(ctx)
	if client != "" && !in.Force && s.skillAlreadyRead(client, key, hash) {
		s.opsAppend("timdft_skill_read", key, "already-read")
		return nil, skillReadOut{
			Path:        in.Path,
			ContentHash: hash,
			AlreadyRead: true,
			Content: "本客户端已读过 " + key + " 且内容未变（content_hash=" + hash + "），全文不再重复下发，" +
				"请沿用先前读到的内容。确需重新获取（例如上下文已被压缩）时传 force=true。",
		}, nil
	}
	s.noteSkillRead(client, key, hash)
	s.opsAppend("timdft_skill_read", key, "ok")
	return nil, skillReadOut{Path: in.Path, Content: content, ContentHash: hash}, nil
}

// skillAlreadyRead reports whether this client already received exactly this
// content for the file. A changed hash never matches, so an updated skill is
// always resent in full.
func (s *Server) skillAlreadyRead(client, key, hash string) bool {
	s.skillReadMu.Lock()
	defer s.skillReadMu.Unlock()
	return hash != "" && s.skillReads[client][key] == hash
}

// noteSkillRead records the content a client received. The in-process built-in
// session has no token name and is not tracked: it deduplicates on its own side.
func (s *Server) noteSkillRead(client, key, hash string) {
	if client == "" {
		return
	}
	s.skillReadMu.Lock()
	defer s.skillReadMu.Unlock()
	if s.skillReads == nil {
		s.skillReads = make(map[string]map[string]string)
	}
	if s.skillReads[client] == nil {
		s.skillReads[client] = make(map[string]string)
	}
	s.skillReads[client][key] = hash
}
