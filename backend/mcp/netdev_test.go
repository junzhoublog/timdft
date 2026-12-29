package mcp

import (
	"testing"
	"time"
)

func TestNetdevPromptLines(t *testing.T) {
	yes := []string{
		"<Huawei>",
		"<H3C>",
		"<AC6605>",
		"[H3C]",
		"[~HUAWEI]",
		"[H3C-GigabitEthernet1/0/1]",
		"[Huawei-Vlanif10]",
		"Switch#",
		"R1(config)#",
		"R1(config-if)#",
		"Switch>",
		"ZXR10#",
	}
	for _, line := range yes {
		if !isNetdevPromptLine(line) {
			t.Errorf("isNetdevPromptLine(%q) = false, want true", line)
		}
	}
	no := []string{
		"",
		"   ",
		"<CR>",
		"<OK>",
		"<NONE>",
		"user@host:~$",
		"root@server:/etc#",
		"---- More ----",
		"display current-configuration",
		"<hostname with spaces>",
		"a very long output line that is definitely not a prompt " +
			"because it keeps going and going past any sane prompt length",
	}
	for _, line := range no {
		if isNetdevPromptLine(line) {
			t.Errorf("isNetdevPromptLine(%q) = true, want false", line)
		}
	}
}

// The CLI family decides whether an ambiguous abbreviation ("sh") is read or
// write, so an unidentified prompt must NOT be guessed as Cisco.
func TestIsCiscoStylePrompt(t *testing.T) {
	cisco := []string{"R1#", "R1(config)#", "R1(config-if)#", "R1>", "  R1#  "}
	for _, p := range cisco {
		if !isCiscoStylePrompt(p) {
			t.Errorf("Cisco-style prompt %q not recognized", p)
		}
	}
	notCisco := []string{"<H3C>", "[H3C]", "[H3C-GigabitEthernet0/0/1]", "", "   ", "---- More ----", "Password:"}
	for _, p := range notCisco {
		if isCiscoStylePrompt(p) {
			t.Errorf("prompt %q must not be treated as Cisco-style", p)
		}
	}
}

// The backup read-back command must match the CLI family: Cisco/Ruijie/ZTE
// devices reject "display current-configuration" — a hardcoded Huawei verb
// produced an empty or wrong baseline there.
func TestBackupReadCommandByFamily(t *testing.T) {
	if got := backupReadCommand("R1#"); got != "show running-config" {
		t.Errorf("Cisco prompt: got %q, want show running-config", got)
	}
	if got := backupReadCommand("R1(config)#"); got != "show running-config" {
		t.Errorf("Cisco config prompt: got %q, want show running-config", got)
	}
	if got := backupReadCommand("<H3C>"); got != "display current-configuration" {
		t.Errorf("H3C prompt: got %q, want display current-configuration", got)
	}
	if got := backupReadCommand("[H3C]"); got != "display current-configuration" {
		t.Errorf("H3C system view: got %q, want display current-configuration", got)
	}
	// Unidentified prompt stays on the Huawei verb (conservative).
	if got := backupReadCommand("---- More ----"); got != "display current-configuration" {
		t.Errorf("unknown prompt: got %q, want display current-configuration", got)
	}
}

func TestNetdevPageDetection(t *testing.T) {
	if !netdevWantsPage([]byte("  ---- More ----")) {
		t.Error("Huawei/H3C More footer not detected")
	}
	if !netdevWantsPage([]byte("line1\n--More--")) {
		t.Error("Cisco/Ruijie More footer not detected")
	}
	if !netdevWantsPage([]byte("Press ENTER to continue")) {
		t.Error("press-enter prompt not detected")
	}
	if netdevWantsPage([]byte("display version\nVRP (R) software")) {
		t.Error("plain output misdetected as pagination")
	}
}

// seedPty is a Pty without a ForegroundShell: models SSH sessions to
// network-device CLIs (no shell) and serial/telnet consoles.
type seedPty struct{}

