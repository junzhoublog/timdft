package discipline

import "testing"

func TestClassifyNetdevCommand(t *testing.T) {
	cases := []struct {
		cmd  string
		want Risk
	}{
		// destructive
		{"reboot", RiskDangerous},
		{"reboot fast", RiskDangerous},
		{"REBOOT", RiskDangerous},
		{"reload", RiskDangerous},
		{"reset saved-configuration", RiskDangerous},
		{"reset saved-configuration all", RiskDangerous},
		{"delete /unreserved flash:/vrpcfg.zip", RiskDangerous},
		{"format flash:", RiskDangerous},
		{"restore factory-configuration", RiskDangerous},
		{"erase startup-config", RiskDangerous},
		{"factory-reset", RiskDangerous},
		// configuration writes
		{"save", RiskWrite},
		{"system-view", RiskRead}, // view switch alone does not modify state
		{"interface GigabitEthernet0/0/1", RiskWrite},
		{"undo shutdown", RiskWrite},
		{"ip address 192.0.2.1 24", RiskWrite},
		{"vlan 100", RiskWrite},
		{"sysname H3C", RiskWrite},
		{"acl number 3000", RiskWrite},
		{"SYSNAME NEWNAME", RiskWrite},
		// read-only
		{"display current-configuration", RiskRead},
		{"display version", RiskRead},
		{"show running-config", RiskRead},
		{"ping 192.0.2.1", RiskRead},
		{"dir", RiskRead},
		{"quit", RiskRead},
		{"return", RiskRead},
		{"", RiskRead},
		// multi-segment: worst wins
		{"display version; reboot", RiskDangerous},
		{"display version\nsave", RiskWrite},
		// reset family: session/counter resets are write-level, never read
		{"reset bgp all", RiskWrite},
		{"reset ospf process", RiskWrite},
		{"reset arp all", RiskWrite},
		{"reset counters interface GigabitEthernet0/0/1", RiskWrite},
		// unique-prefix abbreviations must not escape danger
		{"reset sav", RiskDangerous},
		{"reset sa", RiskDangerous},
		{"reset sav flash:/vrpcfg.zip", RiskDangerous},
		{"reset cu", RiskDangerous},
		{"reset rec", RiskDangerous},
		{"reb", RiskDangerous},
		{"fo flash:", RiskDangerous},
		// benign reset subcommands must not be over-graded
		{"reset snmp statistics", RiskWrite},
		{"reset stp", RiskWrite},
		{"reset ssh statistics", RiskWrite},
		// write-verb abbreviations must not escape the write grade: graded
		// read-only they skip confirmation AND become eligible for the
		// automatic view-climb retry, i.e. executed twice.
		{"int GigabitEthernet0/0/1", RiskWrite},
		{"shut", RiskWrite},
		{"un shutdown", RiskWrite},
		{"sys NEWNAME", RiskWrite},
		{"vl 100", RiskWrite},
		// tab-separated script lines: the verb matchers split on ' ' only, so
		// without whitespace normalisation these graded read-only.
		{"interface\tGigabitEthernet0/0/1", RiskWrite},
		{"reset\tsaved-configuration", RiskDangerous},
		{"reboot\tfast", RiskDangerous},
		{"display\tversion", RiskRead},
		// filesystem operations modify device storage
		{"copy flash:/a.cfg flash:/b.cfg", RiskWrite},
		{"move flash:/a.cfg flash:/b.cfg", RiskWrite},
		{"rename flash:/a.cfg flash:/b.cfg", RiskWrite},
		{"mkdir flash:/test", RiskWrite},
		{"rmdir flash:/test", RiskWrite},
		{"delete flash:/old.cfg", RiskDangerous},
	// "more" pages a file and must stay read-only despite "move"
	{"more flash:/vrpcfg.zip", RiskRead},
	// 销毁类补充：erase/halt/poweroff/upgrade 与 write erase、clear logging/config
	{"erase", RiskDangerous},
	{"erase config", RiskDangerous},
	{"halt", RiskDangerous},
	{"poweroff", RiskDangerous},
	{"upgrade", RiskDangerous},
	{"write erase", RiskDangerous},
	{"delete startup-config", RiskDangerous},
	{"delete config.text", RiskDangerous},
	{"reset factory-configuration", RiskDangerous},
	{"clear logging", RiskDangerous},
	{"clear config", RiskDangerous},
	// 写级补充：write/clear/远程接入/路由与常规配置
	{"write", RiskWrite},
	{"write memory", RiskWrite},
	{"clear counters", RiskWrite},
	{"ssh server enable", RiskWrite},
	{"stelnet server enable", RiskWrite},
	{"telnet server enable", RiskWrite},
	{"dns server 223.5.5.5", RiskWrite},
	{"route-static 0.0.0.0 0.0.0.0 192.168.1.1", RiskWrite},
	{"eth-trunk 1", RiskWrite},
	{"irf port 1/1", RiskWrite},
	{"bootrom update", RiskWrite},
}
	for _, c := range cases {
		if got := ClassifyNetdevCommand(c.cmd); got != c.want {
			t.Errorf("ClassifyNetdevCommand(%q) = %v, want %v", c.cmd, got, c.want)
		}
	}
}

// "sh" prefixes both "show" (read) and "shutdown" (write). On a Cisco/Ruijie
// CLI it is show and must not demand confirmation; on Huawei/H3C the same
// letters can be the unique abbreviation of shutdown, so the conservative
// write grade is kept. The family-free classifier stays conservative.
func TestClassifyNetdevCommandFamilyAmbiguousAbbrev(t *testing.T) {
	cases := []struct {
		cmd        string
		ciscoStyle bool
		want       Risk
	}{
		{"sh version", true, RiskRead},
		{"sh run", true, RiskRead},
		{"show running-config", true, RiskRead},
		{"mo flash:/x", true, RiskRead}, // more, not move
		// Exact / unambiguous write verbs stay write on BOTH families.
		{"shutdown", true, RiskWrite},
		{"shut", true, RiskWrite},
		{"interface GigabitEthernet0/0/1", true, RiskWrite},
		{"save", true, RiskWrite},
		// Huawei/H3C: ambiguous abbreviation keeps the write grade.
		{"sh", false, RiskWrite},
		{"sh version", false, RiskWrite},
		{"shutdown", false, RiskWrite},
		{"mo flash:/x", false, RiskWrite},
		// Danger is never relaxed by the family.
		{"reboot", true, RiskDangerous},
		{"reset saved-configuration", true, RiskDangerous},
		{"reboot", false, RiskDangerous},
	}
	for _, c := range cases {
		if got := ClassifyNetdevCommandFamily(c.cmd, c.ciscoStyle); got != c.want {
			t.Errorf("ClassifyNetdevCommandFamily(%q, cisco=%v) = %v, want %v", c.cmd, c.ciscoStyle, got, c.want)
		}
	}
	// The family-free entry point must remain the conservative one.
	if got := ClassifyNetdevCommand("sh version"); got != RiskWrite {
		t.Errorf("ClassifyNetdevCommand must stay conservative, got %v", got)
	}
}
