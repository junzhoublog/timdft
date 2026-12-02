package mcp

import "testing"

func TestParseView(t *testing.T) {
	cases := []struct {
		prompt string
		state  viewState
	}{
		{"<FZ-FW>", viewUser},
		{"<Huawei>", viewUser},
		{"[FZ-FW]", viewSystem}, // system view, hostname has a dash
		{"[H3C-GigabitEthernet0/0/1]", viewDeep},
		{"[Huawei-Vlanif10]", viewDeep},
		{"[FZ-FW-policy-rule-local_mgmt_ssh_https]", viewDeep},
		{"Switch#", viewUser},
		{"R1(config)#", viewUser},
		{"", viewUnknown},
		{"some output line", viewUnknown},
	}
	for _, c := range cases {
		state, _ := parseView(c.prompt, "FZ-FW")
		if state != c.state {
			t.Errorf("parseView(%q) = %v, want %v", c.prompt, state, c.state)
		}
	}
}

func TestYNPromptDetection(t *testing.T) {
	yes := []string{
		"Are you sure to continue?[Y/N]",
		"The current configuration will be written to the device. Continue? (y/n)",
		"System will reboot, continue?[y/n]",
		"Are you sure?",
	}
	for _, s := range yes {
		if !yNPromptDetected(s) {
			t.Errorf("yNPromptDetected(%q) = false, want true", s)
		}
	}
	no := []string{
		"Info: The current configuration will be written to hda1:/vrpcfg.zip",
		"<FZ-FW>",
		"Error: Unrecognized command found at '^' position.",
	}
	for _, s := range no {
		if yNPromptDetected(s) {
			t.Errorf("yNPromptDetected(%q) = true, want false", s)
		}
	}
}

func TestAlignBeforeExecRules(t *testing.T) {
	s := &Server{env: Env{}}
	s.env.DeviceName = func(sessionID string) string { return "FZ-FW" }
	s.env.Capture = func(sessionID string, tailLines int) (string, error) {
		return "<FZ-FW>\n", nil // sitting at the user view
	}
	if p := s.alignBeforeExec("s1", "save"); p != "" {
		t.Errorf("save from user view needs no preamble, got %q", p)
	}
	if p := s.alignBeforeExec("s1", "interface GigabitEthernet0/0/1"); p != "system-view" {
		t.Errorf("interface from user view needs system-view preamble, got %q", p)
	}
	if p := s.alignBeforeExec("s1", "display version"); p != "system-view" {
		t.Errorf("display from user view gets system-view preamble under the dynamic strategy, got %q", p)
	}

	// Sitting in the system view.
	s.env.Capture = func(sessionID string, tailLines int) (string, error) {
		return "[FZ-FW]\n", nil
	}
	if p := s.alignBeforeExec("s1", "save"); p != "return" {
		t.Errorf("save from system view needs return preamble, got %q", p)
	}
	if p := s.alignBeforeExec("s1", "interface GigabitEthernet0/0/2"); p != "" {
		t.Errorf("interface from system view needs no preamble, got %q", p)
	}

	// Sitting in a deep view (security-policy rule).
	s.env.Capture = func(sessionID string, tailLines int) (string, error) {
		return "[FZ-FW-policy-rule-local_mgmt_ssh_https]\n", nil
	}
	if p := s.alignBeforeExec("s1", "save"); p != "return" {
		t.Errorf("save from deep view needs return preamble, got %q", p)
	}
	if p := s.alignBeforeExec("s1", "interface GigabitEthernet0/0/3"); p != "return\nsystem-view" {
		t.Errorf("interface from deep view needs return+system-view preamble, got %q", p)
	}
	if p := s.alignBeforeExec("s1", "security-policy"); p != "return\nsystem-view" {
		t.Errorf("security-policy from deep view needs return+system-view preamble, got %q", p)
	}
	if p := s.alignBeforeExec("s1", "reboot"); p != "return" {
		t.Errorf("reboot from deep view needs return preamble, got %q", p)
	}
	if p := s.alignBeforeExec("s1", "return"); p != "return" {
		t.Errorf("return from deep view needs return preamble, got %q", p)
	}
}