func (f *seedPty) Write(data []byte) error                      { return nil }
func (f *seedPty) OnData(cb func(data []byte)) func()           { return func() {} }
func (f *seedPty) OnStatusChange(cb func(status string)) func() { return func() {} }
func (f *seedPty) Alive() bool                                  { return true }

// TestStartUsesNetdevForVendorPromptSeed covers sessions whose transport is
// not serial/telnet (e.g. SSH to a Huawei CLI) but whose login prompt is a
// vendor prompt: the job must use the netdev tracker instead of the echo
// fallback, so no __UT_ markers are typed into the device.
func TestStartUsesNetdevForVendorPromptSeed(t *testing.T) {
	base := time.Now()
	r := NewRegistry()
	r.now = func() time.Time { return base }

	job, err := r.StartWithScreen(
		&seedPty{}, "s-seed", "display version", "\n",
		time.Minute, DefaultMaxOutput, 120, 30,
		ScreenSeed{Line: "<Huawei>", X: 7, Y: 29},
	)
	if err != nil {
		t.Fatalf("start failed: %v", err)
	}
	if job.netdev == nil {
		t.Fatal("SSH session with vendor prompt seed did not use the netdev tracker")
	}
	if job.completion != nil {
		t.Fatal("netdev job must not carry a shell completion scanner")
	}
	// A Linux prompt seed must keep the upstream echo fallback.
	job2, err := r.StartWithScreen(
		&seedPty{}, "s-seed2", "uname -a", "\n",
		time.Minute, DefaultMaxOutput, 120, 30,
		ScreenSeed{Line: "user@host:~$", X: 10, Y: 29},
	)
	if err != nil {
		t.Fatalf("start failed: %v", err)
	}
	if job2.netdev != nil {
		t.Fatal("Linux prompt seed must not use the netdev tracker")
	}
	if job2.completion == nil {
		t.Fatal("Linux prompt seed job lost its echo completion scanner")
	}
	r.Interrupt(job.ID)
	r.Interrupt(job2.ID)
}

// 未知首屏（无种子）与 OLT 提示符都必须走无回执的 netdev 判定。
func TestStartUnknownSeedUsesNetdev(t *testing.T) {
	base := time.Now()
	r := NewRegistry()
	r.now = func() time.Time { return base }
	job, err := r.StartWithScreen(&seedPty{}, "s-unknown", "display version", "\n", time.Minute, DefaultMaxOutput, 120, 30)
	if err != nil {
		t.Fatalf("start failed: %v", err)
	}
	if job.netdev == nil || job.completion != nil {
		t.Fatal("empty seed must use netdev tracker without echo scanner")
	}
	r.Interrupt(job.ID)

	job2, err := r.StartWithScreen(&seedPty{}, "s-olt", "display version", "\n", time.Minute, DefaultMaxOutput, 120, 30,
		ScreenSeed{Line: "BZ-BZ-HCheng-OLT.HWMA5680T-01#", X: 32, Y: 29})
	if err != nil {
		t.Fatalf("start failed: %v", err)
	}
	if job2.netdev == nil || job2.completion != nil {
		t.Fatal("Huawei OLT prompt must use netdev tracker (no __UT_ echo)")
	}
	r.Interrupt(job2.ID)
}

