package mcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junzhoublog/timdft/backend/discipline"
)

// TestPageMarkersDoNotDrift guards the one deliberate duplication between the
// capture path (netdev.go) and the comparison path (discipline/configdiff.go):
// if a new vendor footer is added to one list it must be added to the other,
// or backups and comparisons would disagree about what is configuration.
func TestPageMarkersDoNotDrift(t *testing.T) {
	if !reflect.DeepEqual(netdevPageMarkers, discipline.PageMarkers) {
		t.Fatalf("page marker lists drifted:\n netdev=%v\n discipline=%v",
			netdevPageMarkers, discipline.PageMarkers)
	}
}

// TestConfigDiffToolFileToFile exercises the tool layer end to end without a
// device: two .cfg files in, a structured report out.
func TestConfigDiffToolFileToFile(t *testing.T) {
	dir := t.TempDir()
	left := filepath.Join(dir, "baseline.cfg")
	right := filepath.Join(dir, "current.cfg")
	base := "#\ninterface GigabitEthernet0/0/1\n description Original\n ip address 192.0.2.1 255.255.255.0\n#\nreturn\n"
	if err := os.WriteFile(left, []byte(base), 0o600); err != nil {
		t.Fatal(err)
	}
	// The rollback incident shape: the pre-existing description is gone.
	cur := "#\ninterface GigabitEthernet0/0/1\n ip address 192.0.2.1 255.255.255.0\n#\nreturn\n"
	if err := os.WriteFile(right, []byte(cur), 0o600); err != nil {
		t.Fatal(err)
	}

	s := &Server{env: Env{}}
	_, out, err := s.toolTimdftConfigDiff(context.Background(), nil, configDiffIn{
		LeftFile: left, RightFile: right,
	})
	if err != nil {
		t.Fatalf("tool: %v", err)
	}
	if out.Diff.Identical {
		t.Fatal("the deleted description must be reported")
	}
	if out.Diff.Stats.LinesRemoved != 1 {
		t.Fatalf("want one removed line, got %+v", out.Diff.Stats)
	}
	if out.Diff.Sections[0].Removed[0].Text != "description Original" {
		t.Fatalf("wrong removed line: %+v", out.Diff.Sections[0].Removed)
	}
	if out.Left == "" || out.Right == "" {
		t.Fatalf("both sides must be labelled: %+v", out)
	}
}

