package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidationAndChangeWorkflow(t *testing.T) {
	device := newFakeDevice("<H3C>")
	// dry_run 基线、显式 backup、执行前漂移检查、change 复核各读一次。
	device.on("display current-configuration", fakeValidConfig(), fakeValidConfig(), fakeValidConfig(), fakeValidConfig())
	device.on("save", "Info: Save the configuration successfully.\n<H3C>")
	s := newNetdevTestServer(device)
	backupDir := t.TempDir()
	s.env.BackupsDir = func() string { return backupDir }
	s.env.NetcfgValidate = func(vendor, script string) (string, error) {
		return "检查结果: 0 严重 / 0 警告 / 0 提示", nil
	}
	s.env.Approve = func(ApprovalRequest) error { return nil }
	script := "system-view\nvlan 10"

	_, validation, err := s.toolNetcfgValidate(context.Background(), nil, netcfgValidateIn{Vendor: "h3c", Script: script})
	if err != nil || !validation.Accepted || validation.ValidationID == "" {
		t.Fatalf("validation = %+v, %v", validation, err)
	}
	dry := true
	_, planned, err := s.toolTimdftScript(context.Background(), nil, scriptIn{SessionID: "s1", Script: script, DryRun: &dry, ValidationID: validation.ValidationID})
	if err != nil || planned.ChangeID == "" || planned.ApprovalID == "" || planned.State != "approved" {
		t.Fatalf("dry_run = %+v, %v", planned, err)
	}

	execute := false
	if _, _, err := s.toolTimdftScript(context.Background(), nil, scriptIn{SessionID: "s1", Script: script, DryRun: &execute}); err == nil {
		t.Fatal("execution without validation_id/change_id was allowed")
	}
	if _, _, err := s.toolTimdftScript(context.Background(), nil, scriptIn{SessionID: "s1", Script: script + "\nvlan 20", DryRun: &execute, ValidationID: validation.ValidationID, ChangeID: planned.ChangeID, ApprovalID: planned.ApprovalID}); err == nil || !strings.Contains(err.Error(), "hash") {
		t.Fatalf("modified script was not rejected: %v", err)
	}
	if _, _, err := s.toolTimdftBackup(context.Background(), nil, backupIn{SessionID: "s1"}); err != nil {
		t.Fatal(err)
	}
	// A different or missing approval cannot authorize the approved plan.
	if _, _, err := s.toolTimdftScript(context.Background(), nil, scriptIn{SessionID: "s1", Script: script, DryRun: &execute, ValidationID: validation.ValidationID, ChangeID: planned.ChangeID, ApprovalID: "wrong"}); err == nil {
		t.Fatal("execution with a wrong approval_id was allowed")
	}
	_, executed, err := s.toolTimdftScript(context.Background(), nil, scriptIn{
		SessionID: "s1", Script: script, DryRun: &execute,
		ValidationID: validation.ValidationID, ChangeID: planned.ChangeID, ApprovalID: planned.ApprovalID,
	})
	if err != nil || executed.State != "executed" {
		t.Fatalf("execution = %+v, %v", executed, err)
	}
	if _, _, err := s.toolTimdftSaveGate(context.Background(), nil, saveGateIn{SessionID: "s1", ChangeID: planned.ChangeID}); err == nil {
		t.Fatal("save before ConfigDiff review was allowed")
	}
	if _, _, err := s.toolTimdftConfigDiff(context.Background(), nil, configDiffIn{SessionID: "s1", ChangeID: planned.ChangeID}); err != nil {
		t.Fatalf("ConfigDiff review: %v", err)
	}
	_, _, err = s.toolTimdftSaveGate(context.Background(), nil, saveGateIn{SessionID: "s1", ChangeID: planned.ChangeID})
	if err != nil {
		t.Fatalf("save after review: %v", err)
	}
	s.changeMu.Lock()
	state := s.changes[planned.ChangeID].State
	s.changeMu.Unlock()
	if state != "saved" {
		t.Fatalf("change state = %s, want saved", state)
	}
}