func TestNetdevTrackerIdleAndPageGap(t *testing.T) {
	base := time.Now()
	tr := newNetdevTracker(base)

	if tr.Idle(base.Add(100 * time.Millisecond)) {
		t.Error("idle fired before the window elapsed")
	}
	if !tr.Idle(base.Add(netdevIdleWindow)) {
		t.Error("idle did not fire after the window elapsed")
	}
	tr.Touch(base.Add(time.Second))
	if tr.Idle(base.Add(time.Second + netdevIdleWindow/2)) {
		t.Error("Touch did not reset the idle timer")
	}

	// Page request: first marker sends a space, an immediate second marker is
	// throttled, one after the gap is allowed again.
	now := time.Now()
	if !tr.PageRequest([]byte("---- More ----"), now) {
		t.Error("first page marker was not accepted")
	}
	if tr.PageRequest([]byte("---- More ----"), now.Add(netdevPageGap/2)) {
		t.Error("page marker within the gap was not throttled")
	}
	if !tr.PageRequest([]byte("---- More ----"), now.Add(netdevPageGap)) {
		t.Error("page marker after the gap was throttled")
	}
	if tr.PageRequest([]byte("nothing to page"), now.Add(2*time.Second)) {
		t.Error("plain data treated as a page request")
	}
}

// A paged display command leaves one footer row per page in the captured text.
// Backups must stay diffable/restorable, so whole-line footers are dropped while
// configuration text that merely mentions "More" is preserved.
func TestStripNetdevPageLines(t *testing.T) {
	in := "vlan 1\n#\n---- More ----\nvlan 2\n#\n--More--\ndescription More-than-a-link\n"
	want := "vlan 1\n#\nvlan 2\n#\ndescription More-than-a-link\n"
	if got := stripNetdevPageLines(in); got != want {
		t.Fatalf("footer rows not stripped cleanly:\n got %q\nwant %q", got, want)
	}
	if got := stripNetdevPageLines(""); got != "" {
		t.Fatalf("empty text changed: %q", got)
	}
	if got := stripNetdevPageLines("interface GigabitEthernet0/0/1\n"); got != "interface GigabitEthernet0/0/1\n" {
		t.Fatalf("plain config text changed: %q", got)
	}
	// A footer with surrounding whitespace is still terminal furniture.
	if got := stripNetdevPageLines("a\n  ---- More ----  \nb"); got != "a\nb" {
		t.Fatalf("indented footer not stripped: %q", got)
	}
}

// A real Comware console highlights the footer with reverse video, so the wire
// bytes are not the literal marker the rendered screen shows. Matching the raw
// chunk literally made every long display command hang at the first page.
func TestNetdevPageFooterWithANSIHighlight(t *testing.T) {
	tr := newNetdevTracker(time.Now())
	wire := []byte("---- \x1b[7mMore\x1b[0m ----")
	if !tr.PageRequest(wire, time.Now()) {
		t.Fatal("ANSI-highlighted More footer was not recognised")
	}
}

// At 9600 baud a 14-byte footer arrives across several reads; detection must
// span chunk boundaries instead of testing each chunk in isolation.
func TestNetdevPageFooterSplitAcrossReads(t *testing.T) {
	tr := newNetdevTracker(time.Now())
	now := time.Now()
	if tr.PageRequest([]byte("---- Mo"), now) {
		t.Fatal("partial footer triggered a page too early")
	}
	if !tr.PageRequest([]byte("re ----"), now.Add(10*time.Millisecond)) {
		t.Fatal("footer split across two reads was never recognised")
	}
}

// A footer deferred by the rate limit must still be answered later: the device
// sends nothing while waiting for a key, so the data path cannot retry it.
func TestNetdevDeferredPageIsRetried(t *testing.T) {
	base := time.Now()
	tr := newNetdevTracker(base)
	if !tr.PageRequest([]byte("---- More ----"), base) {
		t.Fatal("first footer not accepted")
	}
	if tr.PageRequest([]byte("---- More ----"), base.Add(netdevPageGap/2)) {
		t.Fatal("second footer inside the gap was not throttled")
	}
	if tr.RetryPage(base.Add(netdevPageGap / 2)) {
		t.Fatal("retry fired before the gap elapsed")
	}
	if !tr.RetryPage(base.Add(netdevPageGap)) {
		t.Fatal("deferred footer was never answered after the gap")
	}
	if tr.RetryPage(base.Add(2 * netdevPageGap)) {
		t.Fatal("answered footer was sent a second time")
	}
}
