package mcp

import (
	"context"
	"strings"
	"testing"

	"github.com/junzhoublog/timdft/backend/discipline"
)

// changeTestServer wires the change workflow onto the synthetic netdev console.
func changeTestServer(t *testing.T, dev *fakeDevice) *Server {
	t.Helper()
	s := newNetdevTestServer(dev)
	dir := t.TempDir()
	s.env.BackupsDir = func() string { return dir }
	s.env.StateDir = func() string { return dir }
	s.env.NetcfgValidate = func(vendor, script string) (string, error) {
		return "检查结果: 0 严重 / 0 警告 / 0 提示", nil
	}
	s.env.Approve = func(ApprovalRequest) error { return nil }
	return s
}

// dryRunPlan validates then plans a script, returning the tool error verbatim so
// interlock refusals can be asserted. The returned ValidationID is the one the
// change is bound to — re-validating would mint a different id.
func dryRunPlan(s *Server, sessionID, script string) (scriptOut, error) {
	_, validation, err := s.toolNetcfgValidate(context.Background(), nil, netcfgValidateIn{Vendor: "h3c", Script: script})
	if err != nil || validation.ValidationID == "" {
		return scriptOut{}, err
	}
	dry := true
	_, out, err := s.toolTimdftScript(context.Background(), nil, scriptIn{
		SessionID: sessionID, Script: script, DryRun: &dry, ValidationID: validation.ValidationID,
	})
	return out, err
}

func executePlan(s *Server, planned scriptOut, script string) (scriptOut, error) {
	execute := false
	_, out, err := s.toolTimdftScript(context.Background(), nil, scriptIn{
		SessionID: "s1", Script: script, DryRun: &execute,
		ValidationID: planned.ValidationID, ChangeID: planned.ChangeID, ApprovalID: planned.ApprovalID,
	})
	return out, err
}

// F47: a transient device-name resolution miss must not degrade deviceKey to a
// session-scoped key — another channel may already hold device:<name> for the
// same device, and the two keys would not interlock. The session keeps its
// last known name.
func TestDeviceKeyKeepsLastKnownNameOnTransientMiss(t *testing.T) {
	s := changeTestServer(t, newFakeDevice("<H3C>"))
	nameBySession := map[string]string{"s1": "H3C"}
	s.env.DeviceName = func(id string) string { return nameBySession[id] }
	// Keep the prompt-capture fallback out of this test: it is exercised by
	// TestDeviceKeyFallsBackToPromptCapture.
	s.env.Capture = nil

	if key, ok := s.deviceKey("s1"); key != "device:h3c" || !ok {
		t.Fatalf("first resolve = %q identified=%v, want device:h3c", key, ok)
	}
	nameBySession["s1"] = "" // transient parsing miss (prompt momentarily unreadable)
	if key, ok := s.deviceKey("s1"); key != "device:h3c" || !ok {
		t.Fatalf("after transient miss = %q identified=%v, want device:h3c (last known name)", key, ok)
	}
	nameBySession["s1"] = "H3C"
	if key, ok := s.deviceKey("s1"); key != "device:h3c" || !ok {
		t.Fatalf("re-resolve = %q identified=%v, want device:h3c", key, ok)
	}
	// A session that never resolved a name still falls back to the session key.
	if key, ok := s.deviceKey("s2"); key != "session:s2" || ok {
		t.Fatalf("never-resolved = %q identified=%v, want session:s2 false", key, ok)
	}
}

// F47 interlock: while s1 is pinned to device:h3c by its last known name,
// another session (s2) whose DeviceName reports the same H3C must be refused.
func TestDeviceKeyLastKnownNameStillInterlocks(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	dev.on("display current-configuration", "display current-configuration\nsysname H3C\n<H3C>")
	s := changeTestServer(t, dev)
	nameBySession := map[string]string{"s1": "H3C", "s2": "H3C"}
	s.env.DeviceName = func(id string) string { return nameBySession[id] }

	if _, err := dryRunPlan(s, "s1", "system-view\nvlan 10"); err != nil {
		t.Fatal(err)
	}
	// s1 loses its name transiently; s2 sees H3C — the interlock must still hold.
	nameBySession["s1"] = ""
	if _, err := dryRunPlan(s, "s2", "system-view\nvlan 10"); err == nil || !strings.Contains(err.Error(), "already owns this device") {
		t.Fatalf("s2 must be blocked by s1's pinned device:h3c, got %v", err)
	}
}

