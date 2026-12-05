package discipline

import (
	"strings"
	"testing"
)

// comwareBaseline mirrors the shape of a real H3C Comware capture: globals
// indented one space inside '#' blocks, interface headers at column 0, the
// echoed command on the first line and a bare prompt after `return`.
const comwareBaseline = `<H3C>display current-configuration
#
 version 9.1.041, Release 9119P12
#
 sysname H3C
#
 dhcp enable
 dhcp server always-broadcast
#
interface GigabitEthernet0/0/1
 port link-mode route
 description Single_Line1
 ip address 118.123.145.90 255.255.255.0
 nat outbound
#
interface GigabitEthernet0/0/3
 port link-mode route
 ip address 10.10.1.1 255.255.255.0
#
return
<H3C>
`

// TestConfigDiffIdenticalIgnoresCaptureStamps proves two captures of an
// unchanged device compare identical even though their volatile headers and
// terminal framing differ.
func TestConfigDiffIdenticalIgnoresCaptureStamps(t *testing.T) {
	right := strings.ReplaceAll(comwareBaseline, "\n", "\r\n")
	right = strings.Replace(right, "#\r\n sysname", "#\r\n\x1b[7m---- More ----\x1b[0m\r\n sysname", 1)
	res, err := ConfigDiff(comwareBaseline, right, DiffOptions{})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if !res.Identical {
		t.Fatalf("expected identical, got %s (%+v)", res.Summary, res.Sections)
	}
	if res.Stats.LeftLines == 0 || res.Stats.LeftLines != res.Stats.RightLines {
		t.Fatalf("line counts should match and be non-zero: %+v", res.Stats)
	}
}

// TestConfigDiffCatchesRollbackDeletingOriginalLine is the regression for the
// 2026-12-04 field incident: `undo description` used to roll back a test value
// also deleted the description that existed BEFORE the change. Eyeballing the
// changed section looked clean; the full comparison must not.
func TestConfigDiffCatchesRollbackDeletingOriginalLine(t *testing.T) {
	current := strings.Replace(comwareBaseline, " description Single_Line1\n", "", 1)
	res, err := ConfigDiff(comwareBaseline, current, DiffOptions{})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if res.Identical {
		t.Fatal("a deleted pre-existing line must not compare identical")
	}
	if res.Stats.LinesRemoved != 1 || res.Stats.LinesAdded != 0 {
		t.Fatalf("want exactly one removed line, got %+v", res.Stats)
	}
	if len(res.Sections) != 1 {
		t.Fatalf("want one touched section, got %d", len(res.Sections))
	}
	sec := res.Sections[0]
	if sec.Section != "interface GigabitEthernet0/0/1" {
		t.Fatalf("wrong section attribution: %q", sec.Section)
	}
	if sec.Status != "modified" {
		t.Fatalf("the block still exists, so status must be modified, got %q", sec.Status)
	}
	if len(sec.Removed) != 1 || sec.Removed[0].Text != "description Single_Line1" {
		t.Fatalf("wrong removed line: %+v", sec.Removed)
	}
	// The original source line number is what lets a report point at the
	// exact row of the .cfg file.
	if sec.Removed[0].No != 12 {
		t.Fatalf("want original line 12, got %d", sec.Removed[0].No)
	}
	if !strings.Contains(res.Summary, "回退") {
		t.Fatalf("summary should warn about rollback losses: %s", res.Summary)
	}
}

// TestConfigDiffPairsValueChange checks that a removed and an added line in
// the same block sharing a keyword are reported as one modification.
func TestConfigDiffPairsValueChange(t *testing.T) {
	current := strings.Replace(comwareBaseline,
		" description Single_Line1", " description TIMDFT-VERIFY", 1)
	res, err := ConfigDiff(comwareBaseline, current, DiffOptions{})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if res.Stats.LinesChanged != 1 || res.Stats.LinesAdded != 0 || res.Stats.LinesRemoved != 0 {
		t.Fatalf("want one paired change, got %+v", res.Stats)
	}
	ch := res.Sections[0].Changed[0]
	if ch.Before != "description Single_Line1" || ch.After != "description TIMDFT-VERIFY" {
		t.Fatalf("wrong change pair: %+v", ch)
	}
	if ch.BeforeNo != 12 || ch.AfterNo != 12 {
		t.Fatalf("wrong line numbers: %+v", ch)
	}
}

