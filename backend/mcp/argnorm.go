package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Argument type normalization.
//
// Some MCP clients serialize every argument as a JSON string regardless of
// the declared schema type: a boolean arrives as "true", an integer as "50".
// The SDK validates arguments against the tool's input schema BEFORE the
// handler runs, so such a call is rejected outright:
//
//	validating /properties/dry_run: type: true has type "string", want boolean
//
// For timdft_script this is fatal rather than cosmetic: dry_run defaults to
// true, and the only way to actually execute a script is to pass false —
// which the client can never express. Config delivery is therefore completely
// unreachable through such a client (field-confirmed 2026-12-04, TeleAgent).
//
// The repair is a receiving middleware that rewrites the raw arguments back
// to the types the tool declared, before validation. It is driven by each
// tool's own inferred schema — no parameter-name dictionary — so it covers
// every current and future tool, and it never touches a value that already
// satisfies the schema (a genuine string field stays a string).

// addTool registers a tool and records its inferred input schema for the
// normalization middleware. It is a drop-in replacement for mcp.AddTool.
//
// Every tool passes through here, so this is the single place that enforces the
// write-tool rules receipt gate and appends the read-tool layer reminders.
func addTool[In, Out any](s *Server, srv *mcp.Server, t *mcp.Tool, h mcp.ToolHandlerFor[In, Out]) {
	name := t.Name
	mcp.AddTool(srv, t, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		if res, blocked := s.enforceRulesReceipt(ctx, req, name); blocked {
			var zero Out
			return res, zero, nil
		}
		res, out, err := h(ctx, req, in)
		if err == nil {
			if note := layerReminder(name); note != "" {
				res = appendLayerReminder(res, out, note)
			}
		}
		return res, out, err
	})
	sch, err := jsonschema.For[In](nil)
	s.argMu.Lock()
	if s.toolNames == nil {
		s.toolNames = make(map[string]bool)
	}
	s.toolNames[name] = true
	if err != nil || sch == nil {
		s.argMu.Unlock()
		return
	}
	if s.argSchemas == nil {
		s.argSchemas = make(map[string]*jsonschema.Schema)
	}
	s.argSchemas[t.Name] = sch
	s.argMu.Unlock()
}

// addAuditedTool wraps addTool with a single audit entry for tool groups whose
// handlers do not already call s.audit. It avoids duplicate audit rows.
func addAuditedTool[In, Out any](s *Server, srv *mcp.Server, t *mcp.Tool, h mcp.ToolHandlerFor[In, Out]) {
	addTool(s, srv, t, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		res, out, err := h(ctx, req, in)
		s.audit(ctx, req, t.Name, "", "", nil, err)
		return res, out, err
	})
}

// resetArgSchemas drops recorded schemas before a re-registration (Start can
// build a fresh SDK server on a port change).
func (s *Server) resetArgSchemas() {
	s.argMu.Lock()
	s.argSchemas = make(map[string]*jsonschema.Schema)
	s.toolNames = make(map[string]bool)
	s.argMu.Unlock()
}

// normalizeArgsMiddleware repairs string-encoded scalars in tools/call
// arguments before the SDK validates them.
func (s *Server) normalizeArgsMiddleware(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		if method == "tools/call" {
			if p, ok := req.GetParams().(*mcp.CallToolParamsRaw); ok {
				s.normalizeToolArgs(p)
			}
		}
		return next(ctx, method, req)
	}
}

// normalizeToolArgs rewrites p.Arguments in place when a declared scalar
// arrived as a string. Any parse problem leaves the arguments untouched so
// the SDK reports the original, accurate validation error.
func (s *Server) normalizeToolArgs(p *mcp.CallToolParamsRaw) {
	if p == nil || len(p.Arguments) == 0 {
		return
	}
	s.argMu.RLock()
	sch := s.argSchemas[p.Name]
	s.argMu.RUnlock()
	if sch == nil {
		return
	}
	var args map[string]any
	dec := json.NewDecoder(bytes.NewReader(p.Arguments))
	dec.UseNumber()
	if err := dec.Decode(&args); err != nil || args == nil {
		return
	}
	if !coerceObject(args, sch) {
		return
	}
	out, err := json.Marshal(args)
	if err != nil {
		return
	}
	p.Arguments = out
}

// coerceObject walks an object's declared properties, repairing values in
// place. Reports whether anything changed.
func coerceObject(obj map[string]any, sch *jsonschema.Schema) bool {
	changed := false
	for name, val := range obj {
		ps := propertySchema(sch, name)
		if ps == nil {
			continue
		}
		if nv, ch := coerceValue(val, ps); ch {
			obj[name] = nv
			changed = true
		}
	}
	return changed
}

// propertySchema resolves a property's schema, looking through anyOf branches
// (a nullable field is commonly expressed as anyOf[type, null]).
func propertySchema(sch *jsonschema.Schema, name string) *jsonschema.Schema {
	if sch == nil {
		return nil
	}
	if ps, ok := sch.Properties[name]; ok && ps != nil {
		return ps
	}
	for _, br := range sch.AnyOf {
		if ps := propertySchema(br, name); ps != nil {
			return ps
		}
	}
	return nil
}

// coerceValue repairs one value against its schema, recursing into objects
// and arrays. A value that already satisfies the schema is never rewritten.
func coerceValue(val any, sch *jsonschema.Schema) (any, bool) {
	if sch == nil || val == nil {
		return val, false
	}
	types := schemaTypes(sch)

	switch v := val.(type) {
	case map[string]any:
		if coerceObject(v, sch) {
			return v, true
		}
		return val, false
	case []any:
		items := sch.Items
		if items == nil {
			return val, false
		}
		changed := false
		for i, el := range v {
			if nv, ch := coerceValue(el, items); ch {
				v[i] = nv
				changed = true
			}
		}
		return v, changed
	case string:
		if len(types) == 0 || satisfiesType("string", types) {
			return val, false // declared string (or unconstrained): keep as-is
		}
		s := strings.TrimSpace(v)
		if satisfiesType("boolean", types) {
			if strings.EqualFold(s, "true") {
				return true, true
			}
			if strings.EqualFold(s, "false") {
				return false, true
			}
		}
		if satisfiesType("integer", types) {
			if n, err := strconv.ParseInt(s, 10, 64); err == nil {
				return n, true
			}
		}
		if satisfiesType("number", types) {
			if f, err := strconv.ParseFloat(s, 64); err == nil {
				return f, true
			}
		}
		return val, false
	case json.Number:
		// Reverse drift: a declared string field arrived as a bare number.
		if len(types) > 0 && satisfiesType("string", types) &&
			!satisfiesType("integer", types) && !satisfiesType("number", types) {
			return v.String(), true
		}
		return val, false
	default:
		return val, false
	}
}

// schemaTypes collects the declared types, including anyOf branches.
func schemaTypes(sch *jsonschema.Schema) []string {
	var out []string
	if sch.Type != "" {
		out = append(out, sch.Type)
	}
	out = append(out, sch.Types...)
	for _, br := range sch.AnyOf {
		if br == nil {
			continue
		}
		if br.Type != "" {
			out = append(out, br.Type)
		}
		out = append(out, br.Types...)
	}
	return out
}

func satisfiesType(t string, types []string) bool {
	for _, x := range types {
		if x == t {
			return true
		}
	}
	return false
}
