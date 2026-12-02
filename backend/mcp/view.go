package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/junzhoublog/timdft/backend/discipline"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ── View handling (TIMDFT) ───────────────────────────────────────────
//
// Vendor CLIs reject commands typed in the wrong view ("Error: Unrecognized
// command" when save is sent from an interface view, or when a user-view
// command such as screen-length is sent from a configuration view). The
// exec channel is PROBE FIRST, CLIMB ON REJECTION:
//
//   - The command is typed exactly as given; the echo is the receipt and
//     the caller always sees the full byte stream (a retry's preamble
//     echo is prepended to the returned output too).
//   - Only a vendor error marker in the output triggers one climb and
//     retry: user view → "system-view", system view → "return", deep view
//     → "return" then "system-view" — configuration commands land where
//     they belong, while user-view commands (screen-length / dir / boot /
//     startup …) run clean with no preamble at all.
//   - No command dictionary: the previous six-word "user-view command"
//     whitelist classified everything else as a configuration command and
//     dragged user-view commands into the system view, where they always
//     failed (MSR1000 console, 2026-12-02: screen-length disable failed
//     three times in a row through exec, succeeded first try through
//     send_key).
//   - Three commands are pre-aligned instead of probed (save / reboot /
//     reload): they ask an interactive Y/N question wherever they run, so
//     a probe would hang the 30s job on the prompt rather than fail fast;
//     their confirmation is answered inline the moment it appears.
//   - quit / return are typed literally — quit exits ONE level. The
//     previous code silently replaced quit with return (the "alignment-
//     only" shortcut), collapsing a one-level exit into a jump to the
//     user view, so multi-level interface/policy view choreography could
//     not be driven through exec at all.

// viewState is the coarse view a vendor prompt implies.
type viewState int

const (
	viewUnknown viewState = iota
	viewUser              // <FZ-FW>
	viewSystem            // [FZ-FW] — the system view itself
	viewDeep              // any deeper nested view: [FZ-FW-policy-rule-x],
	// [FZ-FW-GigabitEthernet0/0/1], [FZ-FW-Vlanif10] …
)

// parseView infers the view from a prompt line, using the device's known
// hostname to tell the system view ([FZ-FW]) apart from deeper nested views
// ([FZ-FW-policy-rule-x], [FZ-FW-GigabitEthernet0/0/1]). deviceName may be
// empty (unknown), which degrades every [ view to viewSystem — the caller
// then trusts the script ordering (the echo check still catches errors).
func parseView(prompt, deviceName string) (viewState, string) {
	p := strings.TrimSpace(prompt)
	if p == "" {
		return viewUnknown, ""
	}
	switch {
	case strings.HasPrefix(p, "<") && strings.HasSuffix(p, ">"):
		return viewUser, strings.TrimSuffix(strings.TrimPrefix(p, "<"), ">")
	case strings.HasPrefix(p, "["):
		inner := strings.TrimSuffix(strings.TrimPrefix(p, "["), "]")
		inner = strings.TrimPrefix(inner, "~")
		if deviceName != "" && inner == deviceName {
			return viewSystem, inner
		}
		// Hostnames can contain dashes ("FZ-FW"), so a dash alone does not
		// mean a nested view; with no known device name every [ view counts
		// as the system view (previous behavior). With the device name,
		// anything longer than [DeviceName] is a deeper view.
		if deviceName == "" {
			return viewSystem, inner
		}
		if len(inner) > len(deviceName) {
			return viewDeep, inner
		}
		return viewSystem, inner
	default:
		if i := strings.IndexAny(p, "#>"); i > 0 {
			name := strings.TrimSpace(p[:i])
			if j := strings.Index(name, "("); j > 0 {
				name = name[:j] // "R1(config)#" → R1
			}
			return viewUser, name
		}
	}
	return viewUnknown, ""
}

// commandHead returns cmd's first token, lowercased.
func commandHead(cmd string) string {
	head := cmd
	if i := strings.IndexByte(head, ' '); i >= 0 {
		head = head[:i]
	}
	return strings.ToLower(head)
}

