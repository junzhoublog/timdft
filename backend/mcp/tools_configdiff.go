package mcp

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/junzhoublog/timdft/backend/discipline"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// timdft_config_diff — step 4 of the five-step discipline, made mechanical.
//
// "发了什么不算数，设备里是什么才算数" used to mean a human eyeballing two
// display outputs. That misses the dangerous direction: a rollback deleting a
// line which existed BEFORE the change (field-confirmed 2026-12-04, an
// `undo description` also removed the interface's original description and the
// read-back of the changed section looked clean). This tool compares a baseline
// against the current state and reports every differing line with its block and
// original line number.
//
// Read-only by construction: it never sends a write command and never generates
// a restore script. Restoring is a separate, confirmed five-step change.

// registerConfigDiffTool installs the configuration comparison tool.
func (s *Server) registerConfigDiffTool(srv *mcp.Server) {
	addAuditedTool(s, srv, &mcp.Tool{
		Name: "timdft_config_diff",
		Description: "Compare two network-device configurations and report every differing " +
			"line with its configuration block and original line number. Read-only: sends no " +
			"write command and generates no restore script. Sides are resolved from a live " +
			"session read-back, a backup of the session's device (use_backup=first|latest), " +
			"any .cfg file, or inline text. With only session_id given it compares the " +
			"first-login backup against the live running configuration — i.e. everything that " +
			"changed since first login. With change_id after an executed change, performs the live " +
			"read-back review required before timdft_save_gate. Volatile capture stamps (version banners, 'last " +
			"configuration updated at', 'Current configuration : N bytes') are ignored by " +
			"default and reported. Use after a config change to verify what actually landed, " +
			"and before a rollback to find the original value.",
	}, s.toolTimdftConfigDiff)
}

// ── Inputs / outputs ──────────────────────────────────────────────────

type configDiffIn struct {
	SessionID    string `json:"session_id,omitempty" jsonschema:"session id from list_sessions; used for the live read-back and to locate the device's backups"`
	LeftFile     string `json:"left_file,omitempty" jsonschema:"baseline side: path to a .cfg or any configuration text file"`
	RightFile    string `json:"right_file,omitempty" jsonschema:"current side: path to a .cfg or any configuration text file"`
	LeftText     string `json:"left_text,omitempty" jsonschema:"baseline side: inline configuration text"`
	RightText    string `json:"right_text,omitempty" jsonschema:"current side: inline configuration text"`
	UseBackup    string `json:"use_backup,omitempty" jsonschema:"which backup of the session's device to use as the baseline: first (oldest, default) or latest"`
	ReadCommand  string `json:"read_command,omitempty" jsonschema:"read-only command for the live read-back (default 'display current-configuration'; Cisco/Ruijie use 'show running-config')"`
	Section      string `json:"section,omitempty" jsonschema:"restrict the comparison to one block, e.g. 'interface GigabitEthernet0/0/1'"`
	KeepVolatile *bool  `json:"keep_volatile,omitempty" jsonschema:"keep the normally-ignored capture stamps and version banners (default false)"`
	ChangeID     string `json:"change_id,omitempty" jsonschema:"executed change id; performs the live read-back review required before save_gate"`
}

type configDiffOut struct {
	Left     string                      `json:"left"`
	Right    string                      `json:"right"`
	Diff     discipline.ConfigDiffResult `json:"diff"`
	ChangeID string                      `json:"change_id,omitempty"`
}

