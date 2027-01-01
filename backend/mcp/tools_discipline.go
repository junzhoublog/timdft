package mcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/junzhoublog/timdft/backend/discipline"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerDisciplineTools installs the TIMDFT installation & maintenance
// tool group: script execution with dry-run plans, first-login backups,
// per-day operation logs and the save gate.
func (s *Server) registerDisciplineTools(srv *mcp.Server) {
	addAuditedTool(s, srv, &mcp.Tool{
		Name:        "timdft_script",
		Description: "Execute a NetCfg-style command script on a network-device session. In the full TIMDFT app, validate the identical script first, then dry_run with validation_id to approve the complete plan and receive change_id + approval_id. Execution requires validation_id, change_id and approval_id for an approved change. Vendor errors stop at the first failure, and save lines always remain for timdft_save_gate.",
	}, s.toolTimdftScript)

	addAuditedTool(s, srv, &mcp.Tool{
		Name: "timdft_backup",
		Description: "Back up the device's running configuration to the backups directory and " +
			"return the file path. The read-back command is chosen from the CLI family " +
			"detected on the session prompt (display current-configuration on Huawei/H3C, " +
			"show running-config on Cisco/Ruijie/ZTE). On serial/telnet sessions the first " +
			"command execution also auto-backs-up when no backup exists yet.",
	}, s.toolTimdftBackup)

	addAuditedTool(s, srv, &mcp.Tool{
		Name:        "timdft_audit",
		Description: "Read the tail of today's TIMDFT operation log (operations-YYYYMMDD.log).",
	}, s.toolTimdftAudit)

	addAuditedTool(s, srv, &mcp.Tool{
		Name: "timdft_save_gate",
		Description: "Send the save command on its own — never inside a script. " +
			"Automatically detects the current view: if the terminal sits in a " +
			"configuration view ([FZ-FW] / [FZ-FW-GigabitEthernet0/0/1]) it sends " +
			"return first, then save from the user view (<FZ-FW>). Any y/n prompt " +
			"the device raises is answered with 'y'. When the session has an unfinished " +
			"change, pass its change_id after the live timdft_config_diff review.",
	}, s.toolTimdftSaveGate)

	addAuditedTool(s, srv, &mcp.Tool{
		Name: "timdft_change_cancel",
		Description: "Abandon a change the operator decided not to proceed with (a dry_run that was approved but should not run, or a script that failed midway). " +
			"Cancelling releases the device interlock so a new validated dry_run can start and a direct timdft_save_gate is no longer blocked. " +
			"Only planned / approved / failed / stale changes can be cancelled: once commands ran, the change must still go through timdft_config_diff review and timdft_save_gate. " +
			"change_id is required; session_id is optional and, when given, must own the change.",
	}, s.toolTimdftChangeCancel)
}

// ── Inputs / outputs ──────────────────────────────────────────────────

type scriptIn struct {
	SessionID    string `json:"session_id" jsonschema:"session id from list_sessions"`
	Script       string `json:"script" jsonschema:"NetCfg-style script: # and ! lines are comments, blank lines skipped, lone y = confirmation line, save lines are pulled out"`
	DryRun       *bool  `json:"dry_run,omitempty" jsonschema:"parse only and return the plan (default true)"`
	ValidationID string `json:"validation_id,omitempty" jsonschema:"validation id returned by timdft_netcfg_validate for the identical script"`
	ChangeID     string `json:"change_id,omitempty" jsonschema:"change id returned by the validated dry_run"`
	ApprovalID   string `json:"approval_id,omitempty" jsonschema:"approval id returned after the user approves the complete dry_run plan"`
}

type scriptPlanOut struct {
	Lines     []discipline.ScriptLine `json:"lines"`
	ExecCount int                     `json:"exec_count"` // executable lines (confirm included, save excluded)
	SaveCount int                     `json:"save_count"` // save lines pulled out for the gate
	HasDanger bool                    `json:"has_danger"` // any line graded danger
}