// TestConfigDiffAddedAndRemovedSections covers whole blocks appearing and
// disappearing, and that a surviving block is never labelled added/removed.
func TestConfigDiffAddedAndRemovedSections(t *testing.T) {
	current := strings.Replace(comwareBaseline, "interface GigabitEthernet0/0/3\n port link-mode route\n ip address 10.10.1.1 255.255.255.0\n#\n", "", 1)
	current = strings.Replace(current, "return\n", "interface GigabitEthernet0/0/5\n port link-mode route\n ip address 10.10.5.1 255.255.255.0\n#\nreturn\n", 1)
	res, err := ConfigDiff(comwareBaseline, current, DiffOptions{})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if res.Stats.SectionsRemoved != 1 || res.Stats.SectionsAdded != 1 {
		t.Fatalf("want one removed and one added section, got %+v", res.Stats)
	}
	byStatus := map[string]SectionDiff{}
	for _, s := range res.Sections {
		byStatus[s.Status] = s
	}
	if byStatus["removed"].Section != "interface GigabitEthernet0/0/3" {
		t.Fatalf("wrong removed section: %q", byStatus["removed"].Section)
	}
	if byStatus["added"].Section != "interface GigabitEthernet0/0/5" {
		t.Fatalf("wrong added section: %q", byStatus["added"].Section)
	}
}

// TestConfigDiffHuaweiVRP checks the VRP capture shape: '!' banners carrying
// absolute timestamps, '#' blocks, nested policy views.
func TestConfigDiffHuaweiVRP(t *testing.T) {
	left := `!Software Version V500R005C20SPC500
!Last configuration was updated at 2026-12-01 10:00:00+08:00
!Last configuration was saved at 2026-11-30 09:00:00+08:00
#
sysname FZ-FW
#
nat-policy
 rule name test
  source-address 10.1.2.0 0.0.0.255
  action source-nat easy-ip
#
return
`
	right := `!Software Version V500R005C20SPC500
!Last configuration was updated at 2026-12-04 12:06:52+08:00
!Last configuration was saved at 2026-12-04 12:00:00+08:00
#
sysname FZ-FW
#
nat-policy
 rule name test
  source-address 10.1.2.0 0.0.0.255
  action source-nat easy-ip
#
return
`
	res, err := ConfigDiff(left, right, DiffOptions{})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if !res.Identical {
		t.Fatalf("timestamp-only differences must be ignored, got %s", res.Summary)
	}
	if res.Stats.Ignored != 5 {
		t.Fatalf("want 5 distinct ignored stamps, got %d (%v)", res.Stats.Ignored, res.Ignored)
	}

	// A real change inside the nested policy block is still attributed to
	// its top-level block and detected.
	changed := strings.Replace(right, "source-address 10.1.2.0 0.0.0.255", "source-address 10.1.3.0 0.0.0.255", 1)
	res2, err := ConfigDiff(left, changed, DiffOptions{})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if res2.Identical || res2.Stats.LinesChanged != 1 {
		t.Fatalf("nested change missed: %+v", res2.Stats)
	}
	if res2.Sections[0].Section != "nat-policy" {
		t.Fatalf("wrong block attribution: %q", res2.Sections[0].Section)
	}
}

