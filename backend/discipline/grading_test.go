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
	}
	for _, c := range cases {
		if got := ClassifyNetdevCommand(c.cmd); got != c.want {
			t.Errorf("ClassifyNetdevCommand(%q) = %v, want %v", c.cmd, got, c.want)
		}
	}
}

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

func TestLooksLikeVendorError(t *testing.T) {
	yes := []string{
		"Error: Unrecognized command",
		"% Invalid input detected",
		"Error: Incomplete command",
		"Error: Wrong parameter",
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
