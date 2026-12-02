package mcp

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
)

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

// ── execNetdevCommand behavioural tests ──────────────────────────────
//
// fakeDevice drives execNetdevCommand end to end: it fakes the job engine
// (Foreground), the screen snapshot (Capture) and SendKey, simulates the
// device's view machine, and records every command that would hit the
// wire. The regression surface is exactly that recording: what the caller
// sent must be what got typed.

type fakeDevice struct {
	mu      sync.Mutex
	prompt  string              // current prompt, exposed through Capture
	started []string            // every typed command, in order
	keys    []string            // every SendKey text, in order
	replies map[string][]string // cmd → scripted outputs, consumed FIFO per job
	firsts  map[int]string      // job index → output captured on its first poll
}

func newFakeDevice(prompt string) *fakeDevice {
	return &fakeDevice{prompt: prompt, replies: map[string][]string{}, firsts: map[int]string{}}
}

func (f *fakeDevice) on(cmd string, outputs ...string) *fakeDevice {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.replies[cmd] = append(f.replies[cmd], outputs...)
	return f
}

func (f *fakeDevice) wires() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.started...)
}

// StartForeground types cmd and advances the view machine like the real
// device: system-view enters the system view, return leaves every level,
// quit steps back one.
func (f *fakeDevice) StartForeground(sessionID, cmd string, hardLimitMs int) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = append(f.started, cmd)
	switch cmd {
	case "system-view":
		f.prompt = "[H3C]"
	case "return":
		f.prompt = "<H3C>"
	case "quit":
		switch {
		case strings.HasPrefix(f.prompt, "[H3C-"):
			f.prompt = "[H3C]"
		case f.prompt == "[H3C]":
			f.prompt = "<H3C>"
		}
	}
	return fmt.Sprintf("job-%d", len(f.started)), nil
}

func (f *fakeDevice) PollForeground(jobID string, offset, max int) ([]byte, []byte, int, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	if _, err := fmt.Sscanf(jobID, "job-%d", &n); err != nil || n < 1 || n > len(f.started) {
		return nil, nil, 1, StateError, fmt.Errorf("bad job id %q", jobID)
	}
	// Subsequent polls of the same job return the same content (the save
	// loop inspects the latest chunk).
	out, seen := f.firsts[n]
	if !seen {
		cmd := f.started[n-1]
		if q := f.replies[cmd]; len(q) > 0 {
			out, f.replies[cmd] = q[0], q[1:]
		} else {
			out = "ok\n"
		}
		f.firsts[n] = out
	}
	// Interactive scripts: a Y/N chunk stays "running" until a 'y' key has
	// been typed, exercising the inline-answer path.
	if yNPromptDetected(out) && !f.yAnswered() {
		return []byte(out), nil, 0, StateRunning, nil
	}
	return []byte(out), nil, 0, StateExited, nil
}

func (f *fakeDevice) yAnswered() bool {
	for _, k := range f.keys {
		if k == "y" {
			return true
		}
	}
	return false
}

func (f *fakeDevice) InterruptForeground(jobID, signal string) error { return nil }

func (f *fakeDevice) SendKey(sessionID, text, control string, sendEnter bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keys = append(f.keys, text)
	return nil
}

func (f *fakeDevice) Capture(sessionID string, tailLines int) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.prompt + " \n", nil
}

func newNetdevTestServer(dev *fakeDevice) *Server {
	return &Server{env: Env{
		Foreground:   dev,
		SendKey:      dev.SendKey,
		Capture:      dev.Capture,
		DeviceName:   func(string) string { return "H3C" },
		SessionShell: func(string) string { return "" },
		Policy:       func() Policy { return PolicyBypass },
	}}
}

// Regression for the 2026-12-02 MSR1000 console incident: a user-view
// command must be typed EXACTLY as given — previously every non-whitelisted
// command was preceded by "system-view", dragging user-view commands
// (screen-length / dir / boot …) into the system view where they always
// failed.
func TestExecNetdevUserViewCommandTypedVerbatim(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	dev.on("screen-length disable", "screen-length disabled\n<H3C>")
	s := newNetdevTestServer(dev)

	out, err := s.execNetdevCommand(context.Background(), nil, "s1", "screen-length disable")
	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if wires := dev.wires(); !reflect.DeepEqual(wires, []string{"screen-length disable"}) {
		t.Fatalf("wire = %q, want exactly [screen-length disable] with no preamble", wires)
	}
	if out == "" {
		t.Fatal("output empty")
	}
}

