package mcp

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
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
		// Huawei two-phase commit: "~" committed, "*" changed-but-uncommitted.
		// Both are the SYSTEM view, never a nested one.
		{"[~FZ-FW]", viewSystem},
		{"[*FZ-FW]", viewSystem},
		{"[*FZ-FW-GigabitEthernet0/0/1]", viewDeep},
		{"Switch#", viewUser},
		// Cisco/Ruijie/ZTE: (config) is global configuration, (config-*) deeper.
		{"R1(config)#", viewSystem},
		{"R1(config-if)#", viewDeep},
		{"R1(config-line)#", viewDeep},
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

// Huawei's uncommitted-change prompt must be recognised as a vendor prompt at
// all: failing prompt detection left the job with no completion signal and it
// ran to its hard timeout on every command.
func TestNetdevPromptRecognisesHuaweiCommitMarkers(t *testing.T) {
	for _, p := range []string{"[~FZ-FW]", "[*FZ-FW]", "[*FZ-FW-GigabitEthernet0/0/1]"} {
		if !isNetdevPromptLine(p) {
			t.Errorf("isNetdevPromptLine(%q) = false, want true", p)
		}
	}
}

// The climb vocabulary must follow the vendor implied by the prompt style;
// Huawei's system-view/return are invalid on Cisco/Ruijie/ZTE.
func TestNavCommandsByVendor(t *testing.T) {
	cases := []struct{ prompt, enter, exit string }{
		{"<FZ-FW>", "system-view", "return"},
		{"[FZ-FW]", "system-view", "return"},
		{"[*FZ-FW]", "system-view", "return"},
		{"R1>", "configure terminal", "end"},
		{"R1#", "configure terminal", "end"},
		{"R1(config)#", "configure terminal", "end"},
		{"R1(config-if)#", "configure terminal", "end"},
	}
	for _, c := range cases {
		enter, exit := navCommands(c.prompt)
		if enter != c.enter || exit != c.exit {
			t.Errorf("navCommands(%q) = (%q,%q), want (%q,%q)", c.prompt, enter, exit, c.enter, c.exit)
		}
	}
}

