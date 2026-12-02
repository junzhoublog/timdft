package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/junzhoublog/timdft/backend/discipline"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerDisciplineTools installs the TIMDFT installation & maintenance
// tool group: script execution with dry-run plans, first-login backups,
// per-day operation logs and the save gate.
func (s *Server) registerDisciplineTools(srv *mcp.Server) {
	mcp.AddTool(srv, &mcp.Tool{
		Name: "timdft_script",
		Description: "Execute a NetCfg-style command script on a network-device session " +
			"(serial/telnet/SSH-to-vendor). dry_run (default true) only parses the script and " +
			"returns the execution plan (line numbers, commands, risk grades, danger flags, save " +
			"lines pulled out). With dry_run=false each command is sent line by line, its echo " +
			"checked for vendor errors (stop on first error), and confirmation lines ('y') are " +
			"sent verbatim. Save lines are never executed here — run them through timdft_save_gate.",
	}, s.toolTimdftScript)

	mcp.AddTool(srv, &mcp.Tool{
		Name: "timdft_backup",
		Description: "Back up the device's running configuration (display current-configuration) " +
			"to the backups directory and return the file path. On serial/telnet sessions the " +
			"first command execution also auto-backs-up when no backup exists yet.",
	}, s.toolTimdftBackup)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "timdft_audit",
		Description: "Read the tail of today's TIMDFT operation log (operations-YYYYMMDD.log).",
	}, s.toolTimdftAudit)

	mcp.AddTool(srv, &mcp.Tool{
		Name: "timdft_save_gate",
		Description: "Send the save command on its own — never inside a script. " +
			"Automatically detects the current view: if the terminal sits in a " +
			"configuration view ([FZ-FW] / [FZ-FW-GigabitEthernet0/0/1]) it sends " +
			"return first, then save from the user view (<FZ-FW>). Any y/n prompt " +
			"the device raises is answered with 'y'. Use after display verification " +
			"of the configuration change.",
	}, s.toolTimdftSaveGate)
}

// ── Inputs / outputs ──────────────────────────────────────────────────

type scriptIn struct {
	SessionID string `json:"session_id" jsonschema:"session id from list_sessions"`
	Script    string `json:"script" jsonschema:"NetCfg-style script: # and ! lines are comments, blank lines skipped, lone y = confirmation line, save lines are pulled out"`
	DryRun    *bool  `json:"dry_run,omitempty" jsonschema:"parse only and return the plan (default true)"`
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
	Plan        scriptPlanOut `json:"plan,omitempty"`
	Executed    []lineResult  `json:"executed,omitempty"`
	Failed      *lineResult   `json:"failed,omitempty"`
	Remaining   []string      `json:"remaining,omitempty"`
	Saves       []string      `json:"saves,omitempty"`        // save lines awaiting the gate
	SavedBackup string        `json:"saved_backup,omitempty"` // first-login auto-backup path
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
}

type saveGateOut struct {
	Stdout      string `json:"stdout"`
	Answered    bool   `json:"answered"`               // whether a y/n prompt was auto-confirmed
	SteppedBack bool   `json:"stepped_back,omitempty"` // return was sent first (config view detected)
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

// deviceName resolves the device's name from the session (nil-safe).
func (s *Server) deviceName(sessionID string) string {
	if s.env.DeviceName != nil {
		return s.env.DeviceName(sessionID)
	}
	return ""
}

// netdevSession reports whether the session is a network-device CLI console
// (no shell detected).
func (s *Server) netdevSession(sessionID string) bool {
	return s.env.SessionShell != nil && s.env.SessionShell(sessionID) == ""
}

// autoBackupIfFirst serializes a first-login configuration backup before the
// user's command runs: serial/telnet sessions with no backup yet collect
// display current-configuration through the same job engine.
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
	jobID, err := s.env.Foreground.StartForeground(sessionID, "display current-configuration", 60000)
	if err != nil {
		return "", false, nil
	}
	stdout, _, _, state, _ := s.pollForeground(ctx, jobID, 90000)
	if state != StateExited {
		return "", false, nil
	}
	path, err := store.Save(device, string(stdout))
	if err != nil {
		return "", false, err
	}
	return path, true, nil
}