// userViewPreamble returns the preamble that steps the session back to the
// user view ("return" from a configuration view, "" when already there).
// Used only by the interactive Y/N commands (save / reboot / reload), which
// must be pre-aligned because probing one of them hangs the job on its
// confirmation prompt instead of failing fast.
func (s *Server) userViewPreamble(sessionID string) string {
	state, _ := parseView(s.capturePrompt(sessionID), s.deviceName(sessionID))
	if state == viewSystem || state == viewDeep {
		return "return"
	}
	return ""
}

// capturePrompt returns the vendor prompt line the terminal sits at.
func (s *Server) capturePrompt(sessionID string) string {
	if s.env.Capture == nil {
		return ""
	}
	txt, err := s.env.Capture(sessionID, 5)
	if err != nil {
		return ""
	}
	return lastPromptLine(txt)
}

// runForeground sends one command through the job engine and collects its
// output (used by the alignment helpers).
func (s *Server) runForeground(ctx context.Context, sessionID, cmd string, timeoutMs int) (string, error) {
	jobID, err := s.env.Foreground.StartForeground(sessionID, cmd, timeoutMs)
	if err != nil {
		return "", err
	}
	stdout, _, _, state, _ := s.pollForeground(ctx, jobID, timeoutMs+5000)
	if state != StateExited {
		return string(stdout), fmt.Errorf("command did not complete (state=%s)", state)
	}
	return string(stdout), nil
}

// tryAfter sends the preamble, then cmd, and returns the preamble's echo
// followed by cmd's output — the caller must see every byte the device
// emitted (the echo is the receipt). Discarding the preamble echo is what
// made the exec output disagree with the actual terminal screen.
func (s *Server) tryAfter(ctx context.Context, sessionID, preamble, cmd string) (string, error) {
	pre := s.sendPreamble(ctx, sessionID, preamble)
	out, err := s.runForeground(ctx, sessionID, cmd, 30000)
	if pre != "" {
		out = pre + out
	}
	return out, err
}

// execNetdevCommand sends cmd on a network-device session — probe first,
// climb on rejection, no command dictionary:
//   - save / reboot / reload prompt an interactive Y/N: pre-aligned to the
//     user view and confirmed inline the moment the prompt appears
//     (saveWithPromptAnswer) — a probe would hang on the Y/N prompt.
//   - quit / return are typed literally from every view (quit steps ONE
//     level up, return exits every level). No substitution, no hidden
//     preamble: the caller's command is the command on the wire.
//   - everything else is typed as-is from wherever the session sits. Only
//     a vendor error marker in the output triggers one climb and retry:
//     from the user view retry after "system-view" (configuration commands
//     land where they belong; user-view commands run clean and are never
//     dragged into the system view), from the system view retry after
//     "return", from a deep view climb "return" then "system-view" —
//     interface/security-policy style commands land one level up; two
//     misses report the failure honestly.
//   - undeterminable view (Password:, ---- More ----, mid-output): the
//     probe result is reported honestly and nothing else is typed — a
//     "return" or "system-view" sent at an unidentified prompt is taken
//     as input (a password attempt), not as navigation.
func (s *Server) execNetdevCommand(ctx context.Context, req *mcp.CallToolRequest, sessionID, cmd string) (string, error) {
	// Danger gate first: reboot / reset saved-configuration need explicit
	// approval no matter which view they are sent from.
	if risk := classifyNetdevCommand(cmd); risk != RiskRead {
		if err := s.gateExec(ctx, req, sessionID, cmd, risk); err != nil {
			return "", err
		}
	}

	switch head := commandHead(cmd); {
	case head == "save" || head == "reboot" || head == "reload":
		// Interactive Y/N flow: pre-align to the user view and answer the
		// confirmation inline the moment it appears.
		out, _ := s.saveWithPromptAnswer(ctx, sessionID, cmd)
		return out, nil
	case head == "quit" || head == "return":
		// Literal navigation — the echo is the receipt.
		return s.runForeground(ctx, sessionID, cmd, 30000)
	}

	state, _ := parseView(s.capturePrompt(sessionID), s.deviceName(sessionID))

	// Everything else: probe as typed; retry from one view over only when
	// the device rejects the probe. Write/danger commands are NEVER retried
	// automatically: a false-positive vendor-error match on their output
	// would re-send a state-changing command twice (e.g. an undo).
	risk := classifyNetdevCommand(cmd)
	stdout, err := s.runForeground(ctx, sessionID, cmd, 30000)
	if err != nil {
		return stdout, err
	}
	if !discipline.LooksLikeVendorError(stdout) {
		return stdout, nil
	}
	if risk != RiskRead {
		return stdout, fmt.Errorf("command %q rejected (write-level, not auto-retried to avoid double execution); align the view manually or use timdft_script", cmd)
	}
	switch state {
	case viewUser:
		if out, err := s.tryAfter(ctx, sessionID, "system-view", cmd); err == nil &&
			!discipline.LooksLikeVendorError(out) {
			return out, nil
		}
		return stdout, fmt.Errorf("command %q rejected at the user view and again after retrying from the system view", cmd)
	case viewSystem:
		if out, err := s.tryAfter(ctx, sessionID, "return", cmd); err == nil &&
			!discipline.LooksLikeVendorError(out) {
			return out, nil
		}
		return stdout, fmt.Errorf("command %q rejected in the system view and again after retrying from the user view", cmd)
	case viewDeep:
		if out, err := s.tryAfter(ctx, sessionID, "return", cmd); err == nil &&
			!discipline.LooksLikeVendorError(out) {
			return out, nil
		}
		if out, err := s.tryAfter(ctx, sessionID, "system-view", cmd); err == nil &&
			!discipline.LooksLikeVendorError(out) {
			return out, nil
		}
		return stdout, fmt.Errorf("command %q not valid from any view", cmd)
	default: // viewUnknown: report the probe honestly, never navigate blind
		return stdout, fmt.Errorf("command %q rejected while the view is undeterminable; not retried blind", cmd)
	}
}