// A WRITE-LEVEL configuration command rejected at the user view is NEVER
// auto-retried (2026-12-02 policy fix): a false-positive vendor-error match
// could otherwise re-send a state-changing command twice. Read-only commands
// keep the climb behavior (see the read-command test below).
func TestExecNetdevConfigCommandNotRetriedOnRejection(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	dev.on("vlan 10",
		"% Unrecognized command found at '^' position.\n<H3C>",
		"[H3C]vlan 10\n[H3C]")
	dev.on("system-view", "System View: return to User View with Ctrl+Z.\n[H3C]")
	s := newNetdevTestServer(dev)

	_, err := s.execNetdevCommand(context.Background(), nil, "s1", "vlan 10")
	if err == nil {
		t.Fatal("write-level rejection must surface an error, not retry")
	}
	want := []string{"vlan 10"} // exactly once — no system-view, no resend
	if wires := dev.wires(); !reflect.DeepEqual(wires, want) {
		t.Fatalf("wire = %q, want exactly one attempt %q", wires, want)
	}
}

// A READ-ONLY command rejected at the user view still climbs: system-view
// preamble then one retry — harmless because the command changes nothing.
func TestExecNetdevReadCommandClimbsOnRejection(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	dev.on("display interface brief",
		"% Unrecognized command found at '^' position.\n<H3C>",
		"[H3C]display interface brief\n[H3C]")
	dev.on("system-view", "System View: return to User View with Ctrl+Z.\n[H3C]")
	s := newNetdevTestServer(dev)

	out, err := s.execNetdevCommand(context.Background(), nil, "s1", "display interface brief")
	if err != nil {
		t.Fatalf("err = %v, want nil (read retry should succeed)", err)
	}
	want := []string{"display interface brief", "system-view", "display interface brief"}
	if wires := dev.wires(); !reflect.DeepEqual(wires, want) {
		t.Fatalf("wire = %q, want %q", wires, want)
	}
	if !strings.Contains(out, "System View") {
		t.Fatalf("preamble echo missing from returned output: %q", out)
	}
}

// A command already valid in the current view is sent as-is — no preamble,
// no view churn.
func TestExecNetdevRightViewSentAsIs(t *testing.T) {
	dev := newFakeDevice("[H3C]")
	dev.on("vlan 10", "[H3C]vlan 10\n[H3C]")
	s := newNetdevTestServer(dev)

	_, err := s.execNetdevCommand(context.Background(), nil, "s1", "vlan 10")
	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if wires := dev.wires(); !reflect.DeepEqual(wires, []string{"vlan 10"}) {
		t.Fatalf("wire = %q, want exactly [vlan 10]", wires)
	}
}

// Unlisted user-view commands are often WRITE-level (startup — writes the
// startup config): per the no-double-execution policy, rejection in the
// system view surfaces an error instead of returning down and re-sending.
func TestExecNetdevUserViewOnlyWriteCommandNotRetried(t *testing.T) {
	dev := newFakeDevice("[H3C]")
	cmd := "startup saved-configuration flash:/main.cfg"
	dev.on(cmd,
		"% Unrecognized command found at '^' position.\n[H3C]",
		"[H3C]startup saved-configuration flash:/main.cfg\n<H3C>saved")
	dev.on("return", "[H3C]return\n<H3C>")
	s := newNetdevTestServer(dev)

	_, err := s.execNetdevCommand(context.Background(), nil, "s1", cmd)
	if err == nil {
		t.Fatal("write-level rejection must surface an error, not retry")
	}
	want := []string{cmd} // exactly one attempt
	if wires := dev.wires(); !reflect.DeepEqual(wires, want) {
		t.Fatalf("wire = %q, want exactly one attempt %q", wires, want)
	}
}