// TestConfigDiffCiscoIOS checks the IOS/RGOS shape: 'Building configuration...',
// a byte-count header, bare '!' separators and space-indented children.
// Hierarchy is semantic on a vendor CLI: a line re-indented under the same
// block must not be reported as identical. The LCS aligns on trimmed text, so
// such pairs arrive as '=' keeps and need a structural comparison.
func TestConfigDiffDetectsIndentChange(t *testing.T) {
	base := "#\ninterface GigabitEthernet0/0/1\n port link-type access\n#\n"
	reindented := "#\ninterface GigabitEthernet0/0/1\n  port link-type access\n#\n"
	res, err := ConfigDiff(base, reindented, DiffOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Identical {
		t.Fatal("a pure indentation change must not be reported as identical")
	}
	if res.Stats.LinesChanged == 0 {
		t.Fatalf("indentation change not reported as a change: %+v", res.Stats)
	}
	same, err := ConfigDiff(base, base, DiffOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !same.Identical {
		t.Fatalf("identical text reported as changed: %s", same.Summary)
	}
}

// Cisco-family prompts must be recognized too: "R1#show running-config" is
// the device echoing our command, and "R1#" alone is a bare prompt — both are
// noise, not configuration.
func TestPromptEchoCiscoStyle(t *testing.T) {
	echo := []string{"R1#show running-config", "R1>display version", "<H3C>display current-configuration", "[FZ-FW]display current-configuration"}
	for _, line := range echo {
		if !promptEcho.MatchString(line) {
			t.Errorf("promptEcho(%q) = false, want true", line)
		}
	}
	bare := []string{"R1#", "R1>", "<H3C>", "[FZ-FW]", "[*FZ-FW]", "[~FZ-FW]"}
	for _, line := range bare {
		if !barePrompt.MatchString(line) {
			t.Errorf("barePrompt(%q) = false, want true", line)
		}
	}
	// Configuration lines must never match either pattern.
	if promptEcho.MatchString("port link-type access") {
		t.Error("promptEcho matched a configuration line")
	}
	if barePrompt.MatchString("description failed to bind") {
		t.Error("barePrompt matched a configuration line")
	}
}

func TestConfigDiffCiscoIOS(t *testing.T) {
	left := `Building configuration...

Current configuration : 1024 bytes
!
! Last configuration change at 10:00:00 UTC Mon Dec 1 2026 by admin
! NVRAM config last updated at 09:00:00 UTC Mon Dec 1 2026 by admin
version 15.2
no service pad
service timestamps debug datetime msec
!
hostname R1
!
interface GigabitEthernet0/1
 description WAN
 ip address 192.0.2.1 255.255.255.0
 no shutdown
!
end
`
	right := strings.Replace(left, "Current configuration : 1024 bytes", "Current configuration : 1048 bytes", 1)
	right = strings.Replace(right, "! Last configuration change at 10:00:00 UTC Mon Dec 1 2026 by admin", "! Last configuration change at 12:06:52 UTC Thu Dec 4 2026 by admin", 1)
	right = strings.Replace(right, " description WAN", " description WAN-UPLINK", 1)
	res, err := ConfigDiff(left, right, DiffOptions{})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if res.Stats.LinesChanged != 1 || res.Stats.LinesAdded != 0 || res.Stats.LinesRemoved != 0 {
		t.Fatalf("want only the description change, got %+v", res.Stats)
	}
	if res.Sections[0].Section != "interface GigabitEthernet0/1" {
		t.Fatalf("wrong section: %q", res.Sections[0].Section)
	}
	if res.Stats.Ignored < 2 {
		t.Fatalf("IOS capture stamps should be ignored, got %v", res.Ignored)
	}
}

// TestConfigDiffSectionFilter proves the filter is exact and never silently
// widens to a longer interface name.
func TestConfigDiffSectionFilter(t *testing.T) {
	left := `#
interface GigabitEthernet0/0/1
 description A
#
interface GigabitEthernet0/0/10
 description B
#
return
`
	right := strings.Replace(left, " description A", " description A2", 1)
	right = strings.Replace(right, " description B", " description B2", 1)

	res, err := ConfigDiff(left, right, DiffOptions{Section: "interface GigabitEthernet0/0/1"})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if res.Stats.LinesChanged != 1 {
		t.Fatalf("filter must isolate 0/0/1 only, got %+v", res.Stats)
	}
	if res.Sections[0].Changed[0].After != "description A2" {
		t.Fatalf("wrong filtered change: %+v", res.Sections[0].Changed[0])
	}

	// Case-insensitive match.
	if _, err := ConfigDiff(left, right, DiffOptions{Section: "INTERFACE GIGABITETHERNET0/0/1"}); err != nil {
		t.Fatalf("section match should be case-insensitive: %v", err)
	}

	// Unknown section is an error, not a silent "identical".
	if _, err := ConfigDiff(left, right, DiffOptions{Section: "interface GigabitEthernet0/0/99"}); err == nil {
		t.Fatal("an unmatched section must error rather than report identical")
	}
}

// TestConfigDiffKeepVolatile checks the escape hatch.
func TestConfigDiffKeepVolatile(t *testing.T) {
	left := "!Last configuration was updated at 2026-12-01 10:00:00+08:00\n#\nsysname R1\n#\nreturn\n"
	right := "!Last configuration was updated at 2026-12-04 12:00:00+08:00\n#\nsysname R1\n#\nreturn\n"
	res, err := ConfigDiff(left, right, DiffOptions{KeepVolatile: true})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if res.Identical {
		t.Fatal("keep_volatile must retain the stamp difference")
	}
	if res.Stats.Ignored != 0 {
		t.Fatalf("nothing should be ignored, got %v", res.Ignored)
	}
}

// TestConfigDiffLineMovesAndRepeats exercises the LCS path: a moved line is
// not reported as a change, and repeated identical lines are handled.
func TestConfigDiffLineMovesAndRepeats(t *testing.T) {
	left := "#\nvlan 10\n#\nvlan 20\n#\nvlan 30\n#\nreturn\n"
	right := "#\nvlan 30\n#\nvlan 10\n#\nvlan 20\n#\nreturn\n"
	res, err := ConfigDiff(left, right, DiffOptions{})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if res.Identical {
		t.Fatal("reordered blocks are a real difference and must be reported")
	}
	// Every block still exists on both sides, so nothing is added/removed at
	// section level; the difference shows as line moves.
	if res.Stats.SectionsAdded != 0 || res.Stats.SectionsRemoved != 0 {
		t.Fatalf("no block was created or deleted: %+v", res.Stats)
	}

	same := "#\nvlan 10\n#\nvlan 10\n#\nreturn\n"
	res2, err := ConfigDiff(same, same, DiffOptions{})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if !res2.Identical {
		t.Fatalf("repeated lines must compare identical: %s", res2.Summary)
	}
}

// TestConfigDiffEmptyAndOneSided guards the degenerate inputs.
func TestConfigDiffEmptyAndOneSided(t *testing.T) {
	res, err := ConfigDiff("", "", DiffOptions{})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if !res.Identical {
		t.Fatal("two empty captures are identical")
	}
	res2, err := ConfigDiff(comwareBaseline, "", DiffOptions{})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if res2.Identical || res2.Stats.LinesRemoved == 0 {
		t.Fatalf("an empty current side must report everything removed: %+v", res2.Stats)
	}
}

// TestConfigDiffNoVendorDictionary checks that block detection is structural:
// an unfamiliar command name still blocks correctly by indentation alone.
func TestConfigDiffNoVendorDictionary(t *testing.T) {
	left := "widget alpha\n setting one 1\n setting two 2\nwidget beta\n setting one 9\n"
	right := "widget alpha\n setting one 1\n setting two 3\nwidget beta\n setting one 9\n"
	res, err := ConfigDiff(left, right, DiffOptions{})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if res.Stats.LinesChanged != 1 || res.Sections[0].Section != "widget alpha" {
		t.Fatalf("structural blocking failed: %+v / %+v", res.Stats, res.Sections)
	}
}

// TestSectionHeaders lists blocks in capture order without duplicates.
func TestSectionHeaders(t *testing.T) {
	h := SectionHeaders(comwareBaseline)
	want := []string{"version 9.1.041, Release 9119P12", "sysname H3C", "dhcp enable",
		"dhcp server always-broadcast", "interface GigabitEthernet0/0/1", "interface GigabitEthernet0/0/3"}
	if len(h) != len(want) {
		t.Fatalf("want %d headers, got %d: %v", len(want), len(h), h)
	}
	for i := range want {
		if h[i] != want[i] {
			t.Fatalf("header %d: want %q got %q", i, want[i], h[i])
		}
	}
}

// TestIsPageFooterLine guards against stripping configuration that merely
// mentions a footer word.
func TestIsPageFooterLine(t *testing.T) {
	for _, s := range []string{"---- More ----", "  --More--  ", "请按任意键继续"} {
		if !IsPageFooterLine(s) {
			t.Fatalf("should be a footer: %q", s)
		}
	}
	for _, s := range []string{"description More-than-a-link", "---- More ---- extra", "", "   "} {
		if IsPageFooterLine(s) {
			t.Fatalf("should NOT be a footer: %q", s)
		}
	}
}

// bareEchoFixture is comwareBaseline with the command echo stripped of its
// prompt prefix — the shape of a capture taken when the job had no prompt seed
// (the first command after connecting, while the login banner owns the row).
func bareEchoFixture() string {
	return strings.Replace(comwareBaseline, "<H3C>display current-configuration", "display current-configuration", 1)
}

// TestConfigDiffStripsBareCommandEcho is the regression for the phantom
// "added 1 section / 1 line" reported on the very first timdft_config_diff call
// after connecting (MSR1000 console, 2026-12-04). promptEcho only matches a
// prompt-prefixed echo, so a bare one used to be counted as configuration.
func TestConfigDiffStripsBareCommandEcho(t *testing.T) {
	bare := bareEchoFixture()

	// Without the issued command the bare echo is indistinguishable from
	// configuration and must still surface — this asserts the bug shape, so the
	// test cannot pass by accidentally stripping everything.
	res, err := ConfigDiff(comwareBaseline, bare, DiffOptions{})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if res.Identical || res.Stats.LinesAdded != 1 {
		t.Fatalf("without CommandEcho the bare echo should surface as 1 added line, got identical=%v stats=%+v",
			res.Identical, res.Stats)
	}

	res, err = ConfigDiff(comwareBaseline, bare, DiffOptions{CommandEcho: "display current-configuration"})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if !res.Identical {
		t.Fatalf("bare echo should be stripped, got %s (%+v)", res.Summary, res.Sections)
	}
	if res.Stats.LeftLines != res.Stats.RightLines {
		t.Fatalf("line counts should match: %+v", res.Stats)
	}
}

// TestConfigDiffStripsBareEchoOnBothSides covers a baseline that was itself
// captured without a prompt seed: the echo must be dropped on the left too,
// otherwise it becomes a phantom removed line.
func TestConfigDiffStripsBareEchoOnBothSides(t *testing.T) {
	bare := bareEchoFixture()
	res, err := ConfigDiff(bare, comwareBaseline, DiffOptions{CommandEcho: "display current-configuration"})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if !res.Identical || res.Stats.LinesRemoved != 0 {
		t.Fatalf("left-side bare echo should be stripped, got %s (%+v)", res.Summary, res.Stats)
	}
}

// TestCommandEchoMatchesWholeLineOnly proves the check is exact whole-line
// equality, not a prefix or keyword guess that could eat real configuration.
func TestCommandEchoMatchesWholeLineOnly(t *testing.T) {
	right := bareEchoFixture() +
		" display current-configuration extra\n" +
		" description display current-configuration\n"
	res, err := ConfigDiff(comwareBaseline, right, DiffOptions{CommandEcho: "display current-configuration"})
	if err != nil {
		t.Fatalf("ConfigDiff: %v", err)
	}
	if res.Stats.LinesAdded != 2 {
		t.Fatalf("near-miss lines must be kept as configuration, got stats=%+v sections=%+v", res.Stats, res.Sections)
	}
}