// pollForeground waits for a foreground job to finish, polling the registry.
func (s *Server) pollForeground(ctx context.Context, jobID string, timeoutMs int) ([]byte, []byte, int, string, error) {
	deadline := time.Now().Add(time.Duration(timeoutMs) * time.Millisecond)
	for {
		stdout, stderr, code, state, err := s.env.Foreground.PollForeground(jobID, 0, DefaultMaxOutput)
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
// Confirmation lines ('y') are sent verbatim without grading.
func (s *Server) execOneLine(ctx context.Context, req *mcp.CallToolRequest, sessionID string, line discipline.ScriptLine) (string, error) {
	if line.Kind == discipline.KindCommand {
		risk := classifyNetdevCommand(line.Command)
		if risk != RiskRead {
			if err := s.gateExec(ctx, req, sessionID, line.Command, risk); err != nil {
				return "", err
			}
		}
	}
	jobID, err := s.env.Foreground.StartForeground(sessionID, line.Command, 30000)
	if err != nil {
		return "", err
	}
	stdout, _, _, state, _ := s.pollForeground(ctx, jobID, 35000)
	if state != StateExited {
		return "", fmt.Errorf("command did not complete (state=%s)", state)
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
		return nil, scriptOut{Plan: plan}, nil
	}

	execOut := scriptOut{Saves: []string{}}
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
	jobID, err := s.env.Foreground.StartForeground(in.SessionID, "display current-configuration", 60000)
	if err != nil {
		return nil, backupOut{}, err
	}
	stdout, _, _, state, _ := s.pollForeground(ctx, jobID, 90000)
	if state != StateExited {
		return nil, backupOut{}, fmt.Errorf("collection did not complete (state=%s)", state)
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
	s.opsAppend("timdft_audit", fmt.Sprintf("last %d lines", n), "ok")
	return nil, auditOut{Log: log}, nil
}

// toolTimdftSaveGate implements timdft_save_gate.
func (s *Server) toolTimdftSaveGate(ctx context.Context, req *mcp.CallToolRequest, in saveGateIn) (*mcp.CallToolResult, saveGateOut, error) {
	if strings.TrimSpace(in.SessionID) == "" {
		return nil, saveGateOut{}, fmt.Errorf("session_id is required")
	}
	if err := s.gateExec(ctx, req, in.SessionID, "save", RiskWrite); err != nil {
		return nil, saveGateOut{}, err
	}
	// Vendor save only works from the user view (<FZ-FW>), never from a
	// configuration view ([FZ-FW] / [FZ-FW-GigabitEthernet0/0/1]) — sending
	// save there gets "Error: Unrecognized command". Detect the prompt and
	// step back to the user view first.
	out := saveGateOut{}
	if s.env.Capture != nil {
		if txt, err := s.env.Capture(in.SessionID, 5); err == nil {
			if line := lastPromptLine(txt); strings.HasPrefix(line, "[") {
				if jobID, err := s.env.Foreground.StartForeground(in.SessionID, "return", 10000); err == nil {
					s.pollForeground(ctx, jobID, 12000) // best-effort; errors ignored
					out.SteppedBack = true
				}
			}
		}
	}
	jobID, err := s.env.Foreground.StartForeground(in.SessionID, "save", 30000)
	if err != nil {
		return nil, out, err
	}
	stdout, _, _, state, _ := s.pollForeground(ctx, jobID, 35000)
	out.Stdout = string(stdout)
	if state != StateExited {
		return nil, out, fmt.Errorf("save did not complete (state=%s)", state)
	}
	// Huawei/H3C save asks "The current configuration will be saved to the
	// device. Continue? (y/n)" — answer it when the prompt appears.
	low := strings.ToLower(string(stdout))
	if strings.Contains(low, "y/n") || strings.Contains(low, "yes/no") ||
		strings.Contains(low, "continue?") || strings.Contains(low, "confirm?") {
		if s.env.SendKey != nil {
			if err := s.env.SendKey(in.SessionID, "y", "", true); err == nil {
				out.Answered = true
				out.Stdout += "\n[auto-confirmed y]"
			}
		}
	}
	s.opsAppend("timdft_save_gate", "save", "ok")
	return nil, out, nil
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
