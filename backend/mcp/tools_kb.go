package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/junzhoublog/timdft/backend/kb"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerKBTools installs the TIMDFT knowledge-base tool group: the
// embedded 274-page survey/delivery/fault library, 83 attachment manuals
// and 375 image semantic records, reachable from any AI client without an
// external skill install.
func (s *Server) registerKBTools(srv *mcp.Server) {
	addTool(s, srv, &mcp.Tool{
		Name: "timdft_kb_search",
		Description: "Search the embedded telecom I&M knowledge base (274 pages: survey design, delivery configs, fault handling) by keywords. " +
			"Multiple keywords separated by spaces; mode=and (default) requires all terms, mode=or matches any. " +
			"chapter restricts to a chapter id ('13') or title fragment. Returns section ids + snippets; read full text with timdft_kb_show.",
	}, s.toolKBSearch)

	addTool(s, srv, &mcp.Tool{
		Name: "timdft_kb_show",
		Description: "Read one knowledge-base section in full (section id like '13-05' from timdft_kb_search), or a whole chapter by two-digit id ('13'). Includes attachment references.",
	}, s.toolKBShow)

	addTool(s, srv, &mcp.Tool{
		Name: "timdft_kb_query",
		Description: "Three-library query: one keyword searched across the main library, attachment manual full texts and image semantic descriptions at once. Best with a single keyword.",
	}, s.toolKBQuery)

	addTool(s, srv, &mcp.Tool{
		Name:        "timdft_kb_docs",
		Description: "Search the 107 attachment manuals' full texts (deployment guides, fault case PDFs) by keyword. Returns matching manuals with content snippets.",
	}, s.toolKBDocs)

	addTool(s, srv, &mcp.Tool{
		Name:        "timdft_kb_images",
		Description: "Semantic image search over the 844 knowledge-base screenshot descriptions (topologies, configuration UIs, device photos) by description keywords. Returns image descriptions and page locations.",
	}, s.toolKBImages)
}

// ── Inputs / outputs ─────────────────────────────────────────────────

type kbSearchIn struct {
	Query   string `json:"query" jsonschema:"keywords separated by spaces"`
	Mode    string `json:"mode,omitempty" jsonschema:"and (default) or or"`
	Chapter string `json:"chapter,omitempty" jsonschema:"chapter id ('13') or title fragment to restrict"`
	Limit   *int   `json:"limit,omitempty" jsonschema:"max results (default 5)"`
}

type kbSearchOut struct {
	Hits []kb.SearchHit `json:"hits"`
}

type kbShowIn struct {
	SectionID string `json:"section_id" jsonschema:"section id (e.g. 13-05) or chapter id (13)"`
}

type kbShowOut struct {
	Section kb.Section `json:"section"`
}

type kbQueryIn struct {
	Query string `json:"query" jsonschema:"single keyword"`
	Limit *int   `json:"limit,omitempty" jsonschema:"max results per library (default 5)"`
}

type kbQueryOut struct {
	Hits []kb.QueryHit `json:"hits"`
}

type kbDocsIn struct {
	Query string `json:"query" jsonschema:"keywords"`
	Limit *int   `json:"limit,omitempty" jsonschema:"max results (default 5)"`
}

type kbDocsOut struct {
	Docs []kb.AttDoc `json:"docs"`
	Names []string   `json:"names"`
}

type kbImagesIn struct {
	Query string `json:"query" jsonschema:"description keywords"`
	Limit *int   `json:"limit,omitempty" jsonschema:"max results (default 5)"`
}

type kbImagesOut struct {
	Images []kb.ImageDesc `json:"images"`
}

func (s *Server) toolKBSearch(ctx context.Context, req *mcp.CallToolRequest, in kbSearchIn) (*mcp.CallToolResult, kbSearchOut, error) {
	if strings.TrimSpace(in.Query) == "" {
		return nil, kbSearchOut{}, fmt.Errorf("query is required")
	}
	limit := 5
	if in.Limit != nil && *in.Limit > 0 {
		limit = *in.Limit
	}
	hits, err := kb.Search(in.Query, in.Mode, in.Chapter, limit)
	if err != nil {
		return nil, kbSearchOut{}, err
	}
	s.opsAppend("timdft_kb_search", in.Query, "ok")
	return nil, kbSearchOut{Hits: hits}, nil
}

func (s *Server) toolKBShow(ctx context.Context, req *mcp.CallToolRequest, in kbShowIn) (*mcp.CallToolResult, kbShowOut, error) {
	if strings.TrimSpace(in.SectionID) == "" {
		return nil, kbShowOut{}, fmt.Errorf("section_id is required")
	}
	sec, err := kb.Show(in.SectionID)
	if err != nil {
		return nil, kbShowOut{}, err
	}
	s.opsAppend("timdft_kb_show", in.SectionID, "ok")
	return nil, kbShowOut{Section: sec}, nil
}

func (s *Server) toolKBQuery(ctx context.Context, req *mcp.CallToolRequest, in kbQueryIn) (*mcp.CallToolResult, kbQueryOut, error) {
	if strings.TrimSpace(in.Query) == "" {
		return nil, kbQueryOut{}, fmt.Errorf("query is required")
	}
	limit := 5
	if in.Limit != nil && *in.Limit > 0 {
		limit = *in.Limit
	}
	hits, err := kb.Query(in.Query, limit)
	if err != nil {
		return nil, kbQueryOut{}, err
	}
	s.opsAppend("timdft_kb_query", in.Query, "ok")
	return nil, kbQueryOut{Hits: hits}, nil
}

func (s *Server) toolKBDocs(ctx context.Context, req *mcp.CallToolRequest, in kbDocsIn) (*mcp.CallToolResult, kbDocsOut, error) {
	if strings.TrimSpace(in.Query) == "" {
		return nil, kbDocsOut{}, fmt.Errorf("query is required")
	}
	limit := 5
	if in.Limit != nil && *in.Limit > 0 {
		limit = *in.Limit
	}
	docs, err := kb.DocsSearch(in.Query, limit)
	if err != nil {
		return nil, kbDocsOut{}, err
	}
	names := make([]string, 0, len(docs))
	for _, d := range docs {
		names = append(names, d.Name)
	}
	s.opsAppend("timdft_kb_docs", in.Query, "ok")
	return nil, kbDocsOut{Docs: docs, Names: names}, nil
}

func (s *Server) toolKBImages(ctx context.Context, req *mcp.CallToolRequest, in kbImagesIn) (*mcp.CallToolResult, kbImagesOut, error) {
	if strings.TrimSpace(in.Query) == "" {
		return nil, kbImagesOut{}, fmt.Errorf("query is required")
	}
	limit := 5
	if in.Limit != nil && *in.Limit > 0 {
		limit = *in.Limit
	}
	imgs, err := kb.ImagesSearch(in.Query, limit)
	if err != nil {
		return nil, kbImagesOut{}, err
	}
	s.opsAppend("timdft_kb_images", in.Query, "ok")
	return nil, kbImagesOut{Images: imgs}, nil
}