// Two sessions to the SAME physical device must share one active-change slot.
// The previous per-session interlock let a serial and a Telnet session each hold
// an approved change against one device.
func TestChangeInterlockIsDeviceScopedNotSessionScoped(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	dev.on("display current-configuration", "display current-configuration\nsysname H3C\n<H3C>")
	s := changeTestServer(t, dev)
	script := "system-view\nvlan 10"

	first, err := dryRunPlan(s, "s1", script)
	if err != nil || first.State != "approved" {
		t.Fatalf("first plan = %+v, err = %v", first, err)
	}
	if !first.DeviceIdentified || first.DeviceKey != "device:h3c" {
		t.Fatalf("device identity = %q identified=%v", first.DeviceKey, first.DeviceIdentified)
	}
	if _, err := dryRunPlan(s, "s2", script); err == nil || !strings.Contains(err.Error(), "already owns this device") {
		t.Fatalf("second session on the same device must be refused, got %v", err)
	}
	// O5: the refused dry_run must not leave a planned record behind.
	s.changeMu.Lock()
	s2Records := 0
	for _, c := range s.changes {
		if c.SessionID == "s2" {
			s2Records++
		}
	}
	s.changeMu.Unlock()
	if s2Records != 0 {
		t.Fatalf("refused dry_run left %d change record(s) for s2", s2Records)
	}
}

// Different devices must not block each other.
func TestChangeInterlockAllowsDifferentDevices(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	dev.on("display current-configuration", "display current-configuration\nsysname H3C\n<H3C>")
	s := changeTestServer(t, dev)
	s.env.DeviceName = func(id string) string {
		if id == "s1" {
			return "H3C-A"
		}
		return "H3C-B"
	}
	script := "system-view\nvlan 10"
	if out, err := dryRunPlan(s, "s1", script); err != nil || out.State != "approved" {
		t.Fatalf("device A plan = %+v, err = %v", out, err)
	}
	if out, err := dryRunPlan(s, "s2", script); err != nil || out.State != "approved" {
		t.Fatalf("device B must not be blocked by device A: %+v, err = %v", out, err)
	}
}

// F47 boundary: a freshly connected session the app-side resolver has not seen
// yet still gets identified from the prompt line read off its screen — the
// interlock key is device:<name>, not session:<id>.
func TestDeviceKeyFallsBackToPromptCapture(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	s := changeTestServer(t, dev)
	s.env.DeviceName = func(string) string { return "" } // app parser missed
	if key, ok := s.deviceKey("s1"); key != "device:h3c" || !ok {
		t.Fatalf("prompt capture fallback = %q identified=%v, want device:h3c", key, ok)
	}
}

func TestPromptDeviceName(t *testing.T) {
	cases := map[string]string{
		"<H3C>":                      "H3C",
		"[H3C]":                      "H3C",
		"[H3C-GigabitEthernet0/0/1]": "H3C",
		"[~HUAWEI]":                  "HUAWEI",
		"Switch#":                    "Switch",
		"R1(config)#":                "R1",
		"<H3C>display clock":         "H3C",
		"[H3C]display clock":         "H3C",
		"hello":                      "",
		"":                           "",
	}
	for in, want := range cases {
		if got := promptDeviceName(in); got != want {
			t.Errorf("promptDeviceName(%q) = %q, want %q", in, got, want)
		}
	}
}

// An unresolved device name falls back to the session-scoped interlock and says
// so, instead of silently claiming device-level protection.
func TestChangeInterlockFallsBackWhenDeviceUnidentified(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	dev.on("display current-configuration", "display current-configuration\nsysname H3C\n<H3C>")
	s := changeTestServer(t, dev)
	s.env.DeviceName = func(string) string { return "" }
	// Nothing readable on screen either — the prompt-capture fallback needs Capture.
	s.env.Capture = nil
	script := "system-view\nvlan 10"

	out, err := dryRunPlan(s, "s1", script)
	if err != nil || out.State != "approved" {
		t.Fatalf("plan = %+v, err = %v", out, err)
	}
	if out.DeviceIdentified || out.DeviceKey != "session:s1" {
		t.Fatalf("fallback key = %q identified=%v", out.DeviceKey, out.DeviceIdentified)
	}
	if _, err := dryRunPlan(s, "s2", script); err != nil {
		t.Fatalf("a different session must still be allowed under session scope: %v", err)
	}
	if _, err := dryRunPlan(s, "s1", script); err == nil || !strings.Contains(err.Error(), "already owns this device") {
		t.Fatalf("the same session must still interlock, got %v", err)
	}
}

