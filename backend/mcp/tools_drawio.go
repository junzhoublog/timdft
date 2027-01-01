package mcp

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerDrawioTools installs the TIMDFT topology drawing tool group: the
// embedded 拓智图 draw.io CLI (from the serial-console-ops skill) exposed as
// native MCP tools so external agents can generate network topologies without
// reading the skill docs first.
func (s *Server) registerDrawioTools(srv *mcp.Server) {
	addAuditedTool(s, srv, &mcp.Tool{
		Name:        "timdft_topology",
		Description: "Create a draw.io topology from mxGraphModel XML (generate the XML per the 拓智图 rules: Cisco19 icons, straight layered layout, interface labels). Validates the XML and saves a .drawio file; returns the file path. Use timdft_topology_png / timdft_topology_pdf to render it.",
	}, s.toolTopologyCreate)

	addAuditedTool(s, srv, &mcp.Tool{
		Name:        "timdft_topology_png",
		Description: "Render a .drawio topology to a white-background high-resolution PNG (拓智图 deliverable).",
	}, s.toolTopologyPNG)

	addAuditedTool(s, srv, &mcp.Tool{
		Name:        "timdft_topology_pdf",
		Description: "Render a .drawio topology to a local PDF (拓智图 deliverable).",
	}, s.toolTopologyPDF)

	addAuditedTool(s, srv, &mcp.Tool{
		Name:        "timdft_topology_edit",
		Description: "Edit cells in a .drawio file (add/update/delete mxCells). ops is a JSON array of edit operations; page optionally targets a specific page.",
	}, s.toolTopologyEdit)

	addAuditedTool(s, srv, &mcp.Tool{
		Name:        "timdft_topology_pages",
		Description: "Multi-page management: list / add / rename / delete pages in a .drawio file. action=list|add|rename|delete; name for add/rename; page selector for rename/delete; xml for add's starting content.",
	}, s.toolTopologyPages)

	addAuditedTool(s, srv, &mcp.Tool{
		Name:        "timdft_drawio_library",
		Description: "Query icon libraries: list all available libraries, or get icon names for one library (e.g. huawei). Use before generating topology XML to get correct icon style names.",
	}, s.toolTopologyLibrary)

	addAuditedTool(s, srv, &mcp.Tool{
		Name:        "timdft_topology_preview",
		Description: "Start a local HTTP server for real-time browser preview of a .drawio file. Returns the URL — open it in a browser to see the live canvas.",
	}, s.toolTopologyPreview)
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

// sanitizeTopoName strips path separators and parent references from a
// user-supplied output name so the built .drawio lands inside the output
// directory (path-traversal guard for timdft_topology).
func sanitizeTopoName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	r := strings.NewReplacer(
		"/", "_", "\\", "_", ":", "_", "*", "_", "?", "_",
		"\"", "_", "<", "_", ">", "_", "|", "_",
	)
	return r.Replace(strings.TrimSpace(filepath.Base(name)))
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
	name := sanitizeTopoName(strings.TrimSpace(in.Name))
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
	// Path-traversal guard: the built file must stay inside outDir.
	dstFile := filepath.Join(outDir, name+".drawio")
	if filepath.Dir(dstFile) != outDir {
		return nil, topoCreateOut{}, fmt.Errorf("invalid name: %q", in.Name)
	}
	// Unique temp file: a fixed dstFile+".src" would let two concurrent
	// creates of the same topology overwrite each other's input.
	tmp, err := os.CreateTemp(outDir, name+".*.src")
	if err != nil {
		return nil, topoCreateOut{}, err
	}
	srcFile := tmp.Name()
	defer os.Remove(srcFile)
	if _, err := tmp.WriteString(in.XML); err != nil {
		tmp.Close()
		return nil, topoCreateOut{}, err
	}
	if err := tmp.Close(); err != nil {
		return nil, topoCreateOut{}, err
	}
	if _, err := s.runDrawio(ctx, dir, "create", "--file", srcFile, "--out", dstFile); err != nil {
		return nil, topoCreateOut{}, err
	}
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

// ── Edit ────────────────────────────────────────────────────────────

type topoEditIn struct {
	File string `json:"file" jsonschema:"path of the .drawio file from timdft_topology"`
	Ops  string `json:"ops" jsonschema:"JSON array of edit operations (add/update/delete cells)"`
	Page string `json:"page,omitempty" jsonschema:"page selector (index, name, or id:xxx)"`
}

// toolTopologyEdit implements timdft_topology_edit: edit cells in a .drawio file.
func (s *Server) toolTopologyEdit(ctx context.Context, req *mcp.CallToolRequest, in topoEditIn) (*mcp.CallToolResult, topoRenderOut, error) {
	if strings.TrimSpace(in.File) == "" || strings.TrimSpace(in.Ops) == "" {
		return nil, topoRenderOut{}, fmt.Errorf("file and ops are required")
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
	// Write ops JSON to a unique temp file (CLI reads --ops from file path);
	// a fixed abs+".ops.json" races on concurrent edits of the same file.
	tmp, err := os.CreateTemp(filepath.Dir(abs), "*.ops.json")
	if err != nil {
		return nil, topoRenderOut{}, err
	}
	tmpFile := tmp.Name()
	defer os.Remove(tmpFile)
	if _, err := tmp.WriteString(in.Ops); err != nil {
		tmp.Close()
		return nil, topoRenderOut{}, err
	}
	if err := tmp.Close(); err != nil {
		return nil, topoRenderOut{}, err
	}
	args := []string{"edit", "--file", abs, "--ops", tmpFile}
	if strings.TrimSpace(in.Page) != "" {
		args = append(args, "--page", in.Page)
	}
	if _, err := s.runDrawio(ctx, dir, args...); err != nil {
		return nil, topoRenderOut{}, err
	}
	s.opsAppend("timdft_topology_edit", filepath.Base(abs), "ok")
	return nil, topoRenderOut{Path: abs}, nil
}

// ── Multi-page management ───────────────────────────────────────────

type topoPagesIn struct {
	File   string `json:"file" jsonschema:"path of the .drawio file"`
	Action string `json:"action" jsonschema:"list | add | rename | delete"`
	Name   string `json:"name,omitempty" jsonschema:"new page name (add/rename)"`
	Page   string `json:"page,omitempty" jsonschema:"page selector for rename/delete"`
	XML    string `json:"xml,omitempty" jsonschema:"starting mxGraphModel XML (add only)"`
}

// toolTopologyPages implements timdft_topology_pages: list/add/rename/delete pages.
func (s *Server) toolTopologyPages(ctx context.Context, req *mcp.CallToolRequest, in topoPagesIn) (*mcp.CallToolResult, topoRenderOut, error) {
	if strings.TrimSpace(in.File) == "" || strings.TrimSpace(in.Action) == "" {
		return nil, topoRenderOut{}, fmt.Errorf("file and action are required")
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
	var out string
	switch strings.ToLower(strings.TrimSpace(in.Action)) {
	case "list":
		out, err = s.runDrawio(ctx, dir, "list-pages", "--file", abs)
	case "add":
		if strings.TrimSpace(in.Name) == "" {
			return nil, topoRenderOut{}, fmt.Errorf("name is required for add")
		}
		args := []string{"add-page", "--file", abs, "--name", in.Name}
		if strings.TrimSpace(in.XML) != "" {
			// Unique temp XML file for --xml (fixed name races on concurrency).
			tmp, werr := os.CreateTemp(filepath.Dir(abs), "*.page-xml")
			if werr != nil {
				return nil, topoRenderOut{}, werr
			}
			tmpXML := tmp.Name()
			defer os.Remove(tmpXML)
			if _, werr := tmp.WriteString(in.XML); werr != nil {
				tmp.Close()
				return nil, topoRenderOut{}, werr
			}
			if werr := tmp.Close(); werr != nil {
				return nil, topoRenderOut{}, werr
			}
			args = append(args, "--xml", tmpXML)
		}
		out, err = s.runDrawio(ctx, dir, args...)
	case "rename":
		if strings.TrimSpace(in.Page) == "" || strings.TrimSpace(in.Name) == "" {
			return nil, topoRenderOut{}, fmt.Errorf("page and name are required for rename")
		}
		out, err = s.runDrawio(ctx, dir, "rename-page", "--file", abs, "--page", in.Page, "--new-name", in.Name)
	case "delete":
		if strings.TrimSpace(in.Page) == "" {
			return nil, topoRenderOut{}, fmt.Errorf("page is required for delete")
		}
		out, err = s.runDrawio(ctx, dir, "delete-page", "--file", abs, "--page", in.Page)
	default:
		return nil, topoRenderOut{}, fmt.Errorf("unknown action %q (use list/add/rename/delete)", in.Action)
	}
	if err != nil {
		return nil, topoRenderOut{}, err
	}
	s.opsAppend("timdft_topology_pages", in.Action, "ok")
	return nil, topoRenderOut{Path: out}, nil
}

// ── Icon library ──────────────────────────────────────────────────

type topoLibraryIn struct {
	ID string `json:"id,omitempty" jsonschema:"library id (e.g. huawei); omit for list-all"`
}

type topoLibraryOut struct {
	Output string `json:"output"`
}

// toolTopologyLibrary implements timdft_drawio_library: list icon libraries or query one.
func (s *Server) toolTopologyLibrary(ctx context.Context, req *mcp.CallToolRequest, in topoLibraryIn) (*mcp.CallToolResult, topoLibraryOut, error) {
	dir := s.drawioDir()
	if dir == "" {
		return nil, topoLibraryOut{}, fmt.Errorf("draw.io CLI not available")
	}
	var out string
	var err error
	if strings.TrimSpace(in.ID) == "" {
		out, err = s.runDrawio(ctx, dir, "libraries")
	} else {
		out, err = s.runDrawio(ctx, dir, "library", "--id", in.ID)
	}
	if err != nil {
		return nil, topoLibraryOut{}, err
	}
	s.opsAppend("timdft_drawio_library", in.ID, "ok")
	return nil, topoLibraryOut{Output: out}, nil
}

// ── Online preview ──────────────────────────────────────────────────

type topoPreviewIn struct {
	File string `json:"file" jsonschema:"path of the .drawio file"`
	Port string `json:"port,omitempty" jsonschema:"preview port (default 6010)"`
}

type topoPreviewOut struct {
	URL  string `json:"url"`
	Port string `json:"port"`
}

// previewProc tracks one preview node process; done is closed by the
// reaper goroutine once Wait returns, so stop paths can wait for real
// process exit instead of leaking zombies/handles.
type previewProc struct {
	cmd  *exec.Cmd
	done chan struct{}
}

// toolTopologyPreview implements timdft_topology_preview: start a local HTTP
// server for real-time browser preview. The preview process is registered in
// the server's preview table: starting another preview on the same port kills
// the previous one (no process leaks), and the process deliberately does NOT
// bind to the request context (which dies when the MCP call returns).
func (s *Server) toolTopologyPreview(ctx context.Context, req *mcp.CallToolRequest, in topoPreviewIn) (*mcp.CallToolResult, topoPreviewOut, error) {
	if strings.TrimSpace(in.File) == "" {
		return nil, topoPreviewOut{}, fmt.Errorf("file is required")
	}
	dir := s.drawioDir()
	if dir == "" {
		return nil, topoPreviewOut{}, fmt.Errorf("draw.io CLI not available")
	}
	abs, err := filepath.Abs(in.File)
	if err != nil {
		return nil, topoPreviewOut{}, err
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, topoPreviewOut{}, fmt.Errorf("drawio file not found: %s", in.File)
	}
	port := strings.TrimSpace(in.Port)
	if port == "" {
		port = "6010"
	}
	node := findNode()
	if node == "" {
		return nil, topoPreviewOut{}, fmt.Errorf("node.exe not found")
	}
	// Serialize the whole replacement flow: two concurrent previews on one
	// port must not both start (the loser's process would be untracked).
	s.previewMu.Lock()
	defer s.previewMu.Unlock()
	s.stopPreviewLocked(port)
	// Detached: context.Background() so the server outlives the MCP call.
	cmd := exec.CommandContext(context.Background(), node, "cli.mjs", "preview", "--file", abs, "--port", port)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return nil, topoPreviewOut{}, fmt.Errorf("failed to start preview: %w", err)
	}
	p := &previewProc{cmd: cmd, done: make(chan struct{})}
	s.mu.Lock()
	if s.previews == nil {
		s.previews = map[string]*previewProc{}
	}
	s.previews[port] = p
	s.mu.Unlock()
	// Reap the process on natural exit and drop its map entry (only when
	// the entry still points at this process — a replacement owns it now).
	go func() {
		_ = cmd.Wait()
		close(p.done)
		s.mu.Lock()
		if s.previews[port] == p {
			delete(s.previews, port)
		}
		s.mu.Unlock()
	}()
	// cmd.Start only proves the process exists, not that the port listens.
	// Probe briefly so a busy port / instant crash surfaces as an error
	// instead of a dead URL.
	if err := waitPreviewReady(port, p.done, 3*time.Second); err != nil {
		s.stopPreviewLocked(port)
		return nil, topoPreviewOut{}, err
	}
	s.opsAppend("timdft_topology_preview", filepath.Base(abs), "ok")
	return nil, topoPreviewOut{
		URL:  fmt.Sprintf("http://127.0.0.1:%s", port),
		Port: port,
	}, nil
}

// waitPreviewReady polls the preview port until it accepts TCP connections,
// the process exits, or the timeout elapses.
func waitPreviewReady(port string, done <-chan struct{}, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		select {
		case <-done:
			return fmt.Errorf("preview process exited before listening on port %s (port busy?)", port)
		default:
		}
		conn, err := net.DialTimeout("tcp", "127.0.0.1:"+port, 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("preview did not start listening on port %s within %s", port, timeout)
		}
		time.Sleep(150 * time.Millisecond)
	}
}

// stopPreviewLocked kills the preview server on the given port, if any, and
// waits briefly for the process to actually exit. Caller holds previewMu.
func (s *Server) stopPreviewLocked(port string) {
	s.mu.Lock()
	p := s.previews[port]
	delete(s.previews, port)
	s.mu.Unlock()
	if p == nil || p.cmd.Process == nil {
		return
	}
	_ = p.cmd.Process.Kill()
	select {
	case <-p.done:
	case <-time.After(3 * time.Second):
	}
}

// stopAllPreviews tears down every tracked preview (used on Server.stop).
func (s *Server) stopAllPreviews() {
	s.previewMu.Lock()
	defer s.previewMu.Unlock()
	s.mu.Lock()
	ports := make([]string, 0, len(s.previews))
	for port := range s.previews {
		ports = append(ports, port)
	}
	s.mu.Unlock()
	for _, port := range ports {
		s.stopPreviewLocked(port)
	}
}
