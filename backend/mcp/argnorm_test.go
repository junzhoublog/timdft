package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func schemaOf(t *testing.T, typ string) *jsonschema.Schema {
	t.Helper()
	return &jsonschema.Schema{Type: typ}
}

// TestCoerceValueRepairsStringEncodedScalars covers the client drift that
// made timdft_script unreachable: every argument arrives as a JSON string.
func TestCoerceValueRepairsStringEncodedScalars(t *testing.T) {
	cases := []struct {
		name  string
		val   any
		sch   *jsonschema.Schema
		want  any
		wantC bool
	}{
		{"bool true", "true", schemaOf(t, "boolean"), true, true},
		{"bool false", "false", schemaOf(t, "boolean"), false, true},
		{"bool mixed case", "False", schemaOf(t, "boolean"), false, true},
		{"bool padded", "  true  ", schemaOf(t, "boolean"), true, true},
		{"int", "50", schemaOf(t, "integer"), int64(50), true},
		{"negative int", "-3", schemaOf(t, "integer"), int64(-3), true},
		{"number", "1.5", schemaOf(t, "number"), 1.5, true},
		{"already bool", true, schemaOf(t, "boolean"), true, false},
		{"already int", json.Number("50"), schemaOf(t, "integer"), json.Number("50"), false},
		{"genuine string kept", "hello", schemaOf(t, "string"), "hello", false},
		{"numeric string kept when string declared", "50", schemaOf(t, "string"), "50", false},
		{"unparseable bool left alone", "maybe", schemaOf(t, "boolean"), "maybe", false},
		{"unparseable int left alone", "12x", schemaOf(t, "integer"), "12x", false},
		{"nullable anyOf bool", "false", &jsonschema.Schema{
			AnyOf: []*jsonschema.Schema{{Type: "boolean"}, {Type: "null"}},
		}, false, true},
		{"string or bool stays string", "false", &jsonschema.Schema{
			Types: []string{"string", "boolean"},
		}, "false", false},
		{"reverse drift number to string", json.Number("7"), schemaOf(t, "string"), "7", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, changed := coerceValue(c.val, c.sch)
			if changed != c.wantC {
				t.Fatalf("changed=%v want %v", changed, c.wantC)
			}
			if got != c.want {
				t.Fatalf("got %#v want %#v", got, c.want)
			}
		})
	}
}

// TestCoerceObjectRecurses checks nested objects and arrays are repaired too.
func TestCoerceObjectRecurses(t *testing.T) {
	sch := &jsonschema.Schema{
		Type: "object",
		Properties: map[string]*jsonschema.Schema{
			"flag": {Type: "boolean"},
			"nested": {Type: "object", Properties: map[string]*jsonschema.Schema{
				"count": {Type: "integer"},
			}},
			"items": {Type: "array", Items: &jsonschema.Schema{Type: "integer"}},
			"name":  {Type: "string"},
		},
	}
	obj := map[string]any{
		"flag":   "true",
		"nested": map[string]any{"count": "9"},
		"items":  []any{"1", "2"},
		"name":   "42",
	}
	if !coerceObject(obj, sch) {
		t.Fatal("expected changes")
	}
	if obj["flag"] != true {
		t.Fatalf("flag=%#v", obj["flag"])
	}
	if obj["nested"].(map[string]any)["count"] != int64(9) {
		t.Fatalf("nested=%#v", obj["nested"])
	}
	arr := obj["items"].([]any)
	if arr[0] != int64(1) || arr[1] != int64(2) {
		t.Fatalf("items=%#v", arr)
	}
	if obj["name"] != "42" {
		t.Fatalf("declared string was rewritten: %#v", obj["name"])
	}
}

// argnormProbeIn mirrors the real drift surface: a nullable bool, a nullable
// int and a genuine string.
type argnormProbeIn struct {
	DryRun *bool  `json:"dry_run,omitempty"`
	Lines  *int   `json:"lines,omitempty"`
	Text   string `json:"text"`
}

type argnormProbeOut struct {
	Dry   bool   `json:"dry"`
	Lines int    `json:"lines"`
	Text  string `json:"text"`
}

// TestNormalizeMiddlewareRunsBeforeValidation is the end-to-end proof: a
// client that stringifies every argument must still reach the handler with
// real types. Without the middleware the SDK rejects the call outright.
func TestNormalizeMiddlewareRunsBeforeValidation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	s := NewServer(Env{})
	srv := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	srv.AddReceivingMiddleware(s.normalizeArgsMiddleware)
	addTool(s, srv, &sdk.Tool{Name: "probe", Description: "probe"},
		func(ctx context.Context, req *sdk.CallToolRequest, in argnormProbeIn) (*sdk.CallToolResult, argnormProbeOut, error) {
			out := argnormProbeOut{Text: in.Text}
			if in.DryRun != nil {
				out.Dry = *in.DryRun
			}
			if in.Lines != nil {
				out.Lines = *in.Lines
			}
			return nil, out, nil
		})

	st, ct := sdk.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()

	// Exactly what the field client sends: booleans and integers as strings.
	res, err := cs.CallTool(ctx, &sdk.CallToolParams{
		Name: "probe",
		Arguments: map[string]any{
			"dry_run": "false",
			"lines":   "50",
			"text":    "42",
		},
	})
	if err != nil {
		t.Fatalf("call failed: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool rejected string-encoded args: %+v", res.Content)
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var got argnormProbeOut
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Dry != false {
		t.Fatalf("dry_run not coerced to false: %+v", got)
	}
	if got.Lines != 50 {
		t.Fatalf("lines not coerced to 50: %+v", got)
	}
	if got.Text != "42" {
		t.Fatalf("declared string field was altered: %+v", got)
	}
}

// TestTimdftScriptAcceptsStringDryRun reproduces the field blocker on the
// real tool: dry_run defaults to true, so a client that can only send "false"
// as a string could never execute a script.
func TestTimdftScriptAcceptsStringDryRun(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	s := newJobTestServer(&fakeForeground{}, &jobFakeExec{}, func() string { return ModeForeground })
	srv := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	srv.AddReceivingMiddleware(s.normalizeArgsMiddleware)
	s.registerTools(srv)

	st, ct := sdk.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()

	for _, dry := range []string{"true", "false"} {
		res, err := cs.CallTool(ctx, &sdk.CallToolParams{
			Name: "timdft_script",
			Arguments: map[string]any{
				"session_id": "s1",
				"script":     "# comment only\ndisplay clock",
				"dry_run":    dry,
			},
		})
		if err != nil {
			t.Fatalf("dry_run=%q call failed: %v", dry, err)
		}
		if res.IsError {
			txt := ""
			for _, c := range res.Content {
				if tc, ok := c.(*sdk.TextContent); ok {
					txt += tc.Text
				}
			}
			if strings.Contains(txt, "validating") {
				t.Fatalf("dry_run=%q still rejected by schema: %s", dry, txt)
			}
		}
	}
}