// Optimistic concurrency: whoever changed the device between approval and
// execute — another instance, another session or a human — the execute step
// refuses the stale plan instead of running it.
func TestExecuteRefusesAfterConfigurationDrift(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	// Queued replies: the approval read-back sees the first, the pre-execute
	// read-back sees the second (someone added vlan 99 in between).
	dev.on("display current-configuration",
		"display current-configuration\nsysname H3C\n<H3C>",
		"display current-configuration\nsysname H3C\nvlan 99\n<H3C>")
	s := changeTestServer(t, dev)
	script := "system-view\nvlan 10"

	planned, err := dryRunPlan(s, "s1", script)
	if err != nil || planned.State != "approved" {
		t.Fatalf("plan = %+v, err = %v", planned, err)
	}
	if !planned.BaselineProtected {
		t.Fatalf("baseline must be armed on a netdev console: %+v", planned)
	}
	if _, err := executePlan(s, planned, script); err == nil || !strings.Contains(err.Error(), "drift") {
		t.Fatalf("drifted device must block execution, got %v", err)
	}
	s.changeMu.Lock()
	state := s.changes[planned.ChangeID].State
	s.changeMu.Unlock()
	if state != "stale" {
		t.Fatalf("change state = %s, want stale so a fresh plan can proceed", state)
	}
}

// An unchanged device must still execute: the drift guard compares normalized
// configuration, not raw capture stamps.
func TestExecuteProceedsWhenOnlyVolatileStampsDiffer(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	dev.on("display current-configuration",
		"display current-configuration\n!Last configuration was updated at 2026-12-31 10:00:00\nsysname H3C\nvlan 10\n<H3C>",
		"display current-configuration\n!Last configuration was updated at 2026-12-31 11:30:00\nsysname H3C\nvlan 10\n<H3C>")
	s := changeTestServer(t, dev)
	script := "system-view\nvlan 10"

	planned, err := dryRunPlan(s, "s1", script)
	if err != nil || !planned.BaselineProtected {
		t.Fatalf("plan = %+v, err = %v", planned, err)
	}
	out, err := executePlan(s, planned, script)
	if err != nil {
		t.Fatalf("volatile-only difference must not block execution: %v", err)
	}
	if out.State != "executed" {
		t.Fatalf("state = %s, want executed", out.State)
	}
}

// A session that cannot be read back reports the missing protection instead of
// silently claiming it.
func TestBaselineUnavailableIsReportedNotSilent(t *testing.T) {
	s := changeTestServer(t, newFakeDevice("<H3C>"))
	s.env.Foreground = nil
	hash, note := s.captureConfigBaseline(context.Background(), "s1")
	if hash != "" || note == "" {
		t.Fatalf("without a foreground engine: hash=%q note=%q", hash, note)
	}

	s2 := changeTestServer(t, newFakeDevice("<H3C>"))
	s2.env.SessionShell = func(string) string { return "bash" }
	hash, note = s2.captureConfigBaseline(context.Background(), "s1")
	if hash != "" || note == "" {
		t.Fatalf("on a shell session: hash=%q note=%q", hash, note)
	}
}

// When no baseline could be captured the drift guard is skipped rather than
// blocking a flow that never had read-back capability.
func TestExecuteSkipsDriftCheckWhenNoBaseline(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	dev.on("display current-configuration", "display current-configuration\nsysname H3C\n<H3C>")
	s := changeTestServer(t, dev)
	script := "system-view\nvlan 10"

	planned, err := dryRunPlan(s, "s1", script)
	if err != nil || !planned.BaselineProtected {
		t.Fatalf("plan = %+v, err = %v", planned, err)
	}
	// Simulate an approval that could not read the device back.
	s.changeMu.Lock()
	s.changes[planned.ChangeID].BaselineHash = ""
	s.changes[planned.ChangeID].BaselineNote = "read-back unavailable at approval"
	s.changeMu.Unlock()

	out, err := executePlan(s, planned, script)
	if err != nil || out.State != "executed" {
		t.Fatalf("execution without a baseline must still work: %+v, %v", out, err)
	}
}

// The fingerprint uses the same volatility rules as ConfigDiff.
func TestConfigFingerprintIgnoresVolatileStamps(t *testing.T) {
	a := "!Software Version V200R001\n!Last configuration was updated at 2026-12-31 10:00:00\nsysname H3C\nvlan 10\n"
	b := "!Software Version V200R001\n!Last configuration was updated at 2026-12-31 11:30:00\nsysname H3C\nvlan 10\n"
	if discipline.ConfigFingerprint(a, "") != discipline.ConfigFingerprint(b, "") {
		t.Fatal("capture stamps must not change the fingerprint")
	}
	c := strings.Replace(b, "vlan 10", "vlan 20", 1)
	if discipline.ConfigFingerprint(a, "") == discipline.ConfigFingerprint(c, "") {
		t.Fatal("a real configuration change must change the fingerprint")
	}
}