// scriptOut carries the dry-run plan (dry_run=true) or the execution report
// (dry_run=false) — one tool, two shapes, one schema.
type scriptOut struct {
	Plan         scriptPlanOut `json:"plan,omitempty"`
	Executed     []lineResult  `json:"executed,omitempty"`
	Failed       *lineResult   `json:"failed,omitempty"`
	Remaining    []string      `json:"remaining,omitempty"`
	Saves        []string      `json:"saves,omitempty"`
	SavedBackup  string        `json:"saved_backup,omitempty"`
	ValidationID string        `json:"validation_id,omitempty"`
	ChangeID     string        `json:"change_id,omitempty"`
	ApprovalID   string        `json:"approval_id,omitempty"`
	State        string        `json:"state,omitempty"`
	// DeviceKey/DeviceIdentified report the interlock scope; BaselineProtected
	// and BaselineNote report whether pre-execute drift detection is armed.
	DeviceKey         string `json:"device_key,omitempty"`
	DeviceIdentified  bool   `json:"device_identified,omitempty"`
	BaselineProtected bool   `json:"baseline_protected,omitempty"`
	BaselineNote      string `json:"baseline_note,omitempty"`
}

type lineResult struct {
	No      int    `json:"no"`
	Command string `json:"command"`
	Output  string `json:"output,omitempty"`
	Error   string `json:"error,omitempty"`
}

type backupIn struct {
	SessionID string `json:"session_id" jsonschema:"session id from list_sessions"`
}

type backupOut struct {
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	First bool   `json:"first"` // whether this was the first backup of the device
}

type auditIn struct {
	Lines *int `json:"lines,omitempty" jsonschema:"tail lines to return (default 50)"`
}

type auditOut struct {
	Log string `json:"log"`
}

type saveGateIn struct {
	SessionID string `json:"session_id" jsonschema:"session id from list_sessions"`
	ChangeID  string `json:"change_id,omitempty" jsonschema:"change id after its live ConfigDiff review; required when the session has an unfinished change"`
}

type saveGateOut struct {
	Stdout   string `json:"stdout"`
	Answered bool   `json:"answered"`
	ChangeID string `json:"change_id,omitempty"`
}

type changeCancelIn struct {
	ChangeID  string `json:"change_id" jsonschema:"change id returned by the validated dry_run"`
	SessionID string `json:"session_id,omitempty" jsonschema:"session id from list_sessions; optional, when given it must own the change"`
}

type changeCancelOut struct {
	ChangeID  string `json:"change_id"`
	State     string `json:"state"`
	DeviceKey string `json:"device_key,omitempty"`
}

// opsDir resolves the operation-log directory (nil-safe).
func (s *Server) opsDir() string {
	if s.env.OpsLogDir != nil {
		return s.env.OpsLogDir()
	}
	return ""
}

// backupsDir resolves the backup directory (nil-safe).
func (s *Server) backupsDir() string {
	if s.env.BackupsDir != nil {
		return s.env.BackupsDir()
	}
	return ""
}

// deviceName resolves the device's name from the session (nil-safe). The last
// non-empty name a session resolved to is remembered: a transient parsing miss
// (prompt momentarily unreadable) falls back to that name instead of returning
// "" — which would turn deviceKey into a session-scoped key and let a second
// channel take a device-level interlock on the same device (F47).
func (s *Server) deviceName(sessionID string) string {
	name := ""
	if s.env.DeviceName != nil {
		name = strings.TrimSpace(s.env.DeviceName(sessionID))
	}
	if name == "" {
		// A just-connected session may not have been seen by the app-side name
		// resolver yet (its screen still holds the prompt). Read the prompt
		// line straight from the terminal before giving up — otherwise this
		// session gets a session-scoped interlock key while another channel
		// holds device:<name> for the same device (F47 boundary).
		if prompt := s.capturePrompt(sessionID); prompt != "" {
			name = promptDeviceName(prompt)
		}
	}
	if name != "" {
		s.deviceNameMu.Lock()
		if s.lastDeviceName == nil {
			s.lastDeviceName = make(map[string]string)
		}
		s.lastDeviceName[sessionID] = name
		s.deviceNameMu.Unlock()
		return name
	}
	s.deviceNameMu.Lock()
	defer s.deviceNameMu.Unlock()
	return s.lastDeviceName[sessionID]
}

