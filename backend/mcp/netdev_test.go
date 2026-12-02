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

func TestClassifyNetdevCommand(t *testing.T) {
	cases := []struct {
		cmd  string
		want RiskClass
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
		if got := classifyNetdevCommand(c.cmd); got != c.want {
			t.Errorf("classifyNetdevCommand(%q) = %v, want %v", c.cmd, got, c.want)
		}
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