func TestChangeStatePersistsAndValidationExpires(t *testing.T) {
	device := newFakeDevice("<H3C>")
	env := newNetdevTestServer(device).env
	env.NetcfgValidate = func(vendor, script string) (string, error) {
		return "检查结果: 0 严重 / 0 警告 / 0 提示", nil
	}
	env.Approve = func(ApprovalRequest) error { return nil }
	stateDir := t.TempDir()
	env.StateDir = func() string { return stateDir }
	script := "system-view\nvlan 30"
	first := NewServer(env)
	_, validation, err := first.toolNetcfgValidate(context.Background(), nil, netcfgValidateIn{Script: script})
	if err != nil {
		t.Fatal(err)
	}
	dry := true
	_, approved, err := first.toolTimdftScript(context.Background(), nil, scriptIn{SessionID: "s1", Script: script, DryRun: &dry, ValidationID: validation.ValidationID})
	if err != nil {
		t.Fatal(err)
	}

	restarted := NewServer(env)
	execute := false
	// F42: an approved plan belongs to the session that approved it. After a
	// restart the session id is new, so loadPersistedChanges demotes it to
	// failed and execution must be refused — the operator re-runs a fresh
	// validated dry_run instead of resuming a plan that can never be reviewed.
	if _, _, err := restarted.toolTimdftScript(context.Background(), nil, scriptIn{
		SessionID: "s1", Script: script, DryRun: &execute, ValidationID: validation.ValidationID,
		ChangeID: approved.ChangeID, ApprovalID: approved.ApprovalID,
	}); err == nil || !strings.Contains(err.Error(), "not approved") {
		t.Fatalf("restart execution of an approved plan = %v, want refusal (state=failed)", err)
	}
	if _, err := os.Stat(filepath.Join(stateDir, "agent-changes.json")); err != nil {
		t.Fatalf("persisted state missing: %v", err)
	}
	restarted.changeMu.Lock()
	if st := restarted.changes[approved.ChangeID].State; st != "failed" {
		restarted.changeMu.Unlock()
		t.Fatalf("approved plan after restart = %s, want failed", st)
	}
	record := restarted.validations[validation.ValidationID]
	record.CreatedAt = time.Now().Add(-3 * time.Hour).Unix()
	restarted.validations[validation.ValidationID] = record
	restarted.changeMu.Unlock()
	if _, err := restarted.validationFor(script, validation.ValidationID); err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("expired validation was accepted: %v", err)
	}
}

func TestSessionAllowsOnlyOneActiveApprovedChange(t *testing.T) {
	env := newNetdevTestServer(newFakeDevice("<H3C>")).env
	env.NetcfgValidate = func(vendor, script string) (string, error) {
		return "检查结果: 0 严重 / 0 警告 / 0 提示", nil
	}
	env.Approve = func(ApprovalRequest) error { return nil }
	s := NewServer(env)
	_, validation, err := s.toolNetcfgValidate(context.Background(), nil, netcfgValidateIn{Script: "vlan 40"})
	if err != nil {
		t.Fatal(err)
	}
	dry := true
	_, first, err := s.toolTimdftScript(context.Background(), nil, scriptIn{SessionID: "s1", Script: "vlan 40", DryRun: &dry, ValidationID: validation.ValidationID})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolTimdftScript(context.Background(), nil, scriptIn{SessionID: "s1", Script: "vlan 40", DryRun: &dry, ValidationID: validation.ValidationID}); err == nil || !strings.Contains(err.Error(), "active change") {
		t.Fatalf("second active plan was approved: %v", err)
	}
	s.markSaved(first.ChangeID)
	if _, _, err := s.toolTimdftScript(context.Background(), nil, scriptIn{SessionID: "s1", Script: "vlan 40", DryRun: &dry, ValidationID: validation.ValidationID}); err != nil {
		t.Fatalf("completed session did not release the change lock: %v", err)
	}
}