// netdevSession reports whether the session is a network-device CLI console
// (no shell detected).
func (s *Server) netdevSession(sessionID string) bool {
	return s.env.SessionShell != nil && s.env.SessionShell(sessionID) == ""
}

// backupReadCommand picks the configuration read-back command matching the CLI
// family detected from the session prompt: Cisco/Ruijie/ZTE use
// "show running-config"; Huawei/H3C use "display current-configuration".
// Hardcoding the Huawei verb made backups on Cisco-family devices issue a
// command the device rejects — an empty or wrong baseline.
func backupReadCommand(prompt string) string {
	if isCiscoStylePrompt(prompt) {
		return "show running-config"
	}
	return "display current-configuration"
}

// autoBackupIfFirst serializes a first-login configuration backup before the
// user's command runs: serial/telnet sessions with no backup yet collect the
// family-appropriate read-back command through the same job engine.
func (s *Server) autoBackupIfFirst(sessionID string) (string, bool, error) {
	if !s.netdevSession(sessionID) {
		return "", false, nil
	}
	device := s.deviceName(sessionID)
	if device == "" {
		return "", false, nil
	}
	dir := s.backupsDir()
	if dir == "" {
		return "", false, nil
	}
	store := discipline.NewBackupStore(dir)
	if store.HasBackup(device) {
		return "", false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	readCmd := backupReadCommand(s.capturePrompt(sessionID))
	jobID, err := s.env.Foreground.StartForeground(sessionID, readCmd, 60000)
	if err != nil {
		return "", false, err
	}
	stdout, _, _, state, pollErr := s.pollForeground(ctx, jobID, 90000)
	if pollErr != nil {
		return "", false, pollErr
	}
	if state != StateExited {
		return "", false, fmt.Errorf("configuration collection did not complete (state=%s)", state)
	}
	if dropped := s.captureDropped(jobID); dropped > 0 {
		return "", false, fmt.Errorf("configuration capture incomplete: %d bytes discarded at the buffer cap; refusing to store a truncated baseline", dropped)
	}
	path, err := store.Save(device, string(stdout))
	if err != nil {
		return "", false, err
	}
	return path, true, nil
}

// PrepareForegroundCommand establishes the first-login baseline before any
// device command reaches the terminal. The backup read itself is the explicit
// recursion guard because it also travels through App.StartForeground.
func (s *Server) PrepareForegroundCommand(sessionID, command string) error {
	if !s.netdevSession(sessionID) || s.env.Foreground == nil {
		return nil
	}
	if strings.TrimSpace(command) == backupReadCommand(s.capturePrompt(sessionID)) {
		return nil
	}
	path, ok, err := s.autoBackupIfFirst(sessionID)
	if err != nil {
		return fmt.Errorf("first-login backup refused the command: %w", err)
	}
	if ok {
		s.opsAppend("timdft_backup", "auto first-login backup: "+path, "ok")
	}
	return nil
}

// captureDropped reports bytes a job discarded when its output buffer filled.
// A non-zero value means the capture is incomplete and the lost tail cannot be
// recovered by re-polling, so configuration paths must refuse it. The optional
// interface keeps existing test fakes working unchanged.
func (s *Server) captureDropped(jobID string) int64 {
	if r, ok := s.env.Foreground.(interface{ JobDroppedBytes(string) int64 }); ok {
		return r.JobDroppedBytes(jobID)
	}
	return 0
}

// pollForeground waits for a foreground job to finish, polling the registry.
func (s *Server) pollForeground(ctx context.Context, jobID string, timeoutMs int) ([]byte, []byte, int, string, error) {
	deadline := time.Now().Add(time.Duration(timeoutMs) * time.Millisecond)
	for {
		// max=0: return the whole captured buffer. A poll-level cap used to cut
		// a long configuration read-back at 64 KiB with no truncation signal;
		// memory stays bounded by the job's own buffer cap, whose overflow is
		// reported separately through captureDropped.
		stdout, stderr, code, state, err := s.env.Foreground.PollForeground(jobID, 0, 0)
		if err != nil || state == StateExited || state == StateError ||
			state == StateSessionClosed {
			return stdout, stderr, code, state, err
		}
		if time.Now().After(deadline) {
			return stdout, stderr, code, StateTimeout, nil
		}
		select {
		case <-ctx.Done():
			return stdout, stderr, code, StateTimeout, ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
}

// execOneLine sends one script line through the job engine, gates danger
// lines through the approval dialog, and returns the collected output.
// Confirmation lines ('y') are sent verbatim without grading. Before the
// command itself, the terminal's view is aligned with what the command
// expects (view.go) so a script can start from any view state.
func (s *Server) execOneLine(ctx context.Context, req *mcp.CallToolRequest, sessionID string, line discipline.ScriptLine) (string, error) {
	if line.Kind == discipline.KindCommand {
		// Full view alignment with probe-and-climb (view.go): works from
		// any view state, no command dictionary.
		return s.execNetdevCommand(ctx, req, sessionID, line.Command)
	}
	// Confirmation line ('y'): sent verbatim without grading or alignment.
	jobID, err := s.env.Foreground.StartForeground(sessionID, line.Command, 30000)
	if err != nil {
		return "", err
	}
	stdout, _, _, state, _ := s.pollForeground(ctx, jobID, 35000)
	if state != StateExited {
		return "", fmt.Errorf("confirmation did not complete (state=%s)", state)
	}
	return string(stdout), nil
}

// toolTimdftScript implements timdft_script.
func (s *Server) toolTimdftScript(ctx context.Context, req *mcp.CallToolRequest, in scriptIn) (*mcp.CallToolResult, scriptOut, error) {
	if strings.TrimSpace(in.SessionID) == "" {
		return nil, scriptOut{}, fmt.Errorf("session_id is required")
	}
	if strings.TrimSpace(in.Script) == "" {
		return nil, scriptOut{}, fmt.Errorf("script is required")
	}
	dry := true
	if in.DryRun != nil {
		dry = *in.DryRun
	}
	lines := discipline.ParseScript(in.Script)
	plan := scriptPlanOut{
		Lines:     lines,
		ExecCount: len(discipline.CommandLines(lines)),
		SaveCount: len(discipline.SaveLines(lines)),
		HasDanger: false,
	}
	for _, l := range lines {
		if l.Risk == discipline.RiskDangerous {
			plan.HasDanger = true
			break
		}
	}
	if dry {
		out := scriptOut{Plan: plan, ValidationID: in.ValidationID}
		if in.ValidationID != "" {
			change, err := s.createChange(in.SessionID, in.Script, in.ValidationID)
			if err != nil {
				return nil, scriptOut{}, err
			}
			if err := s.approveChange(ctx, req, change, plan); err != nil {
				s.dropPlannedChange(change.ID)
				return nil, scriptOut{}, err
			}
			out.ChangeID = change.ID
			out.ApprovalID = change.ApprovalID
			out.State = change.State
			out.DeviceKey = change.DeviceKey
			out.DeviceIdentified = change.DeviceIdentified
			out.BaselineProtected = change.BaselineHash != ""
			out.BaselineNote = change.BaselineNote
		}
		return nil, out, nil
	}

	change, err := s.changeForExecution(ctx, in.ChangeID, in.ValidationID, in.ApprovalID, in.SessionID, in.Script)
	if err != nil {
		return nil, scriptOut{}, err
	}
	execOut := scriptOut{Saves: []string{}, ValidationID: in.ValidationID, ChangeID: in.ChangeID, ApprovalID: in.ApprovalID, State: "executing"}
	cmdLines := discipline.CommandLines(lines)
	for i, l := range cmdLines {
		summary := fmt.Sprintf("timdft_script line %d: %s", l.No, l.Command)
		stdout, err := s.execOneLine(ctx, req, in.SessionID, l)
		res := lineResult{No: l.No, Command: l.Command}
		if err != nil {
			res.Error = err.Error()
			execOut.Failed = &res
			s.opsAppend("timdft_script", summary, "failed")
			for _, rest := range cmdLines[i+1:] {
				execOut.Remaining = append(execOut.Remaining, rest.Command)
			}
			break
		}
		res.Output = truncateForPlan(stdout)
		if discipline.LooksLikeVendorError(stdout) {
			res.Error = "vendor error in output"
			execOut.Failed = &res
			s.opsAppend("timdft_script", summary, "failed")
			for _, rest := range cmdLines[i+1:] {
				execOut.Remaining = append(execOut.Remaining, rest.Command)
			}
			break
		}
		execOut.Executed = append(execOut.Executed, res)
		s.opsAppend("timdft_script", summary, "ok")
	}
	for _, l := range discipline.SaveLines(lines) {
		execOut.Saves = append(execOut.Saves, l.Command)
	}
	s.finishChange(change, execOut.Failed != nil)
	if change != nil {
		execOut.State = change.State
	} else if execOut.Failed != nil {
		execOut.State = "failed"
	} else {
		execOut.State = "executed"
	}
	return nil, execOut, nil
}

func truncateForPlan(s string) string {
	if len(s) > 400 {
		return s[:400] + "…"
	}
	return s
}

// toolTimdftBackup implements timdft_backup.
func (s *Server) toolTimdftBackup(ctx context.Context, req *mcp.CallToolRequest, in backupIn) (*mcp.CallToolResult, backupOut, error) {
	if strings.TrimSpace(in.SessionID) == "" {
		return nil, backupOut{}, fmt.Errorf("session_id is required")
	}
	device := s.deviceName(in.SessionID)
	if device == "" {
		return nil, backupOut{}, fmt.Errorf("cannot determine device name for session %s", in.SessionID)
	}
	dir := s.backupsDir()
	if dir == "" {
		return nil, backupOut{}, fmt.Errorf("backup directory not configured")
	}
	store := discipline.NewBackupStore(dir)
	first := !store.HasBackup(device)
	readCmd := backupReadCommand(s.capturePrompt(in.SessionID))
	jobID, err := s.env.Foreground.StartForeground(in.SessionID, readCmd, 60000)
	if err != nil {
		return nil, backupOut{}, err
	}
	stdout, _, _, state, _ := s.pollForeground(ctx, jobID, 90000)
	if state != StateExited {
		return nil, backupOut{}, fmt.Errorf("collection did not complete (state=%s)", state)
	}
	if dropped := s.captureDropped(jobID); dropped > 0 {
		return nil, backupOut{}, fmt.Errorf("configuration capture incomplete: %d bytes discarded at the buffer cap; refusing to store a truncated baseline", dropped)
	}
	path, err := store.Save(device, string(stdout))
	if err != nil {
		return nil, backupOut{}, err
	}
	s.opsAppend("timdft_backup", fmt.Sprintf("%s -> %s", device, path), "ok")
	return nil, backupOut{Path: path, Size: int64(len(stdout)), First: first}, nil
}

// toolTimdftAudit implements timdft_audit.
func (s *Server) toolTimdftAudit(ctx context.Context, req *mcp.CallToolRequest, in auditIn) (*mcp.CallToolResult, auditOut, error) {
	n := 50
	if in.Lines != nil && *in.Lines > 0 {
		n = *in.Lines
	}
	dir := s.opsDir()
	if dir == "" {
		return nil, auditOut{}, fmt.Errorf("operation log directory not configured")
	}
	log := discipline.NewOpsLog(dir).ReadTail(n)
	// F9：把外接 MCP 与审批（mcp-audit.log）并入同一审计出口，避免两本账。
	if ext := readExternalAuditTail(filepath.Join(filepath.Dir(dir), "mcp-audit.log"), n); ext != "" {
		log += "\n\n── 外接 MCP 与审批 ──\n" + ext
	}
	s.opsAppend("timdft_audit", fmt.Sprintf("last %d lines", n), "ok")
	return nil, auditOut{Log: log}, nil
}

// readExternalAuditTail returns the last n lines of the external MCP audit log
// (tool calls + approval verdicts), or "" when absent.
func readExternalAuditTail(path string, n int) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// toolTimdftSaveGate implements timdft_save_gate.
func (s *Server) toolTimdftSaveGate(ctx context.Context, req *mcp.CallToolRequest, in saveGateIn) (*mcp.CallToolResult, saveGateOut, error) {
	if strings.TrimSpace(in.SessionID) == "" {
		return nil, saveGateOut{}, fmt.Errorf("session_id is required")
	}
	if err := s.changeForSave(in.ChangeID, in.SessionID); err != nil {
		return nil, saveGateOut{}, err
	}
	if err := s.gateExec(ctx, req, in.SessionID, "save", RiskWrite); err != nil {
		return nil, saveGateOut{}, err
	}
	// Vendor save only works from the user view (<FZ-FW>), never from a
	// configuration view ([FZ-FW] / [FZ-FW-GigabitEthernet0/0/1]) — sending
	// save there gets "Error: Unrecognized command". The shared view
	// aligner (view.go) steps back to the user view first. saveWithPrompt-
	// Answer then drives the WHOLE multi-prompt dialog (Y/N → file name →
	// overwrite Y/N on H3C; single Y/N on Huawei/Cisco), answering every
	// prompt inline. The audit and the tool result only say ok when the
	// flow verified: device back at its prompt AND a recognized success
	// marker in the output (the discipline: 保存必须看到成功回显).
	out := saveGateOut{ChangeID: in.ChangeID}
	stdout, answered, err := s.saveWithPromptAnswer(ctx, in.SessionID, "save")
	out.Stdout = stdout
	out.Answered = answered
	if err != nil {
		s.opsAppend("timdft_save_gate", "save", "incomplete")
		return nil, out, err
	}
	s.opsAppend("timdft_save_gate", "save", "ok")
	s.markSaved(in.ChangeID)
	return nil, out, nil
}

// toolTimdftChangeCancel implements timdft_change_cancel: the explicit way out
// of an abandoned dry_run (F42) and of a failed script that must not block a
// later direct save (F43).
func (s *Server) toolTimdftChangeCancel(ctx context.Context, req *mcp.CallToolRequest, in changeCancelIn) (*mcp.CallToolResult, changeCancelOut, error) {
	if strings.TrimSpace(in.ChangeID) == "" {
		return nil, changeCancelOut{}, fmt.Errorf("change_id is required")
	}
	change, err := s.cancelChange(strings.TrimSpace(in.ChangeID), strings.TrimSpace(in.SessionID))
	if err != nil {
		return nil, changeCancelOut{}, err
	}
	s.opsAppend("timdft_change_cancel", change.ID+" -> cancelled", "ok")
	return nil, changeCancelOut{ChangeID: change.ID, State: change.State, DeviceKey: change.DeviceKey}, nil
}

// lastPromptLine returns the last non-empty screen line of a capture — the
// vendor prompt the terminal is sitting at (user view <FZ-FW> or a config
// view [FZ-FW-...]).
func lastPromptLine(txt string) string {
	lines := strings.Split(strings.TrimRight(txt, "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			return l
		}
	}
	return ""
}

// opsAppend writes one row to the daily operation log (never fails the call).
func (s *Server) opsAppend(tool, summary, result string) {
	dir := s.opsDir()
	if dir == "" {
		return
	}
	discipline.NewOpsLog(dir).Append(tool, summary, result)
}