// toolTimdftConfigDiff implements timdft_config_diff.
func (s *Server) toolTimdftConfigDiff(ctx context.Context, req *mcp.CallToolRequest, in configDiffIn) (*mcp.CallToolResult, configDiffOut, error) {
	keepVolatile := false
	if in.KeepVolatile != nil {
		keepVolatile = *in.KeepVolatile
	}

	// ── Resolve the current (right) side ──────────────────────────────
	// An explicit right_file / right_text wins; session_id then only serves
	// to locate the device's backups for the baseline side.
	if in.ChangeID != "" && (strings.TrimSpace(in.RightText) != "" || strings.TrimSpace(in.RightFile) != "") {
		return nil, configDiffOut{}, fmt.Errorf("change review requires a live session read-back, not right_file/right_text")
	}
	explicitRight := 0
	if strings.TrimSpace(in.RightText) != "" {
		explicitRight++
	}
	if strings.TrimSpace(in.RightFile) != "" {
		explicitRight++
	}
	if explicitRight > 1 {
		return nil, configDiffOut{}, fmt.Errorf("ambiguous current side: give only one of right_file / right_text")
	}
	if explicitRight == 0 && strings.TrimSpace(in.SessionID) == "" {
		return nil, configDiffOut{}, fmt.Errorf("no current side: give session_id (live read-back), right_file or right_text")
	}

	var rightText, rightLabel string
	switch {
	case strings.TrimSpace(in.RightText) != "":
		rightText, rightLabel = in.RightText, "inline text (right_text)"
	case strings.TrimSpace(in.RightFile) != "":
		t, err := s.readConfigFileAllowed(in.RightFile)
		if err != nil {
			return nil, configDiffOut{}, err
		}
		rightText, rightLabel = t, "file "+in.RightFile
	default:
		t, label, err := s.readLiveConfig(ctx, in.SessionID, in.ReadCommand)
		if err != nil {
			return nil, configDiffOut{}, err
		}
		rightText, rightLabel = t, label
	}

	// ── Resolve the baseline (left) side ──────────────────────────────
	leftSrc := 0
	for _, v := range []string{in.LeftText, in.LeftFile, in.UseBackup} {
		if strings.TrimSpace(v) != "" {
			leftSrc++
		}
	}
	if leftSrc > 1 {
		return nil, configDiffOut{}, fmt.Errorf("ambiguous baseline side: give only one of left_file / left_text / use_backup")
	}

	var leftText, leftLabel string
	switch {
	case strings.TrimSpace(in.LeftText) != "":
		leftText, leftLabel = in.LeftText, "inline text (left_text)"
	case strings.TrimSpace(in.LeftFile) != "":
		t, err := s.readConfigFileAllowed(in.LeftFile)
		if err != nil {
			return nil, configDiffOut{}, err
		}
		leftText, leftLabel = t, "file "+in.LeftFile
	default:
		// No explicit baseline: fall back to a backup of this device. This
		// is the common call — timdft_config_diff(session_id=...) answers
		// "what changed since first login".
		if strings.TrimSpace(in.SessionID) == "" {
			return nil, configDiffOut{}, fmt.Errorf("no baseline side: give left_file, left_text, use_backup, or session_id so a backup can be located")
		}
		which := strings.ToLower(strings.TrimSpace(in.UseBackup))
		if which == "" {
			which = "first"
		}
		if which != "first" && which != "latest" {
			return nil, configDiffOut{}, fmt.Errorf("use_backup must be 'first' or 'latest', got %q", in.UseBackup)
		}
		t, label, err := s.readDeviceBackup(in.SessionID, which)
		if err != nil {
			return nil, configDiffOut{}, err
		}
		leftText, leftLabel = t, label
	}

	res, err := discipline.ConfigDiff(leftText, rightText, discipline.DiffOptions{
		KeepVolatile: keepVolatile,
		Section:      in.Section,
		// Drop the device's echo of the read command on both sides. It is
		// normally prompt-prefixed and already stripped, but the first call
		// after connecting has no prompt seed and the echo arrives bare.
		CommandEcho: readCommandOrDefault(in.ReadCommand),
	})
	if err != nil {
		// A section filter that matched nothing is a caller mistake worth
		// explaining: show what blocks actually exist.
		if strings.TrimSpace(in.Section) != "" {
			return nil, configDiffOut{}, fmt.Errorf("%w; available blocks include: %s",
				err, strings.Join(headOf(discipline.SectionHeaders(rightText), 8), " | "))
		}
		return nil, configDiffOut{}, err
	}

	out := configDiffOut{Left: leftLabel, Right: rightLabel, Diff: res, ChangeID: in.ChangeID}
	if in.ChangeID != "" {
		if err := s.markDiffReviewed(in.ChangeID, in.SessionID); err != nil {
			return nil, configDiffOut{}, err
		}
	}
	s.opsAppend("timdft_config_diff",
		fmt.Sprintf("%s vs %s -> %s", leftLabel, rightLabel, res.Summary), "ok")
	return nil, out, nil
}

