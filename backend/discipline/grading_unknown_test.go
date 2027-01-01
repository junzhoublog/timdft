package discipline

import (
	"strings"
	"testing"
)

// O12: a verb that is neither a write verb nor a known read/neutral verb must
// be graded unknown (never read-only), so the write-level confirmation policy
// covers it. Neutral (view/session) verbs stay read-level.
func TestClassifyUnknownCommands(t *testing.T) {
	cases := []struct {
		cmd  string
		want Risk
	}{
		{"boguscommandxyz", RiskUnknown},
		{"configure terminal", RiskRead}, // neutral: config-view switch
		{"conf t", RiskRead},
		{"system-view", RiskRead},
		{"screen-length disable", RiskRead},
		{"quit", RiskRead},
		{"display version", RiskRead},
		{"display version; boguscommandxyz", RiskUnknown},
		{"boguscommandxyz; save", RiskWrite},
		{"boguscommandxyz; reboot", RiskDangerous},
		{"undo description", RiskWrite},
		// F46: display pipeline filters are read-level, exact match only.
		{"display current-configuration | include local-user", RiskRead},
		{"display current-configuration | exclude local-user", RiskRead},
		{"display version | begin 3", RiskRead},
		{"display current-configuration | section user", RiskRead},
		{"display current-configuration | count", RiskRead},
		{"display current-configuration | includes x", RiskUnknown}, // prefix must not count
	}
	for _, c := range cases {
		if got := ClassifyNetdevCommand(c.cmd); got != c.want {
			t.Errorf("ClassifyNetdevCommand(%q) = %v, want %v", c.cmd, got, c.want)
		}
	}
	// Cisco family: "sh" is show (read), not unknown/write.
	if got := ClassifyNetdevCommandFamily("sh version", true); got != RiskRead {
		t.Errorf("cisco 'sh version' = %v, want RiskRead", got)
	}
	if RiskUnknown.String() != "unknown" {
		t.Errorf("RiskUnknown.String() = %q", RiskUnknown.String())
	}
}

// O12: the dry-run plan carries the unknown grade and a hint for that line.
func TestParseScriptMarksUnknownLines(t *testing.T) {
	lines := ParseScript("system-view\nboguscommandxyz\nquit")
	if len(lines) != 3 {
		t.Fatalf("lines = %d", len(lines))
	}
	if lines[0].Risk != RiskRead || lines[0].Note != "" {
		t.Errorf("system-view line = %+v", lines[0])
	}
	if lines[1].Risk != RiskUnknown || !strings.Contains(lines[1].Note, "unrecognized command") {
		t.Errorf("unknown line = %+v", lines[1])
	}
}