// A padded or tab-separated command must still reach the pre-aligned
// interactive path: missing it hung save/reboot/reload on their Y/N prompt.
func TestCommandHeadWhitespaceRobust(t *testing.T) {
	cases := []struct{ cmd, want string }{
		{"save", "save"},
		{"  save", "save"},
		{"\tsave\tflash:/x.cfg", "save"},
		{"SAVE flash:/x.cfg", "save"},
		{"  reboot  ", "reboot"},
		{"display version", "display"},
		{"   ", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := commandHead(c.cmd); got != c.want {
			t.Errorf("commandHead(%q) = %q, want %q", c.cmd, got, c.want)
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

// fakeValidConfig is a minimal capture that passes discipline.ValidateBackup
// (>= 200 bytes, ends with return) — used by tests that trigger a first-login
// backup (O7: an unrealistically small capture is now refused).
func fakeValidConfig() string {
	return "display current-configuration\n" +
		strings.Repeat("#\ninterface Vlan-interface1\n description test\n", 5) +
		"#\nreturn\n<H3C>"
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

// A WRITE-LEVEL configuration command REJECTED at the user view never ran, so
// climbing one view and re-sending it once is safe (2026-12-04 refinement of
// the 2026-12-02 no-double-execution policy). The original blanket ban existed
// because the error match was a whole-output substring test: a command whose
// output merely quoted "failed to" looked rejected and was re-sent. Retry is
// now gated on a line-anchored parse rejection, which means nothing executed.
func TestExecNetdevConfigCommandClimbsOnGenuineRejection(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	dev.on("vlan 10",
		"% Unrecognized command found at '^' position.\n<H3C>",
		"[H3C]vlan 10\n[H3C]")
	dev.on("system-view", "System View: return to User View with Ctrl+Z.\n[H3C]")
	s := newNetdevTestServer(dev)

	_, err := s.execNetdevCommand(context.Background(), nil, "s1", "vlan 10")
	if err != nil {
		t.Fatalf("err = %v, want nil (a rejected write command never ran)", err)
	}
	want := []string{"vlan 10", "system-view", "vlan 10"}
	if wires := dev.wires(); !reflect.DeepEqual(wires, want) {
		t.Fatalf("wire = %q, want %q", wires, want)
	}
}

// An ACCEPTED-then-failed write command must never be re-sent: it may already
// have changed state. This is the case the no-double-execution policy protects.
func TestExecNetdevWriteCommandNotRetriedAfterExecutionFailure(t *testing.T) {
	dev := newFakeDevice("[H3C]")
	dev.on("vlan 10", "% Error: failed to create VLAN.\n[H3C]")
	dev.on("return", "[H3C]return\n<H3C>")
	s := newNetdevTestServer(dev)

	_, err := s.execNetdevCommand(context.Background(), nil, "s1", "vlan 10")
	if err == nil {
		t.Fatal("an accepted-then-failed write command must surface an error")
	}
	if wires := dev.wires(); !reflect.DeepEqual(wires, []string{"vlan 10"}) {
		t.Fatalf("wire = %q, want exactly one attempt", wires)
	}
}

// A destructive command is never auto-retried, even on a genuine rejection.
func TestExecNetdevDestructiveCommandNotRetriedOnRejection(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	cmd := "reset saved-configuration"
	dev.on(cmd, "% Unrecognized command found at '^' position.\n<H3C>")
	dev.on("system-view", "System View: return to User View with Ctrl+Z.\n[H3C]")
	s := newNetdevTestServer(dev)

	_, err := s.execNetdevCommand(context.Background(), nil, "s1", cmd)
	if err == nil {
		t.Fatal("a destructive command must not be auto-retried")
	}
	if wires := dev.wires(); !reflect.DeepEqual(wires, []string{cmd}) {
		t.Fatalf("wire = %q, want exactly one attempt", wires)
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
// A successful READ-ONLY command whose output merely quotes "failed to" must
// not be reported as a failure (P2 residual of the P1 error-marker split):
// only a line-anchored vendor rejection counts as evidence the command failed.
func TestExecNetdevReadCommandWithQuotedErrorTextSucceeds(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	dev.on("display logbuffer",
		"Slot 1: the peer reported failed to open session\nSlot 2: normal output\n<H3C>")
	s := newNetdevTestServer(dev)

	out, err := s.execNetdevCommand(context.Background(), nil, "s1", "display logbuffer")
	if err != nil {
		t.Fatalf("err = %v, want nil (quoted error text is not a command failure)", err)
	}
	if wires := dev.wires(); !reflect.DeepEqual(wires, []string{"display logbuffer"}) {
		t.Fatalf("wire = %q, want exactly one attempt (no climb on false positive)", wires)
	}
	if !strings.Contains(out, "normal output") {
		t.Fatalf("output lost: %q", out)
	}
}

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

// A user-view-only WRITE command rejected in the system view never ran, so
// returning down and re-sending it once is safe. The retry stays gated on a
// line-anchored parse rejection (see the execution-failure test above).
func TestExecNetdevUserViewOnlyWriteCommandClimbsDownOnRejection(t *testing.T) {
	dev := newFakeDevice("[H3C]")
	cmd := "startup saved-configuration flash:/main.cfg"
	dev.on(cmd,
		"% Unrecognized command found at '^' position.\n[H3C]",
		"[H3C]startup saved-configuration flash:/main.cfg\n<H3C>saved")
	dev.on("return", "[H3C]return\n<H3C>")
	s := newNetdevTestServer(dev)

	_, err := s.execNetdevCommand(context.Background(), nil, "s1", cmd)
	if err != nil {
		t.Fatalf("err = %v, want nil (a rejected write command never ran)", err)
	}
	want := []string{cmd, "return", cmd}
	if wires := dev.wires(); !reflect.DeepEqual(wires, want) {
		t.Fatalf("wire = %q, want %q", wires, want)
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

// ── convDevice: scripted multi-prompt conversations ──────────────
//
// The earlier save test drove a single Y/N prompt with the old fakeDevice,
// which also returns the SAME full output on every poll regardless of
// offset — invisible to the old code (which never accumulated), but a
// contract violation that would defeat the accumulating save loop. convDevice
// honors the offset contract: polls return the job output FROM the offset,
// and save jobs dribble it out 3 bytes at a time, splitting every prompt
// text across chunk boundaries exactly like a slow serial console — so the
// accumulation and the boundary-proof detection are exercised for real.

type convStep struct {
	out     string // output appended when the step fires
	trigger string // key token the step waits for ("" fires immediately)
}

type convDevice struct {
	mu      sync.Mutex
	prompt  string
	started []string
	keys    []string
	script  map[string][]convStep

	cmd       string // active job's command
	active    bool
	full      string // accumulated output of the active job
	step      int    // next fireable step index
	keyCursor int    // next key token to consume (dialogs consume answers in order)
}

func newConvDevice(prompt string) *convDevice {
	return &convDevice{prompt: prompt, script: map[string][]convStep{}}
}

func (f *convDevice) conv(cmd string, steps ...convStep) *convDevice {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.script[cmd] = steps
	return f
}

func (f *convDevice) wires() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.started...)
}

func (f *convDevice) keyTokens() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.keys...)
}

func (f *convDevice) StartForeground(sessionID, cmd string, hardLimitMs int) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = append(f.started, cmd)
	f.cmd, f.active, f.full, f.step, f.keyCursor = cmd, true, "", 0, 0
	switch cmd {
	case "return":
		f.prompt = "<H3C>"
	case "system-view":
		f.prompt = "[H3C]"
	}
	return "conv-job", nil
}

// nextKeyIs consumes the next typed token when it matches trigger — a real
// dialog consumes answers in order, so a THIRD step waiting for "y" must not
// be satisfied by the "y" that answered the FIRST prompt.
func (f *convDevice) nextKeyIs(trigger string) bool {
	if f.keyCursor < len(f.keys) && f.keys[f.keyCursor] == trigger {
		f.keyCursor++
		return true
	}
	return false
}

func (f *convDevice) PollForeground(jobID string, offset, max int) ([]byte, []byte, int, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.active {
		return nil, nil, 1, StateError, fmt.Errorf("no active job")
	}
	for f.step < len(f.script[f.cmd]) {
		st := f.script[f.cmd][f.step]
		if st.trigger != "" && !f.nextKeyIs(st.trigger) {
			break
		}
		f.full += st.out
		f.step++
	}
	chunk := 3 // save dribbles 3 bytes per poll: every prompt text splits
	if f.cmd != "save" {
		chunk = len(f.full) + 1 // settle jobs deliver in one shot
	}
	out := ""
	if offset < len(f.full) {
		avail := f.full[offset:]
		if len(avail) > chunk {
			avail = avail[:chunk]
		}
		if max > 0 && len(avail) > max {
			avail = avail[:max]
		}
		out = avail
	}
	if f.step >= len(f.script[f.cmd]) && offset+len(out) >= len(f.full) {
		f.active = false
		return []byte(out), nil, 0, StateExited, nil
	}
	return []byte(out), nil, 0, StateRunning, nil
}

func (f *convDevice) InterruptForeground(jobID, signal string) error { return nil }

func (f *convDevice) SendKey(sessionID, text, control string, sendEnter bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case control == "enter":
		f.keys = append(f.keys, "<enter>")
	case control != "":
		f.keys = append(f.keys, control)
	case text == "":
		f.keys = append(f.keys, "<enter>")
	default:
		f.keys = append(f.keys, text)
	}
	return nil
}

func (f *convDevice) Capture(sessionID string, tailLines int) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.prompt + " \n", nil
}

func newConvServer(dev *convDevice) *Server {
	return &Server{env: Env{
		Foreground:   dev,
		SendKey:      dev.SendKey,
		Capture:      dev.Capture,
		DeviceName:   func(string) string { return "H3C" },
		SessionShell: func(string) string { return "" },
		Policy:       func() Policy { return PolicyBypass },
	}}
}

// speedUpSaveFlow shortens the save-flow tunables for tests.
func speedUpSaveFlow(t *testing.T) {
	t.Helper()
	oldIdle, oldEvery, oldSettle := saveFlowIdleLimit, saveFlowPollEvery, saveFlowSettle
	saveFlowIdleLimit, saveFlowPollEvery, saveFlowSettle = 300*time.Millisecond, 5*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() {
		saveFlowIdleLimit, saveFlowPollEvery, saveFlowSettle = oldIdle, oldEvery, oldSettle
	})
}

// h3cSaveDevice builds the full H3C MSR1008 three-prompt save dialog
// (verbatim from the 2026-12-02 console session).
func h3cSaveDevice() *convDevice {
	dev := newConvDevice("[H3C]")
	dev.conv("return", convStep{out: "[H3C]return\r\n<H3C>"})
	dev.conv("save",
		convStep{out: "The current configuration will be written to the device. Continue? [Y/N]"},
		convStep{out: "\r\nPlease input the file name(*.cfg)[flash:/startup.cfg]\r\n(To leave the existing filename unchanged, press the enter key):", trigger: "y"},
		convStep{out: "\r\nflash:/startup.cfg exists, overwrite? [Y/N]:", trigger: "<enter>"},
		convStep{out: "\r\nValidating file. Please wait...\r\nSaved the current configuration to mainboard device successfully.\r\n[H3C]", trigger: "y"},
	)
	return dev
}

// Regression for the 2026-12-02 save-gate incident: the H3C save dialog is
// THREE prompts (Y/N → file name → overwrite Y/N). Every prompt must be
// answered inline (y / Enter keeping the default / y), and the returned
// output must contain the FULL byte stream (the old loop dropped all but
// the last chunk and answered only the first question, leaving the console
// in input mode).
func TestExecNetdevSaveH3CThreePromptFlow(t *testing.T) {
	speedUpSaveFlow(t)
	dev := h3cSaveDevice()
	s := newConvServer(dev)

	out, err := s.execNetdevCommand(context.Background(), nil, "s1", "save")
	if err != nil {
		t.Fatalf("err = %v, want nil (full H3C flow)", err)
	}
	if wires := dev.wires(); !reflect.DeepEqual(wires, []string{"return", "save"}) {
		t.Fatalf("wire = %q, want [return save]", wires)
	}
	if keys := dev.keyTokens(); !reflect.DeepEqual(keys, []string{"y", "<enter>", "y"}) {
		t.Fatalf("keys = %q, want [y <enter> y] (every prompt answered)", keys)
	}
	for _, want := range []string{"return", "Continue? [Y/N]", "input the file name", "overwrite? [Y/N]", "successfully"} {
		if !strings.Contains(out, want) {
			t.Fatalf("full output missing %q (accumulation/preamble bug): %q", want, out)
		}
	}
}

// Huawei-style single-prompt save: one y, success marker, no file-name
// question.
func TestExecNetdevSaveHuaweiSinglePrompt(t *testing.T) {
	speedUpSaveFlow(t)
	dev := newConvDevice("<H3C>") // user view → no preamble
	dev.conv("save",
		convStep{out: "Info: The current configuration will be written to the device. Continue? [Y/N]"},
		convStep{out: "\r\nNow saving the current configuration to the device...\r\nInfo: Save the configuration successfully.\r\n<H3C>", trigger: "y"},
	)
	s := newConvServer(dev)

	out, err := s.execNetdevCommand(context.Background(), nil, "s1", "save")
	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if wires := dev.wires(); !reflect.DeepEqual(wires, []string{"save"}) {
		t.Fatalf("wire = %q, want [save] with no preamble from user view", wires)
	}
	if keys := dev.keyTokens(); !reflect.DeepEqual(keys, []string{"y"}) {
		t.Fatalf("keys = %q, want [y]", keys)
	}
	if !strings.Contains(out, "successfully") {
		t.Fatalf("output missing success marker: %q", out)
	}
}

// A device that stops producing output mid-dialog must produce an honest
// error naming the pending prompt — and the unanswered line must NEVER be
// answered twice (the echo/progress guard): a second y typed into a file
// name entry would have been taken as the file name.
func TestSaveFlowStuckDeviceNoDoubleAnswer(t *testing.T) {
	speedUpSaveFlow(t)
	dev := newConvDevice("<H3C>")
	dev.conv("save",
		convStep{out: "Save current configuration? [Y/N]"},
		convStep{out: "\r\nnever reached", trigger: "x"}, // never fires
	)
	s := newConvServer(dev)

	out, err := s.execNetdevCommand(context.Background(), nil, "s1", "save")
	if err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("err = %v, want honest incomplete naming the pending prompt", err)
	}
	if !strings.Contains(err.Error(), "[Y/N]") {
		t.Fatalf("err should name the pending prompt: %v", err)
	}
	if keys := dev.keyTokens(); !reflect.DeepEqual(keys, []string{"y"}) {
		t.Fatalf("keys = %q, want exactly one y (same line never answered twice)", keys)
	}
	if !strings.Contains(out, "[Y/N]") {
		t.Fatalf("output lost: %q", out)
	}
}