// TestConfigDiffToolIdenticalFiles proves a clean comparison reports identical
// rather than inventing differences from terminal framing.
func TestConfigDiffToolIdenticalFiles(t *testing.T) {
	dir := t.TempDir()
	text := "<H3C>display current-configuration\n#\n sysname H3C\n#\nreturn\n<H3C>\n"
	a := filepath.Join(dir, "a.cfg")
	b := filepath.Join(dir, "b.cfg")
	if err := os.WriteFile(a, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte(strings.ReplaceAll(text, "\n", "\r\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &Server{env: Env{}}
	_, out, err := s.toolTimdftConfigDiff(context.Background(), nil, configDiffIn{LeftFile: a, RightFile: b})
	if err != nil {
		t.Fatalf("tool: %v", err)
	}
	if !out.Diff.Identical {
		t.Fatalf("CRLF-only difference must be identical: %s", out.Diff.Summary)
	}
}

// TestConfigDiffToolInputValidation covers the ambiguous / missing side errors
// and the read-only guarantee on read_command.
func TestConfigDiffToolInputValidation(t *testing.T) {
	s := &Server{env: Env{}}
	cases := []struct {
		name string
		in   configDiffIn
		want string
	}{
		{"no sides", configDiffIn{}, "no current side"},
		{"two right sides", configDiffIn{LeftText: "a", RightText: "b", RightFile: "x"}, "ambiguous current side"},
		{"two left sides", configDiffIn{RightText: "b", LeftText: "a", LeftFile: "x"}, "ambiguous baseline side"},
		{"no baseline", configDiffIn{RightText: "b"}, "no baseline side"},
		{"bad use_backup", configDiffIn{SessionID: "s1", RightText: "b", UseBackup: "middle"}, "use_backup must be"},
		{"write read_command", configDiffIn{SessionID: "s1", LeftText: "a", ReadCommand: "save"}, "read-only"},
		{"missing file", configDiffIn{LeftFile: filepath.Join(t.TempDir(), "nope.cfg"), RightText: "b"}, "cannot read"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := s.toolTimdftConfigDiff(context.Background(), nil, c.in)
			if err == nil {
				t.Fatalf("expected an error containing %q", c.want)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want error containing %q, got %v", c.want, err)
			}
		})
	}
}

// TestConfigDiffToolBackupSelection checks first (oldest) vs latest resolution
// against a real backup directory layout.
func TestConfigDiffToolBackupSelection(t *testing.T) {
	dir := t.TempDir()
	older := filepath.Join(dir, "H3C_20261204-120652.cfg")
	newer := filepath.Join(dir, "H3C_20261204-143446.cfg")
	if err := os.WriteFile(older, []byte("#\nsysname OLD\n#\nreturn\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newer, []byte("#\nsysname NEW\n#\nreturn\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// List sorts by modification time, newest first; make the ordering explicit.
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(older, past, past); err != nil {
		t.Fatal(err)
	}

	s := &Server{env: Env{
		BackupsDir: func() string { return dir },
		DeviceName: func(string) string { return "H3C" },
	}}

	_, out, err := s.toolTimdftConfigDiff(context.Background(), nil, configDiffIn{
		SessionID: "s1", RightText: "#\nsysname NEW\n#\nreturn\n",
	})
	if err != nil {
		t.Fatalf("default baseline: %v", err)
	}
	if !strings.Contains(out.Left, "first-login backup") || !strings.Contains(out.Left, "120652") {
		t.Fatalf("default must pick the oldest backup, got %q", out.Left)
	}
	if out.Diff.Identical {
		t.Fatal("OLD vs NEW must differ")
	}

	_, out2, err := s.toolTimdftConfigDiff(context.Background(), nil, configDiffIn{
		SessionID: "s1", RightText: "#\nsysname NEW\n#\nreturn\n", UseBackup: "latest",
	})
	if err != nil {
		t.Fatalf("latest baseline: %v", err)
	}
	if !strings.Contains(out2.Left, "latest backup") || !strings.Contains(out2.Left, "143446") {
		t.Fatalf("latest must pick the newest backup, got %q", out2.Left)
	}
	if !out2.Diff.Identical {
		t.Fatalf("NEW vs NEW must be identical: %s", out2.Diff.Summary)
	}
}

// TestConfigDiffToolNoBackup explains itself instead of comparing against nothing.
func TestConfigDiffToolNoBackup(t *testing.T) {
	s := &Server{env: Env{
		BackupsDir: func() string { return t.TempDir() },
		DeviceName: func(string) string { return "H3C" },
	}}
	_, _, err := s.toolTimdftConfigDiff(context.Background(), nil, configDiffIn{
		SessionID: "s1", RightText: "#\nsysname X\n#\nreturn\n",
	})
	if err == nil || !strings.Contains(err.Error(), "timdft_backup") {
		t.Fatalf("want a pointer to timdft_backup, got %v", err)
	}
}

// droppingForeground reports a non-zero dropped-byte count, simulating a
// capture whose output buffer overflowed.
type droppingForeground struct {
	*fakeForeground
	dropped int64
}

func (d *droppingForeground) JobDroppedBytes(string) int64 { return d.dropped }

// A truncated read-back can look identical to the baseline, so the live path
// must refuse it instead of reporting a false "identical".
// fakeNetdevPty is a synthetic H3C-style console for end-to-end capture
// verification: it echoes the command, streams a configuration in pages
// behind "---- More ----" footers, and consumes the space TIMDFT sends on
// each footer. Wired to the REAL job registry it exercises the whole chain —
// real buffer accumulation, overflow counting, refusal — without hardware.
type fakeNetdevPty struct {
	mu      sync.Mutex
	wrote   []string
	dataCbs []func([]byte)
	inbox   chan []byte
	alive   bool
	stream  []byte
}

func (p *fakeNetdevPty) Write(data []byte) error {
	p.mu.Lock()
	p.wrote = append(p.wrote, string(data))
	p.mu.Unlock()
	select {
	case p.inbox <- data:
	default:
	}
	return nil
}

func (p *fakeNetdevPty) OnData(cb func([]byte)) func() {
	p.mu.Lock()
	p.dataCbs = append(p.dataCbs, cb)
	p.mu.Unlock()
	return func() {}
}

func (p *fakeNetdevPty) OnStatusChange(cb func(string)) func() { return func() {} }
func (p *fakeNetdevPty) Alive() bool                           { return p.alive }
func (p *fakeNetdevPty) NetdevConsole() bool                   { return true }

func (p *fakeNetdevPty) emit(s string) {
	p.mu.Lock()
	cbs := make([]func([]byte), len(p.dataCbs))
	copy(cbs, p.dataCbs)
	p.mu.Unlock()
	for _, cb := range cbs {
		cb([]byte(s))
	}
}

// deviceLoop emulates the console: prompt, command echo, then the paginated
// configuration stream, then a final prompt (netdev completion). Pages are cut
// at line boundaries so the cursor returns to column 0 — mid-line cuts let
// the cursor drift right and wrap the final prompt off the cursor row.
func (p *fakeNetdevPty) deviceLoop(cmd string) {
	p.emit("\n<FAKE-H3C>")
	p.emit("<FAKE-H3C>" + cmd + "\n")
	const page = 24 * 1024
	for off := 0; off < len(p.stream); {
		end := off + page
		if end >= len(p.stream) {
			end = len(p.stream)
		} else {
			for end < len(p.stream) && p.stream[end] != '\n' {
				end++
			}
			if end < len(p.stream) {
				end++ // include the newline: cursor back to column 0
			}
		}
		p.emit(string(p.stream[off:end]))
		off = end
		if off < len(p.stream) {
			// Footer kept in the stream (the backup path strips it); the
			// engine's space answer is not awaited — the test's subject is the
			// buffer overflow, not the page-turn handshake.
			p.emit("\n---- More ----")
		}
	}
	p.emit("\r\n<FAKE-H3C>")
}

// netdevForeground adapts the real registry to the ForegroundJobs interface.
type netdevForeground struct {
	reg *Registry
	pty *fakeNetdevPty
}

func (f *netdevForeground) StartForeground(sessionID, cmd string, hardLimitMs int) (string, error) {
	job, err := f.reg.StartWithScreen(f.pty, sessionID, cmd, "\n",
		time.Duration(hardLimitMs)*time.Millisecond, 0, 200, 60)
	if err != nil {
		return "", err
	}
	go f.pty.deviceLoop(cmd)
	return job.ID, nil
}

func (f *netdevForeground) PollForeground(jobID string, offset, max int) ([]byte, []byte, int, string, error) {
	job, ok := f.reg.Lookup(jobID)
	if !ok {
		return nil, nil, -1, "unknown", fmt.Errorf("job not found")
	}
	stdout, _, _, state, err := job.Snapshot()
	if offset > 0 && offset < len(stdout) {
		stdout = stdout[offset:]
	}
	return stdout, nil, 0, state, err
}

func (f *netdevForeground) JobDroppedBytes(jobID string) int64 {
	job, ok := f.reg.Lookup(jobID)
	if !ok {
		return 0
	}
	return job.DroppedBytes()
}

func (f *netdevForeground) InterruptForeground(jobID, signal string) error {
	return f.reg.Interrupt(jobID)
}

func newNetdevCaptureServer(t *testing.T, stream []byte) *Server {
	t.Helper()
	dir := t.TempDir()
	reg := NewRegistry()
	pty := &fakeNetdevPty{alive: true, stream: stream, inbox: make(chan []byte, 16)}
	fg := &netdevForeground{reg: reg, pty: pty}
	return &Server{env: Env{
		Foreground: fg,
		BackupsDir: func() string { return dir },
		DeviceName: func(string) string { return "FAKE-H3C" },
		Policy:     func() Policy { return PolicyBypass },
	}}
}

// End-to-end constructive verification of ADR-0001: a synthetic console
// streaming MORE than the 1 MiB buffer cap must make timdft_backup refuse —
// no file stored — instead of silently keeping a truncated baseline. This is
// the path real hardware cannot trigger on a 4 KB configuration.
func TestBackupRefusesOversizedCaptureEndToEnd(t *testing.T) {
	big := []byte(strings.Repeat("port link-type access\n", 60000)) // 1.26 MB > 1 MiB
	s := newNetdevCaptureServer(t, big)

	_, out, err := s.toolTimdftBackup(context.Background(), nil, backupIn{SessionID: "s1"})
	if err == nil {
		t.Fatal("oversized capture must be refused")
	}
	if !strings.Contains(err.Error(), "incomplete") || !strings.Contains(err.Error(), "discarded") {
		t.Fatalf("error must report the incomplete capture, got: %v", err)
	}
	if out.Path != "" {
		t.Fatalf("must not store a truncated baseline, got path %q", out.Path)
	}
	entries, rerr := os.ReadDir(s.backupsDir())
	if rerr != nil || len(entries) != 0 {
		t.Fatalf("no file may be stored on refusal, dir=%v err=%v", entries, rerr)
	}
}

// Positive control: a sub-cap stream (294 KB) backs up whole — proving the
// refusal above is about the overflow, not about large captures in general.
func TestBackupAcceptsSubCapCaptureEndToEnd(t *testing.T) {
	small := []byte(strings.Repeat("port link-type access\n", 14000) + "return\n") // 294 KB < 1 MiB
	s := newNetdevCaptureServer(t, small)
	dir := s.backupsDir()

	_, out, err := s.toolTimdftBackup(context.Background(), nil, backupIn{SessionID: "s1"})
	if err != nil {
		t.Fatalf("sub-cap capture must succeed: %v", err)
	}
	if out.Path == "" {
		t.Fatal("backup path empty")
	}
	if info, ierr := os.Stat(out.Path); ierr != nil || info.Size() == 0 {
		t.Fatalf("backup file missing or empty: %v", ierr)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("exactly one backup file expected, got %d", len(entries))
	}
}

func TestReadLiveConfigRefusesTruncatedCapture(t *testing.T) {
	fg := &droppingForeground{fakeForeground: &fakeForeground{}, dropped: 4096}
	s := &Server{env: Env{
		Foreground:   fg,
		SessionShell: func(string) string { return "" },
		Policy:       func() Policy { return PolicyBypass },
	}}
	_, _, err := s.readLiveConfig(context.Background(), "s1", "display current-configuration")
	if err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("truncated read-back must be refused, got %v", err)
	}
	fg.dropped = 0
	if _, _, err := s.readLiveConfig(context.Background(), "s1", "display current-configuration"); err != nil {
		t.Fatalf("complete read-back must pass: %v", err)
	}
}

// TestConfigDiffToolSectionErrorListsBlocks makes an unmatched filter useful.
func TestConfigDiffToolSectionErrorListsBlocks(t *testing.T) {
	s := &Server{env: Env{}}
	text := "#\ninterface GigabitEthernet0/0/1\n description A\n#\nreturn\n"
	_, _, err := s.toolTimdftConfigDiff(context.Background(), nil, configDiffIn{
		LeftText: text, RightText: text, Section: "interface GigabitEthernet0/0/99",
	})
	if err == nil {
		t.Fatal("expected an error for an unmatched section")
	}
	if !strings.Contains(err.Error(), "available blocks") ||
		!strings.Contains(err.Error(), "interface GigabitEthernet0/0/1") {
		t.Fatalf("error should list the real blocks, got %v", err)
	}
}

// TestConfigDiffToolStripsBareCommandEcho verifies the WIRING, not just the
// comparison logic: the tool must hand the issued read command to ConfigDiff so
// a bare (prompt-less) echo is dropped. This is the first-call-after-connect
// shape that produced a phantom "added 1 line" on a real MSR1000 console.
func TestConfigDiffToolStripsBareCommandEcho(t *testing.T) {
	prefixed := "<H3C>display current-configuration\n#\n sysname H3C\n#\nreturn\n<H3C>\n"
	bare := "display current-configuration\n#\n sysname H3C\n#\nreturn\n<H3C>\n"
	s := &Server{env: Env{}}
	_, out, err := s.toolTimdftConfigDiff(context.Background(), nil, configDiffIn{
		LeftText: prefixed, RightText: bare,
	})
	if err != nil {
		t.Fatalf("tool: %v", err)
	}
	if !out.Diff.Identical {
		t.Fatalf("bare command echo must be stripped by the tool: %s (%+v)", out.Diff.Summary, out.Diff.Sections)
	}
}

// TestConfigDiffToolEchoFollowsReadCommand proves the stripped echo is the
// command actually issued, not a hardcoded default: with a different
// read_command its bare echo must be the one that disappears.
func TestConfigDiffToolEchoFollowsReadCommand(t *testing.T) {
	prefixed := "<H3C>display saved-configuration\n#\n sysname H3C\n#\nreturn\n<H3C>\n"
	bare := "display saved-configuration\n#\n sysname H3C\n#\nreturn\n<H3C>\n"
	s := &Server{env: Env{}}
	_, out, err := s.toolTimdftConfigDiff(context.Background(), nil, configDiffIn{
		LeftText: prefixed, RightText: bare, ReadCommand: "display saved-configuration",
	})
	if err != nil {
		t.Fatalf("tool: %v", err)
	}
	if !out.Diff.Identical {
		t.Fatalf("echo of the issued read_command must be stripped: %s (%+v)", out.Diff.Summary, out.Diff.Sections)
	}
}