// quit is typed literally and exits ONE level from a nested view — never
// silently replaced with a full "return" to the user view.
func TestExecNetdevQuitOneLevelFromDeepView(t *testing.T) {
	dev := newFakeDevice("[H3C-GigabitEthernet0/0/1]")
	s := newNetdevTestServer(dev)

	_, err := s.execNetdevCommand(context.Background(), nil, "s1", "quit")
	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if wires := dev.wires(); !reflect.DeepEqual(wires, []string{"quit"}) {
		t.Fatalf("wire = %q, want exactly [quit]", wires)
	}
	dev.mu.Lock()
	prompt := dev.prompt
	dev.mu.Unlock()
	if prompt != "[H3C]" {
		t.Fatalf("view after quit = %q, want [H3C] (one level up, not the user view)", prompt)
	}
}

// quit from the system view is still literally quit — whatever the caller
// types is what hits the wire.
func TestExecNetdevQuitLiteralFromSystemView(t *testing.T) {
	dev := newFakeDevice("[H3C]")
	s := newNetdevTestServer(dev)

	_, err := s.execNetdevCommand(context.Background(), nil, "s1", "quit")
	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if wires := dev.wires(); !reflect.DeepEqual(wires, []string{"quit"}) {
		t.Fatalf("wire = %q, want exactly [quit] (no return substitution)", wires)
	}
}

// An undeterminable view (Password:, More, mid-output) is never climbed
// from: the probe's rejection is reported honestly and no navigation bytes
// are typed into an unidentified prompt. (Read-level command so the
// write-level no-retry guard doesn't pre-empt the undeterminable branch.)
func TestExecNetdevUnknownPromptProbeOnlyNeverClimbs(t *testing.T) {
	dev := newFakeDevice("Password:")
	dev.on("display interface brief", "% Unrecognized command found at '^' position.\n")
	s := newNetdevTestServer(dev)

	_, err := s.execNetdevCommand(context.Background(), nil, "s1", "display interface brief")
	if err == nil {
		t.Fatal("err = nil, want honest failure")
	}
	if !strings.Contains(err.Error(), "undeterminable") {
		t.Fatalf("err = %v, want undeterminable-view message", err)
	}
	if wires := dev.wires(); !reflect.DeepEqual(wires, []string{"display interface brief"}) {
		t.Fatalf("wire = %q, want exactly [display interface brief] (no blind climb)", wires)
	}
}

// save is Y/N-interactive: it pre-aligns to the user view (return echo
// included in the output) and its confirmation is answered inline the
// moment the prompt appears.
func TestExecNetdevSavePrealignsAndAnswersInline(t *testing.T) {
	dev := newFakeDevice("[H3C]")
	dev.on("return", "[H3C]return\n<H3C>")
	dev.on("save", "The current configuration will be written to the device. Continue? [Y/N]")
	s := newNetdevTestServer(dev)

	out, _ := s.execNetdevCommand(context.Background(), nil, "s1", "save")

	want := []string{"return", "save"}
	if wires := dev.wires(); !reflect.DeepEqual(wires, want) {
		t.Fatalf("wire = %q, want %q", wires, want)
	}
	if !reflect.DeepEqual(dev.keys, []string{"y"}) {
		t.Fatalf("keys = %q, want [y] answered inline", dev.keys)
	}
	if !strings.Contains(out, "return") {
		t.Fatalf("preamble echo missing from returned output: %q", out)
	}
	if !strings.Contains(out, "Continue? [Y/N]") {
		t.Fatalf("confirmation prompt missing from returned output: %q", out)
	}
}

// userViewPreamble pre-aligns Y/N commands only from a configuration view.
func TestUserViewPreamble(t *testing.T) {
	s := &Server{env: Env{}}
	s.env.DeviceName = func(sessionID string) string { return "H3C" }

	for prompt, want := range map[string]string{
		"<H3C>":  "",
		"[H3C]":  "return",
		"[H3C-GigabitEthernet0/0/1]": "return",
	} {
		s.env.Capture = func(sessionID string, tailLines int) (string, error) {
			return prompt + "\n", nil
		}
		if got := s.userViewPreamble("s1"); got != want {
			t.Errorf("userViewPreamble at %q = %q, want %q", prompt, got, want)
		}
	}
}