// The save gate only reports success when the flow verified: device back
// at its prompt AND a recognized success marker. A dialog that completes
// silently (no marker) is an error, not an ok.
func TestSaveGateVerifiedOnlyOnSuccessMarker(t *testing.T) {
	speedUpSaveFlow(t)

	ok := newConvServer(h3cSaveDevice())
	_, out, err := ok.toolTimdftSaveGate(context.Background(), nil, saveGateIn{SessionID: "s1"})
	if err != nil || !out.Answered {
		t.Fatalf("complete H3C flow: err=%v answered=%v, want nil/true", err, out.Answered)
	}
	if !strings.Contains(out.Stdout, "successfully") {
		t.Fatalf("save gate stdout missing success marker: %q", out.Stdout)
	}

	dev := newConvDevice("<H3C>")
	dev.conv("save",
		convStep{out: "Save? [Y/N]"},
		convStep{out: "\r\nConfiguration archived.\r\n<H3C>", trigger: "y"}, // no marker
	)
	bad := newConvServer(dev)
	_, _, err2 := bad.toolTimdftSaveGate(context.Background(), nil, saveGateIn{SessionID: "s1"})
	if err2 == nil || !strings.Contains(err2.Error(), "success marker") {
		t.Fatalf("unverified save must fail honestly, got %v", err2)
	}
}