func TestNetcfgStructuredFindings(t *testing.T) {
	s := NewServer(Env{NetcfgValidate: func(vendor, script string) (string, error) {
		return "厂商识别: h3c\n检查结果: 1 严重 / 1 警告 / 0 提示\n  [!!] [行7] SNMP使用默认团体字public\n  [! ] [行9] 描述为空", nil
	}})
	_, out, err := s.toolNetcfgValidate(context.Background(), nil, netcfgValidateIn{Script: "vlan 10"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Vendor != "h3c" || len(out.Findings) != 2 {
		t.Fatalf("structured report = %+v", out)
	}
	if out.Findings[0].Severity != "CRITICAL" || out.Findings[0].Line != 7 || out.Findings[1].Severity != "WARNING" || out.Findings[1].Line != 9 {
		t.Fatalf("findings = %+v", out.Findings)
	}
}

func TestNetcfgCriticalIsNotAccepted(t *testing.T) {
	s := NewServer(Env{NetcfgValidate: func(vendor, script string) (string, error) {
		return "检查结果: 1 严重 / 0 警告 / 0 提示\n结论: 存在严重问题，建议修复后再上生产。", nil
	}})
	_, out, err := s.toolNetcfgValidate(context.Background(), nil, netcfgValidateIn{Script: "vlan 10"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Accepted || out.ValidationID != "" {
		t.Fatalf("critical validation must not be executable: %+v", out)
	}
}

// F37: after a restart the session id is new, so a persisted change awaiting
// save (executed / diff_reviewed) can never satisfy save_gate's
// change_id/session check, while its deviceKey interlock would block the
// device forever. loadPersistedChanges must demote those states to failed too.
func TestRestartDemotesAwaitingSaveChanges(t *testing.T) {
	device := newFakeDevice("<H3C>")
	env := newNetdevTestServer(device).env
	env.NetcfgValidate = func(vendor, script string) (string, error) {
		return "检查结果: 0 严重 / 0 警告 / 0 提示", nil
	}
	env.Approve = func(ApprovalRequest) error { return nil }
	stateDir := t.TempDir()
	env.StateDir = func() string { return stateDir }
	script := "system-view\nvlan 30"

	first := NewServer(env)
	_, validation, err := first.toolNetcfgValidate(context.Background(), nil, netcfgValidateIn{Script: script})
	if err != nil {
		t.Fatal(err)
	}
	dry := true
	_, approved, err := first.toolTimdftScript(context.Background(), nil, scriptIn{SessionID: "s1", Script: script, DryRun: &dry, ValidationID: validation.ValidationID})
	if err != nil {
		t.Fatal(err)
	}
	execute := false
	if _, _, err := first.toolTimdftScript(context.Background(), nil, scriptIn{
		SessionID: "s1", Script: script, DryRun: &execute,
		ValidationID: validation.ValidationID, ChangeID: approved.ChangeID, ApprovalID: approved.ApprovalID,
	}); err != nil {
		t.Fatal(err)
	}
	// Leave the change awaiting save at diff_reviewed (the state a restart
	// used to strand forever).
	first.changeMu.Lock()
	first.changes[approved.ChangeID].State = "diff_reviewed"
	first.persistChangesLocked()
	first.changeMu.Unlock()

	restarted := NewServer(env)
	restarted.changeMu.Lock()
	st := restarted.changes[approved.ChangeID].State
	restarted.changeMu.Unlock()
	if st != "failed" {
		t.Fatalf("persisted change state after restart = %s, want failed (new session id; change_id/session check can never match)", st)
	}

	// The device interlock must be free again: a fresh change for the same
	// device can be validated and approved under the new session.
	_, v2, err := restarted.toolNetcfgValidate(context.Background(), nil, netcfgValidateIn{Script: "system-view\nvlan 31"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := restarted.toolTimdftScript(context.Background(), nil, scriptIn{
		SessionID: "s2", Script: "system-view\nvlan 31", DryRun: &dry, ValidationID: v2.ValidationID,
	}); err != nil {
		t.Fatalf("new change after restart blocked by stale interlock: %v", err)
	}
}

// F42: an approved-but-abandoned plan used to lock the device with no way out
// (no cancel path, and a restart kept it approved while the session id died).
// timdft_change_cancel releases the interlock and unblocks a direct save.
func TestChangeCancelReleasesDeviceAndDirectSave(t *testing.T) {
	device := newFakeDevice("<H3C>")
	device.on("display current-configuration", fakeValidConfig(), fakeValidConfig(), fakeValidConfig())
	env := newNetdevTestServer(device).env
	env.NetcfgValidate = func(vendor, script string) (string, error) {
		return "检查结果: 0 严重 / 0 警告 / 0 提示", nil
	}
	env.Approve = func(ApprovalRequest) error { return nil }
	s := NewServer(env)
	script := "system-view\nvlan 50"
	_, validation, err := s.toolNetcfgValidate(context.Background(), nil, netcfgValidateIn{Script: script})
	if err != nil {
		t.Fatal(err)
	}
	dry := true
	_, planned, err := s.toolTimdftScript(context.Background(), nil, scriptIn{SessionID: "s1", Script: script, DryRun: &dry, ValidationID: validation.ValidationID})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolTimdftScript(context.Background(), nil, scriptIn{SessionID: "s1", Script: script, DryRun: &dry, ValidationID: validation.ValidationID}); err == nil || !strings.Contains(err.Error(), "active change") {
		t.Fatalf("second dry_run was not blocked by the approved plan: %v", err)
	}
	if err := s.changeForSave("", "s1"); err == nil {
		t.Fatal("direct save should be blocked while the plan is active")
	}
	// Cancel without session_id: the abandonment path must also work when the
	// owning session is already gone.
	_, cancelled, err := s.toolTimdftChangeCancel(context.Background(), nil, changeCancelIn{ChangeID: planned.ChangeID})
	if err != nil || cancelled.State != "cancelled" {
		t.Fatalf("cancel = %+v, %v", cancelled, err)
	}
	if err := s.changeForSave("", "s1"); err != nil {
		t.Fatalf("direct save after cancel still blocked: %v", err)
	}
	if _, _, err := s.toolTimdftScript(context.Background(), nil, scriptIn{SessionID: "s1", Script: script, DryRun: &dry, ValidationID: validation.ValidationID}); err != nil {
		t.Fatalf("dry_run after cancel still blocked: %v", err)
	}
}

// F42: once commands ran, the device state owes a ConfigDiff review and save —
// such a change must NOT be cancellable.
func TestChangeCancelRefusesExecutedChange(t *testing.T) {
	device := newFakeDevice("<H3C>")
	// one capture each: dry_run baseline, execute drift check, backup, config_diff read
	device.on("display current-configuration", fakeValidConfig(), fakeValidConfig(), fakeValidConfig(), fakeValidConfig())
	device.on("save", "Info: Save the configuration successfully.\n<H3C>")
	env := newNetdevTestServer(device).env
	backupDir := t.TempDir()
	env.BackupsDir = func() string { return backupDir }
	env.NetcfgValidate = func(vendor, script string) (string, error) {
		return "检查结果: 0 严重 / 0 警告 / 0 提示", nil
	}
	env.Approve = func(ApprovalRequest) error { return nil }
	s := NewServer(env)
	script := "system-view\nvlan 60"
	_, validation, err := s.toolNetcfgValidate(context.Background(), nil, netcfgValidateIn{Script: script})
	if err != nil {
		t.Fatal(err)
	}
	dry := true
	_, planned, err := s.toolTimdftScript(context.Background(), nil, scriptIn{SessionID: "s1", Script: script, DryRun: &dry, ValidationID: validation.ValidationID})
	if err != nil {
		t.Fatal(err)
	}
	execute := false
	if _, _, err := s.toolTimdftScript(context.Background(), nil, scriptIn{
		SessionID: "s1", Script: script, DryRun: &execute,
		ValidationID: validation.ValidationID, ChangeID: planned.ChangeID, ApprovalID: planned.ApprovalID,
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolTimdftChangeCancel(context.Background(), nil, changeCancelIn{ChangeID: planned.ChangeID, SessionID: "s1"}); err == nil {
		t.Fatal("an executed change must not be cancellable")
	}
	// O13: after the change is saved the refusal says so, instead of telling
	// the operator to 'finish ConfigDiff review and save' again.
	if _, _, err := s.toolTimdftBackup(context.Background(), nil, backupIn{SessionID: "s1"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolTimdftConfigDiff(context.Background(), nil, configDiffIn{SessionID: "s1", ChangeID: planned.ChangeID}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolTimdftSaveGate(context.Background(), nil, saveGateIn{SessionID: "s1", ChangeID: planned.ChangeID}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolTimdftChangeCancel(context.Background(), nil, changeCancelIn{ChangeID: planned.ChangeID, SessionID: "s1"}); err == nil || !strings.Contains(err.Error(), "already saved") {
		t.Fatalf("saved cancel refusal = %v, want 'already saved'", err)
	}
}

// F43: a failed script owns no pending review, so it must not block a direct
// save of the commands that did succeed — but the failed change itself still
// cannot be saved through the gate.
func TestFailedChangeDoesNotBlockDirectSave(t *testing.T) {
	env := newNetdevTestServer(newFakeDevice("<H3C>")).env
	env.NetcfgValidate = func(vendor, script string) (string, error) {
		return "检查结果: 0 严重 / 0 警告 / 0 提示", nil
	}
	env.Approve = func(ApprovalRequest) error { return nil }
	s := NewServer(env)
	_, validation, err := s.toolNetcfgValidate(context.Background(), nil, netcfgValidateIn{Script: "system-view\nvlan 70"})
	if err != nil {
		t.Fatal(err)
	}
	dry := true
	_, planned, err := s.toolTimdftScript(context.Background(), nil, scriptIn{SessionID: "s1", Script: "system-view\nvlan 70", DryRun: &dry, ValidationID: validation.ValidationID})
	if err != nil {
		t.Fatal(err)
	}
	s.changeMu.Lock()
	s.changes[planned.ChangeID].State = "failed"
	s.persistChangesLocked()
	s.changeMu.Unlock()
	if err := s.changeForSave("", "s1"); err != nil {
		t.Fatalf("failed change blocked a direct save: %v", err)
	}
	if err := s.changeForSave(planned.ChangeID, "s1"); err == nil {
		t.Fatal("a failed change must not be saveable through the gate")
	}
}

// v1.5.51: the plan-level approval dialog was removed — dry_run with a valid
// validation_id approves automatically (approval_id allocated internally) and
// never calls Approve; the per-command policy gate at execution is the only
// confirmation point.
func TestDryRunApprovesWithoutPlanDialog(t *testing.T) {
	device := newFakeDevice("<H3C>")
	env := newNetdevTestServer(device).env
	env.NetcfgValidate = func(vendor, script string) (string, error) {
		return "检查结果: 0 严重 / 0 警告 / 0 提示", nil
	}
	approvals := 0
	env.Approve = func(ApprovalRequest) error { approvals++; return nil }
	s := NewServer(env)
	_, validation, err := s.toolNetcfgValidate(context.Background(), nil, netcfgValidateIn{Script: "system-view\nvlan 30"})
	if err != nil {
		t.Fatal(err)
	}
	dry := true
	_, planned, err := s.toolTimdftScript(context.Background(), nil, scriptIn{
		SessionID: "s1", Script: "system-view\nvlan 30", DryRun: &dry, ValidationID: validation.ValidationID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if planned.State != "approved" || planned.ChangeID == "" || planned.ApprovalID == "" {
		t.Fatalf("dry_run with validation = %+v, want auto-approved with change/approval ids", planned)
	}
	if approvals != 0 {
		t.Fatalf("plan-level approval dialog must be gone: Approve called %d times", approvals)
	}
}
