package mcp

import "testing"

func TestParseView(t *testing.T) {
	cases := []struct {
		prompt string
		state  viewState
		ctx    string
	}{
		{"<FZ-FW>", viewUser, "FZ-FW"},
		{"<Huawei>", viewUser, "Huawei"},
		{"[FZ-FW]", viewSystem, "FZ-FW"},
		{"[~HUAWEI]", viewSystem, "HUAWEI"},
		{"[H3C-GigabitEthernet0/0/1]", viewSub, "H3C-GigabitEthernet0/0/1"},
		{"[Huawei-Vlanif10]", viewSub, "Huawei-Vlanif10"},
		{"Switch#", viewUser, "Switch"},
		{"R1(config)#", viewUser, "R1"},
		{"", viewUnknown, ""},
		{"some output line", viewUnknown, ""},
	}
	for _, c := range cases {
		state, ctx := parseView(c.prompt)
		if state != c.state || ctx != c.ctx {
			t.Errorf("parseView(%q) = (%v, %q), want (%v, %q)", c.prompt, state, ctx, c.state, c.ctx)
		}
	}
}

func TestAlignBeforeExecRules(t *testing.T) {
	s := &Server{env: Env{}}
	s.env.Capture = func(sessionID string, tailLines int) (string, error) {
		return "<FZ-FW>\n", nil // sitting at the user view
	}
	if p := s.alignBeforeExec("s1", "save"); p != "" {
		t.Errorf("save from user view needs no preamble, got %q", p)
	}
	if p := s.alignBeforeExec("s1", "interface GigabitEthernet0/0/1"); p != "system-view" {
		t.Errorf("interface from user view needs system-view preamble, got %q", p)
	}
	if p := s.alignBeforeExec("s1", "display version"); p != "" {
		t.Errorf("display needs no preamble, got %q", p)
	}

	// Sitting in a configuration view.
	s.env.Capture = func(sessionID string, tailLines int) (string, error) {
		return "[FZ-FW-GigabitEthernet0/0/1]\n", nil
	}
	if p := s.alignBeforeExec("s1", "save"); p != "return" {
		t.Errorf("save from config view needs return preamble, got %q", p)
	}
	if p := s.alignBeforeExec("s1", "return"); p != "return" {
		t.Errorf("return from config view needs return preamble, got %q", p)
	}
	if p := s.alignBeforeExec("s1", "interface GigabitEthernet0/0/2"); p != "" {
		t.Errorf("interface from a config view needs no preamble, got %q", p)
	}
	if p := s.alignBeforeExec("s1", "system-view"); p != "" {
		t.Errorf("system-view from a config view needs no preamble, got %q", p)
	}
}