// capturePrompt must NOT parse mid-output screen text as a prompt
// ("Description: GE0/0/3 --> PC" is not a user view) — a non-prompt last
// line yields "" (undeterminable view); only real vendor prompt lines pass.
func TestCapturePromptRejectsNonPromptLines(t *testing.T) {
	s := &Server{env: Env{}}
	s.env.DeviceName = func(sessionID string) string { return "H3C" }
	s.env.Capture = func(sessionID string, tailLines int) (string, error) {
		return "Description: GE0/0/3 --> PC\n", nil
	}
	if p := s.capturePrompt("s1"); p != "" {
		t.Fatalf("mid-output text parsed as prompt: %q", p)
	}
	if state, _ := parseView(s.capturePrompt("s1"), "H3C"); state != viewUnknown {
		t.Fatalf("state = %v, want viewUnknown for a mid-output screen", state)
	}

	s.env.Capture = func(sessionID string, tailLines int) (string, error) {
		return "some output line\r\n[H3C-GigabitEthernet0/0/1]\n", nil
	}
	if p := s.capturePrompt("s1"); p != "[H3C-GigabitEthernet0/0/1]" {
		t.Fatalf("real vendor prompt rejected: %q", p)
	}
}

// userViewPreamble pre-aligns Y/N commands only from a configuration view.
func TestUserViewPreamble(t *testing.T) {
	s := &Server{env: Env{}}
	s.env.DeviceName = func(sessionID string) string { return "H3C" }

	for prompt, want := range map[string]string{
		"<H3C>":                      "",
		"[H3C]":                      "return",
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
