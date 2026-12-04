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
	}
	for _, c := range cases {
		if got := ClassifyNetdevCommand(c.cmd); got != c.want {
			t.Errorf("ClassifyNetdevCommand(%q) = %v, want %v", c.cmd, got, c.want)
		}
	}
}
