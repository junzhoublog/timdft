package discipline

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseScript(t *testing.T) {
	script := `# comment line
system-view
! alarm line

interface GigabitEthernet0/0/1
 undo shutdown
 ip address 192.0.2.1 24
y
save
display current-configuration
`
	lines := ParseScript(script)
	if len(lines) != 7 {
		t.Fatalf("want 7 parsed lines, got %d: %+v", len(lines), lines)
	}
	if lines[0].Command != "system-view" || lines[0].Kind != KindCommand || lines[0].Risk != RiskRead {
		t.Errorf("line 1 misparsed: %+v", lines[0])
	}
	if lines[1].Kind != KindCommand || lines[1].Risk != RiskWrite {
		t.Errorf("interface line risk: %+v", lines[1])
	}
	confirm := CommandLines(lines)
	if len(confirm) != 6 {
		t.Fatalf("save must be excluded from execution, want 6 lines got %d", len(confirm))
	}
	saves := SaveLines(lines)
	if len(saves) != 1 || saves[0].Command != "save" {
		t.Fatalf("save line not pulled out: %+v", saves)
	}
}

// "startup saved-configuration xxx" changes the boot configuration — it
// must execute inline as a write-level command, never be stripped as a save
// line (the save gate only sends "save"; a stripped startup line would
// silently never run).
func TestStartupScriptLineIsNotSave(t *testing.T) {
	lines := ParseScript("startup saved-configuration flash:/backup.cfg\nsave\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 lines, got %d", len(lines))
	}
	if lines[0].Kind != KindCommand || lines[0].Risk != RiskWrite {
		t.Errorf("startup must stay an executable write command: %+v", lines[0])
	}
	if lines[1].Kind != KindSave {
		t.Errorf("save must still be pulled out: %+v", lines[1])
	}
	cmds := CommandLines(lines)
	if len(cmds) != 1 || cmds[0].Command != "startup saved-configuration flash:/backup.cfg" {
		t.Errorf("startup missing from execution plan: %+v", cmds)
	}
}

// Rejection means the device refused to parse the line, so nothing executed.
// It must be line-anchored: a read-only command whose OUTPUT merely quotes an
// error (a log buffer, a description string) is not a rejection of that command.
func TestLooksLikeVendorRejection(t *testing.T) {
	yes := []string{
		"% Unrecognized command found at '^' position.",
		"Error: Unrecognized command found at '^' position.",
		"% Invalid input detected at '^' marker.",
		"% Ambiguous command found at '^' position.",
		"% Incomplete command found at '^' position.",
		"Error: Too many parameters found at '^' position.",
		"line1\n% Unknown command: \"dispaly\"\n<H3C>",
	}
	for _, s := range yes {
		if !LooksLikeVendorRejection(s) {
			t.Errorf("LooksLikeVendorRejection(%q) = false, want true", s)
		}
	}
	no := []string{
		// Accepted then failed: re-sending could repeat a state change.
		"% Error: failed to create VLAN.",
		"Error: Failed to bind interface.",
		// Output that merely quotes an error mid-line.
		"description This port failed to bind",
		"display logbuffer\nSlot 1: the peer reported failed to open session",
		"<H3C>",
		"VRP (R) Software, Version 5.170",
	}
	for _, s := range no {
		if LooksLikeVendorRejection(s) {
			t.Errorf("LooksLikeVendorRejection(%q) = true, want false", s)
		}
	}
}

func TestLooksLikeVendorError(t *testing.T) {
	yes := []string{
		"Error: Unrecognized command",
		"% Invalid input detected",
		"Error: Incomplete command",
		"Error: Wrong parameter",
		// H3C / Cisco prefix these with "%", not "Error:" — the old
		// "error: ambiguous" entry never matched them, so a rejected command
		// looked clean and the script ran on past the failure.
		"% Ambiguous command found at '^' position.",
		"% Ambiguous command: \"show\"",
		"% Unknown command: \"dispaly\"",
		"Error: Too many parameters found at '^' position.",
		"% Incomplete command found at '^' position.",
	}
	for _, s := range yes {
		if !LooksLikeVendorError(s) {
			t.Errorf("LooksLikeVendorError(%q) = false, want true", s)
		}
	}
	no := []string{
		"<FZ-FW>",
		"VRP (R) Software, Version 5.170",
		"Warning: Negotiated key exchange",
		"  port trunk allow-pass vlan 2 to 4094",
	}
	for _, s := range no {
		if LooksLikeVendorError(s) {
			t.Errorf("LooksLikeVendorError(%q) = true, want false", s)
		}
	}
}

func TestOpsLogAppendKeepsAllRows(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 12, 2, 16, 0, 0, 0, time.Local)
	l := &OpsLog{Dir: dir, Now: func() time.Time { return base }}
	// Concurrent writers must not truncate each other's rows (regression:
	// os.WriteFile used to truncate; O_APPEND is required).
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			l.Append("timdft_script", fmt.Sprintf("line %d", i), "ok")
		}(i)
	}
	wg.Wait()
	tail := l.ReadTail(100)
	if strings.Count(tail, "| ok") != 20 {
		t.Errorf("concurrent append lost rows:\n%s", tail)
	}
}
