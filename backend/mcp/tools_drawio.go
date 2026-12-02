package mcp

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerDrawioTools installs the TIMDFT topology drawing tool group: the
// embedded 拓智图 draw.io CLI (from the serial-console-ops skill) exposed as
// native MCP tools so external agents can generate network topologies without
// reading the skill docs first.
func (s *Server) registerDrawioTools(srv *mcp.Server) {
	mcp.AddTool(srv, &mcp.Tool{
		Name: "timdft_topology",
		Description: "Create a draw.io topology from mxGraphModel XML (generate the XML per the 拓智图 rules: Cisco19 icons, straight layered layout, interface labels). Validates the XML and saves a .drawio file; returns the file path. Use timdft_topology_png / timdft_topology_pdf to render it.",
	}, s.toolTopologyCreate)

	mcp.AddTool(srv, &mcp.Tool{
		Name: "timdft_topology_png",
		Description: "Render a .drawio topology to a white-background high-resolution PNG (拓智图 deliverable).",
	}, s.toolTopologyPNG)

	mcp.AddTool(srv, &mcp.Tool{
		Name: "timdft_topology_pdf",
		Description: "Render a .drawio topology to a local PDF (拓智图 deliverable).",
	}, s.toolTopologyPDF)
}

// ── Inputs / outputs ─────────────────────────────────────────────────

type topoCreateIn struct {
	XML  string `json:"xml" jsonschema:"mxGraphModel XML of the topology (generate per 拓智图 rules)"`
	Name string `json:"name,omitempty" jsonschema:"output file base name (default topology)"`
}

type topoCreateOut struct {
	Path string `json:"path"`
}

type topoRenderIn struct {
	File string `json:"file" jsonschema:"path of the .drawio file from timdft_topology"`
}

type topoRenderOut struct {
	Path string `json:"path"`
}

// drawioDir resolves the materialized draw.io CLI directory (nil-safe).
func (s *Server) drawioDir() string {
	if s.env.DrawioDir != nil {
		return s.env.DrawioDir()
	}
	return ""
}

// outputDir resolves where deliverables are written.
func (s *Server) drawioOutputDir() string {
	if s.env.DrawioOutputDir != nil {
		return s.env.DrawioOutputDir()
	}
	return ""
}

// findNode locates node.exe (required by the draw.io CLI).
func findNode() string {
	if p, err := exec.LookPath("node.exe"); err == nil {
		return p
	}
	if p, err := exec.LookPath("node"); err == nil {
		return p
	}
	for _, candidate := range []string{
		filepath.Join(os.Getenv("USERPROFILE"), ".local", "share", "TeleAgent", "runtimes", "node", "node.exe"),
	} {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

// runDrawio executes one drawio CLI command, returning stdout.
func (s *Server) runDrawio(ctx context.Context, dir string, args ...string) (string, error) {
	node := findNode()
	if node == "" {
		return "", fmt.Errorf("node.exe not found — the draw.io CLI requires Node.js >= 18")
	}
	cmd := exec.CommandContext(ctx, node, append([]string{"cli.mjs"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return string(out), fmt.Errorf("drawio CLI failed: %s", strings.TrimSpace(string(ee.Stderr)))
		}
		return string(out), err
	}
	return string(out), nil
}

// toolTopologyCreate implements timdft_topology: validate XML → save .drawio.
func (s *Server) toolTopologyCreate(ctx context.Context, req *mcp.CallToolRequest, in topoCreateIn) (*mcp.CallToolResult, topoCreateOut, error) {
	if strings.TrimSpace(in.XML) == "" {
		return nil, topoCreateOut{}, fmt.Errorf("xml is required")
	}
	dir := s.drawioDir()
	if dir == "" {
		return nil, topoCreateOut{}, fmt.Errorf("draw.io CLI not available")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "topology"
	}
	outDir := s.drawioOutputDir()
	if outDir == "" {
		return nil, topoCreateOut{}, fmt.Errorf("output directory not configured")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, topoCreateOut{}, err
	}
	srcFile := filepath.Join(outDir, name+".src.drawio")
	dstFile := filepath.Join(outDir, name+".drawio")
	if err := os.WriteFile(srcFile, []byte(in.XML), 0o644); err != nil {
		return nil, topoCreateOut{}, err
	}
	if _, err := s.runDrawio(ctx, dir, "create", "--file", srcFile, "--out", dstFile); err != nil {
		os.Remove(srcFile)
		return nil, topoCreateOut{}, err
	}
	os.Remove(srcFile)
	s.opsAppend("timdft_topology", name, "ok")
	return nil, topoCreateOut{Path: dstFile}, nil
}

// toolTopologyPNG implements timdft_topology_png.
func (s *Server) toolTopologyPNG(ctx context.Context, req *mcp.CallToolRequest, in topoRenderIn) (*mcp.CallToolResult, topoRenderOut, error) {
	if strings.TrimSpace(in.File) == "" {
		return nil, topoRenderOut{}, fmt.Errorf("file is required")
	}
	dir := s.drawioDir()
	if dir == "" {
		return nil, topoRenderOut{}, fmt.Errorf("draw.io CLI not available")
	}
	abs, err := filepath.Abs(in.File)
	if err != nil {
		return nil, topoRenderOut{}, err
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, topoRenderOut{}, fmt.Errorf("drawio file not found: %s", in.File)
	}
	out := strings.TrimSuffix(abs, ".drawio") + ".png"
	if _, err := s.runDrawio(ctx, dir, "export", "--file", abs, "--format", "png", "--out", out); err != nil {
		return nil, topoRenderOut{}, err
	}
	s.opsAppend("timdft_topology_png", filepath.Base(out), "ok")
	return nil, topoRenderOut{Path: out}, nil
}

// toolTopologyPDF implements timdft_topology_pdf.
func (s *Server) toolTopologyPDF(ctx context.Context, req *mcp.CallToolRequest, in topoRenderIn) (*mcp.CallToolResult, topoRenderOut, error) {
	if strings.TrimSpace(in.File) == "" {
		return nil, topoRenderOut{}, fmt.Errorf("file is required")
	}
	dir := s.drawioDir()
	if dir == "" {
		return nil, topoRenderOut{}, fmt.Errorf("draw.io CLI not available")
	}
	abs, err := filepath.Abs(in.File)
	if err != nil {
		return nil, topoRenderOut{}, err
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, topoRenderOut{}, fmt.Errorf("drawio file not found: %s", in.File)
	}
	out := strings.TrimSuffix(abs, ".drawio") + ".pdf"
	if _, err := s.runDrawio(ctx, dir, "export", "--file", abs, "--format", "pdf", "--out", out); err != nil {
		return nil, topoRenderOut{}, err
	}
	s.opsAppend("timdft_topology_pdf", filepath.Base(out), "ok")
	return nil, topoRenderOut{Path: out}, nil
}