// yNPromptDetected reports whether a chunk of output carries a device Y/N
// confirmation prompt (Huawei save: "Are you sure to continue?[Y/N]").
func yNPromptDetected(chunk string) bool {
	low := strings.ToLower(chunk)
	for _, m := range []string{"y/n", "yes/no", "continue?", "confirm?",
		"sure to continue", "are you sure"} {
		if strings.Contains(low, m) {
			return true
		}
	}
	return false
}

// saveWithPromptAnswer sends cmd (save / reboot / reload — commands whose
// devices confirm with a Y/N prompt) pre-aligned to the user view, and
// answers the prompt the MOMENT it appears in the output stream — the poll
// loop checks every chunk, so the answer lands in milliseconds instead of
// after the job "completes" (which lost the race against the device's own
// timeout, defaulting the save to N). The user-view preamble's echo is
// prepended to the returned output: the caller sees every byte the device
// emitted (the echo is the receipt). Returns the collected output and
// whether the prompt was auto-confirmed.
func (s *Server) saveWithPromptAnswer(ctx context.Context, sessionID, cmd string) (string, bool) {
	preamble := s.sendPreamble(ctx, sessionID, s.userViewPreamble(sessionID))
	if s.env.Foreground == nil {
		return preamble, false
	}
	jobID, err := s.env.Foreground.StartForeground(sessionID, cmd, 30000)
	if err != nil {
		return "", false
	}
	offset := 0
	answered := false
	deadline := time.Now().Add(35 * time.Second)
	for {
		stdout, _, _, state, err := s.env.Foreground.PollForeground(jobID, offset, DefaultMaxOutput)
		if err != nil || state == StateExited || state == StateError ||
			state == StateSessionClosed {
			return preamble + string(stdout), answered
		}
		if !answered && s.env.SendKey != nil && yNPromptDetected(string(stdout)) {
			if err := s.env.SendKey(sessionID, "y", "", true); err == nil {
				answered = true
			}
		}
		offset += len(stdout)
		if time.Now().After(deadline) {
			return preamble + string(stdout), answered
		}
		select {
		case <-ctx.Done():
			return preamble + string(stdout), answered
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// sendPreamble sends the alignment command(s) and waits for them to settle,
// returning the collected output (best-effort; "" on any failure).
func (s *Server) sendPreamble(ctx context.Context, sessionID, preamble string) string {
	if preamble == "" || s.env.Foreground == nil {
		return ""
	}
	jobID, err := s.env.Foreground.StartForeground(sessionID, preamble, 10000)
	if err != nil {
		return ""
	}
	stdout, _, _, _, _ := s.pollForeground(ctx, jobID, 12000)
	return string(stdout)
}
