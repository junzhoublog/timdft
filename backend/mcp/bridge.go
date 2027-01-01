package mcp

import (
	"context"
	"regexp"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// RemoteToolSpec describes one tool discovered on an internal MCP client (e.g.
// the Playwright client) that should be re-exposed on this MCP server so
// external agents get the same capability.
type RemoteToolSpec struct {
	Name        string
	Description string
	// InputSchema carries the remote tool's own input schema from tools/list.
	// Re-exposing it lets external agents see the real parameter names and
	// required fields instead of an empty object schema (F67).
	InputSchema any
}

// BridgeCall forwards a bridged tool invocation to the internal client.
type BridgeCall func(ctx context.Context, name string, args map[string]any) (string, error)

type bridgeOut struct {
	Text string `json:"text"`
}

// BridgeRemoteTools (re)registers forwarding tools on the live SDK server under
// prefix+Name, so external MCP agents receive the full remote toolset (e.g.
// Playwright) through this server. Re-bridging replaces same-named tools.
//
// Playwright calls additionally:
//   - accept an optional TIMDFT `session_id` argument that focuses that browser
//     session on the shared CDP proxy (the argument is stripped before the call
//     is forwarded to the Playwright server);
//   - grade browser_click by the click target's real page label (looked up from
//     the Playwright snapshot by ref) when available;
//   - mirror the native browser tools' side effects (F53 save reminder state and
//     the anti-injection observed-output buffer for snapshot text).
func (s *Server) BridgeRemoteTools(prefix string, tools []RemoteToolSpec, call BridgeCall) {
	s.mu.Lock()
	sdk := s.sdk
	s.mu.Unlock()
	if sdk == nil {
		return
	}
	isPlaywright := strings.HasPrefix(prefix, "playwright_")
	for _, t := range tools {
		spec := t
		name := prefix + spec.Name
		desc := spec.Description + " [bridged from internal " + strings.TrimSuffix(prefix, "_") + " client]"
		if isPlaywright {
			desc += " Optional `session_id` (TIMDFT extension): focus that browser session (list_sessions, type browser) on the shared CDP proxy before the call."
		}
		tool := &mcp.Tool{
			Name:        name,
			Description: desc,
			InputSchema: bridgeInputSchema(spec.InputSchema),
		}
		addTool(s, sdk, tool, func(ctx context.Context, req *mcp.CallToolRequest, in map[string]any) (*mcp.CallToolResult, bridgeOut, error) {
			focusSID := ""
			if isPlaywright {
				sid, err := s.focusPlaywrightSessionArg(in)
				if err != nil {
					return nil, bridgeOut{}, err
				}
				focusSID = sid
			}
			risk := bridgeRisk(spec.Name, in)
			cmdLabel := name
			clickLabel := ""
			if isPlaywright && spec.Name == "browser_click" {
				clickLabel = s.playwrightClickLabel(ctx, call, in)
				if clickLabel != "" {
					cmdLabel = name + " " + clickLabel
					// The resolved page label decides the grade: a disruptive
					// label must not be hidden by a bland description, and a
					// benign label must not inherit a dangerous description.
					if classifyBrowserTarget(clickLabel) == RiskDangerous {
						risk = RiskDangerous
					} else {
						risk = RiskWrite
					}
				}
			}
			if err := s.gateExec(ctx, req, focusSID, cmdLabel, risk); err != nil {
				return nil, bridgeOut{}, err
			}
			out, err := call(ctx, spec.Name, in)
			// Do not audit raw bridge arguments: browser/form payloads may contain
			// credentials. The qualified tool name still closes the audit gap.
			s.audit(ctx, req, name, focusSID, "", nil, err)
			if err != nil {
				return nil, bridgeOut{}, err
			}
			if isPlaywright {
				out = s.playwrightAfterCall(spec.Name, clickLabel, focusSID, out)
			}
			return nil, bridgeOut{Text: out}, nil
		})
	}
}

// bridgeInputSchema re-exposes the remote tool's own input schema so external
// agents see the real parameter names (F67). Only a JSON object schema with
// type=="object" is passed through: the SDK panics on anything else, and a
// malformed remote schema must not take the whole MCP server down. A nil
// return keeps the legacy empty-object schema for map-typed bridge handlers.
func bridgeInputSchema(raw any) any {
	switch m := raw.(type) {
	case map[string]any:
		if len(m) == 0 {
			return nil
		}
		if typ, _ := m["type"].(string); typ != "object" {
			return nil
		}
		return m
	case *jsonschema.Schema:
		if m == nil || m.Type != "object" {
			return nil
		}
		return m
	default:
		return nil
	}
}

// focusPlaywrightSessionArg consumes the optional session_id argument of a
// bridged Playwright call: it resolves the browser session, points the shared
// CDP proxy at its port and returns the session id. The argument is removed so
// the Playwright server does not see an unknown field.
func (s *Server) focusPlaywrightSessionArg(args map[string]any) (string, error) {
	if args == nil {
		return "", nil
	}
	raw, ok := args["session_id"]
	if !ok {
		return "", nil
	}
	delete(args, "session_id")
	sid, _ := raw.(string)
	sid = strings.TrimSpace(sid)
	if sid == "" {
		return "", nil
	}
	resolved, err := s.resolveBrowserSessionID(sid)
	if err != nil {
		return "", err
	}
	if s.env.BrowserPort != nil {
		port, err := s.env.BrowserPort(resolved)
		if err != nil {
			return "", err
		}
		if s.env.BrowserFocus != nil {
			s.env.BrowserFocus(port)
		}
	}
	return resolved, nil
}

// playwrightRefRe matches Playwright snapshot refs: "e12" or the frame-prefixed
// form "f1e12" (the Playwright snapshot uses the frame prefix when the page
// lives inside an iframe, e.g. the embedded device Web UI).
var playwrightRefRe = regexp.MustCompile(`^(?:f\d+)?e\d+$`)

// playwrightClickLabel resolves the click target's real page label: the
// snapshot ref (target=e3 / f1e3) is looked up in the current Playwright
// snapshot and its quoted name wins over the caller-supplied element
// description, so the dangerous-label grading cannot be dodged by writing a
// bland description.
func (s *Server) playwrightClickLabel(ctx context.Context, call BridgeCall, args map[string]any) string {
	target := bridgeStringArg(args, "target")
	if target != "" && playwrightRefRe.MatchString(target) {
		if name := snapshotRefLabel(ctx, call, target); name != "" {
			return name
		}
	}
	return bridgeStringArg(args, "element")
}

// snapshotRefLabel fetches the Playwright aria snapshot and returns the quoted
// accessible name on the line carrying ref=<ref> ("" when not found).
func snapshotRefLabel(ctx context.Context, call BridgeCall, ref string) string {
	out, err := call(ctx, "browser_snapshot", map[string]any{})
	if err != nil || strings.TrimSpace(out) == "" {
		return ""
	}
	refRe := regexp.MustCompile(`\bref=` + regexp.QuoteMeta(ref) + `\b`)
	nameRe := regexp.MustCompile(`"([^"]+)"`)
	for _, line := range strings.Split(out, "\n") {
		if !refRe.MatchString(line) {
			continue
		}
		if m := nameRe.FindStringSubmatch(line); len(m) == 2 {
			return m[1]
		}
		return ""
	}
	return ""
}

// playwrightAfterCall mirrors the native browser tools' side effects for
// bridged Playwright calls: the F53 "remember to save" reminder state and the
// anti-injection observed-output buffer for page text.
func (s *Server) playwrightAfterCall(toolName, clickLabel, focusSID, out string) string {
	key := focusSID
	if key == "" {
		if resolved, err := s.resolveBrowserSessionID(""); err == nil {
			key = resolved
		}
	}
	switch toolName {
	case "browser_click":
		if clickLabel == "" {
			return out
		}
		switch {
		case browserSaveClick(clickLabel):
			clearBrowserUnsaved(key)
		case browserSignOutClick(clickLabel):
		case classifyBrowserTarget(clickLabel) >= RiskWrite:
			markBrowserUnsaved(key)
			out = appendBridgeLine(out, browserSaveReminder)
		}
	case "browser_snapshot":
		s.noteObservedOutput(out, "")
		if browserUnsaved(key) {
			out = appendBridgeLine(out, browserSnapshotSaveReminder)
		}
	}
	return out
}

func appendBridgeLine(out, line string) string {
	if strings.TrimSpace(out) == "" {
		return line
	}
	return out + "\n" + line
}

// bridgeRisk grades bridged tools: read-only inspection tools are read-level,
// everything else (interaction / navigation / evaluation) is write-level so the
// approval policy still guards state changes. The Wireshark read-only status and
// analysis helpers are read-level too; capture_live remains write-level.
//
// A few Playwright calls are promoted to dangerous-level: a click whose element
// description names a disruptive action (reboot / factory reset … — the same
// label grading as the native browser_click), arbitrary page JavaScript
// (browser_evaluate) or arbitrary Playwright code (browser_run_code_unsafe),
// and accepting a page dialog (browser_handle_dialog accept=true — usually the
// confirmation of a disruptive action).
func bridgeRisk(name string, args map[string]any) RiskClass {
	switch {
	case name == "status",
		name == "list_interfaces",
		name == "capture_guide",
		name == "get_protocols",
		name == "get_packet_statistics",
		name == "conversation_stats",
		name == "io_stat",
		name == "extract_fields",
		strings.HasPrefix(name, "analyze_"):
		return RiskRead
	case strings.Contains(name, "snapshot"),
		strings.Contains(name, "screenshot"),
		strings.Contains(name, "console_messages"),
		strings.Contains(name, "network_requests"),
		strings.HasSuffix(name, "_tabs"):
		return RiskRead
	case name == "browser_evaluate", name == "browser_run_code_unsafe":
		return RiskDangerous
	case name == "browser_handle_dialog":
		if accept, ok := args["accept"].(bool); ok && accept {
			return RiskDangerous
		}
		return RiskWrite
	case name == "browser_click":
		if label := bridgeStringArg(args, "element"); label != "" && classifyBrowserTarget(label) == RiskDangerous {
			return RiskDangerous
		}
		return RiskWrite
	default:
		return RiskWrite
	}
}

// bridgeStringArg returns the first non-empty string argument among keys.
func bridgeStringArg(args map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := args[k].(string); ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// RunBuiltinRemoteTool runs a built-in AI call to an mcpclient-backed remote
// toolset (mcp__playwright__* / mcp__wireshark__*) under the same gate the
// external bridge applies (F69). The built-in AI reaches these tools directly
// through the mcpclient manager (no bridge), so without this wrapper the
// bridge's risk grading, approval and Playwright post-processing would be
// skipped: browser_evaluate / run_code_unsafe / disruptive clicks would run
// without confirmation, and session_id focusing / save reminder / the
// observed-output buffer would not apply.
//
// server is "playwright" or "wireshark"; tool is the bare remote tool name;
// call forwards to the internal client. Mirrors the BridgeRemoteTools handler.
func (s *Server) RunBuiltinRemoteTool(ctx context.Context, server, tool string, args map[string]any, call BridgeCall) (string, error) {
	if server != "playwright" && server != "wireshark" {
		return call(ctx, tool, args)
	}
	if args == nil {
		args = map[string]any{}
	}
	isPlaywright := server == "playwright"
	focusSID := ""
	if isPlaywright {
		sid, err := s.focusPlaywrightSessionArg(args)
		if err != nil {
			return "", err
		}
		focusSID = sid
	}
	risk := bridgeRisk(tool, args)
	cmdLabel := server + "_" + tool
	clickLabel := ""
	if isPlaywright && tool == "browser_click" {
		clickLabel = s.playwrightClickLabel(ctx, call, args)
		if clickLabel != "" {
			cmdLabel = cmdLabel + " " + clickLabel
			if classifyBrowserTarget(clickLabel) == RiskDangerous {
				risk = RiskDangerous
			} else {
				risk = RiskWrite
			}
		}
	}
	if err := s.gateExec(ctx, nil, focusSID, cmdLabel, risk); err != nil {
		return "", err
	}
	out, err := call(ctx, tool, args)
	s.audit(ctx, nil, server+"_"+tool, focusSID, "", nil, err)
	if err != nil {
		return "", err
	}
	if isPlaywright {
		out = s.playwrightAfterCall(tool, clickLabel, focusSID, out)
	}
	return out, nil
}