// readConfigFile reads a configuration text file, refusing directories and
// empty files (an empty side would otherwise compare "identical" to nothing).
func readConfigFile(path string) (string, error) {
	p := strings.TrimSpace(path)
	info, err := os.Stat(p)
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %w", p, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("%s is a directory, not a configuration file", p)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %w", p, err)
	}
	if strings.TrimSpace(string(b)) == "" {
		return "", fmt.Errorf("%s is empty", p)
	}
	return string(b), nil
}

// readDeviceBackup loads one of the device's stored backups. List returns
// newest first, so "first" (the first-login baseline) is the last entry.
func (s *Server) readDeviceBackup(sessionID, which string) (string, string, error) {
	device := s.deviceName(sessionID)
	if device == "" {
		return "", "", fmt.Errorf("cannot determine device name for session %s", sessionID)
	}
	dir := s.backupsDir()
	if dir == "" {
		return "", "", fmt.Errorf("backup directory not configured")
	}
	list := discipline.NewBackupStore(dir).List(device)
	if len(list) == 0 {
		return "", "", fmt.Errorf("no backup found for device %s; run timdft_backup first", device)
	}
	e := list[len(list)-1]
	if which == "latest" {
		e = list[0]
	}
	t, err := readConfigFile(e.Path)
	if err != nil {
		return "", "", err
	}
	kind := "first-login backup"
	if which == "latest" {
		kind = "latest backup"
	}
	return t, fmt.Sprintf("%s %s (%s, %d bytes)", kind, e.Name, e.ModTime, e.Size), nil
}

// readCommandOrDefault resolves the live read-back command, so the tool layer
// and readLiveConfig agree on what was actually issued (and therefore on what
// echo to strip).
func readCommandOrDefault(s string) string {
	if c := strings.TrimSpace(s); c != "" {
		return c
	}
	return "display current-configuration"
}

// readLiveConfig collects the running configuration through the same job
// engine the backup uses, so pagination is handled natively. The command must
// grade read-only: this tool never sends a write.
func (s *Server) readLiveConfig(ctx context.Context, sessionID, readCommand string) (string, string, error) {
	if strings.TrimSpace(sessionID) == "" {
		return "", "", fmt.Errorf("session_id is required for a live read-back")
	}
	cmd := readCommandOrDefault(readCommand)
	// Family-aware: on a Cisco/Ruijie CLI "sh run" is a read command, but the
	// conservative classifier reads "sh" as a shutdown abbreviation and would
	// reject a legitimate read_command.
	if discipline.ClassifyNetdevCommandFamily(cmd, isCiscoStylePrompt(s.capturePrompt(sessionID))) != discipline.RiskRead {
		return "", "", fmt.Errorf("read_command must be read-only, %q is not", cmd)
	}
	if !s.netdevSession(sessionID) {
		return "", "", fmt.Errorf("session %s is a shell, not a network-device console", sessionID)
	}
	jobID, err := s.env.Foreground.StartForeground(sessionID, cmd, 60000)
	if err != nil {
		return "", "", err
	}
	stdout, _, _, state, _ := s.pollForeground(ctx, jobID, 90000)
	if state != StateExited {
		return "", "", fmt.Errorf("read-back did not complete (state=%s); a partial capture must not be compared", state)
	}
	if dropped := s.captureDropped(jobID); dropped > 0 {
		return "", "", fmt.Errorf("read-back incomplete: %d bytes discarded at the buffer cap; a truncated configuration can look identical to the baseline, so it must not be compared", dropped)
	}
	text := string(stdout)
	if strings.TrimSpace(text) == "" {
		return "", "", fmt.Errorf("read-back returned no output; check the session with uniterm_capture before comparing")
	}
	return text, fmt.Sprintf("live %s (%s)", cmd, sessionID), nil
}

// headOf returns at most n items, for readable error messages.
func headOf(xs []string, n int) []string {
	if len(xs) <= n {
		return xs
	}
	return xs[:n]
}
