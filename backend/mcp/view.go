package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/junzhoublog/timdft/backend/discipline"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ── View alignment (TIMDFT) ───────────────────────────────────────────
//
// Vendor CLIs reject commands typed in the wrong view ("Error: Unrecognized
// command" when save is sent from an interface view, or the command simply
// does nothing when interface X is sent from the user view). Before sending
// a script line or a single command, align the terminal's actual view with
// what the command expects: capture the prompt, infer the view, and send a
// preamble (return / system-view / both) when they disagree.
//
// Strategy (dynamic, not a brittle command dictionary):
//   - User-view-only commands (save / return / quit / reboot …) sent from
//     any configuration view → preamble "return"
//   - EVERYTHING ELSE is assumed to be a system-view (or deeper) command:
//     from the user view → preamble "system-view"; from a deep view →
//     preamble "return\nsystem-view"; already in the system view → none.
//     This covers every vendor container (security-policy, aaa, interface,
//     vlan, …) without maintaining a dictionary that always misses some.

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

// userViewCommands only work from the user view (save, return, quit,
// reboot …). Everything else defaults to the system view — no dictionary to
// keep in sync with every vendor release.
var userViewCommands = map[string]bool{
	"save": true, "return": true, "quit": true, "startup": true,
	"reboot": true, "reload": true,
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

// alignBeforeExec reconciles the terminal's actual view with what cmd
// expects and returns an optional preamble to send first ("" when the
// views already agree or cannot be determined). The preamble may carry
// several lines ("return\nsystem-view") — the job engine types them
// sequentially.
//
// Rules:
//   - user-view-only commands (save/return/quit/reboot) sent from any
//     configuration view (system or deeper) → preamble "return"
//   - every other command (assumed system-view or deeper) from the
//     user view → preamble "system-view"; from a deep view → "return\nsystem-view"
//   - everything already in the right place → no preamble
//   - anything undeterminable → no preamble (send the command as-is; the
//     echo check still catches a wrong-view error)
func (s *Server) alignBeforeExec(sessionID, cmd string) string {
	prompt := s.capturePrompt(sessionID)
	state, _ := parseView(prompt, s.deviceName(sessionID))
	if state == viewUnknown {
		return ""
	}
	head := cmd
	if i := strings.IndexByte(head, ' '); i >= 0 {
		head = head[:i]
	}
	if userViewCommands[strings.ToLower(head)] {
		if state == viewSystem || state == viewDeep {
			return "return"
		}
		return ""
	}
	switch state {
	case viewUser:
		return "system-view"
	case viewDeep:
		return "return\nsystem-view"
	}
	return ""
}

// isAlignmentOnly reports commands whose alignment preamble IS the action
// (quit / return): once "return" has stepped back to the user view, sending
// quit again at the user view is at best redundant and on some devices
// disconnects the console — the caller sends the preamble and stops.
func isAlignmentOnly(cmd string) bool {
	head := cmd
	if i := strings.IndexByte(head, ' '); i >= 0 {
		head = head[:i]
	}
	return strings.EqualFold(head, "quit") || strings.EqualFold(head, "return")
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

// tryAfter sends preamble then cmd, returning cmd's output.
func (s *Server) tryAfter(ctx context.Context, sessionID, preamble, cmd string) (string, error) {
	s.sendPreamble(ctx, sessionID, preamble)
	return s.runForeground(ctx, sessionID, cmd, 30000)
}

// execNetdevCommand sends cmd on a network-device session with full view
// alignment — no command dictionary to fall out of sync with vendor
// releases:
//   - user-view-only commands (save/return/quit/reboot) from a config view
//     → "return" first (quit/return themselves are alignment-only: the
//     preamble IS the action, never re-sent at the user view)
//   - anything else from the user view → "system-view" first (configuration
//     commands never work at the user view)
//   - system or deep view → send as-is (probe): container-internal commands
//     (rule, action, source-zone …) belong exactly here; on a vendor error
//     from a DEEP view climb the ladder: "return" → retry, then
//     "system-view" → retry — interface/security-policy style commands land
//     one level up; two misses report the failure honestly.
func (s *Server) execNetdevCommand(ctx context.Context, req *mcp.CallToolRequest, sessionID, cmd string) (string, error) {
	// Danger gate first: reboot / reset saved-configuration need explicit
	// approval no matter which view they are sent from.
	if risk := classifyNetdevCommand(cmd); risk != RiskRead {
		if err := s.gateExec(ctx, req, sessionID, cmd, risk); err != nil {
			return "", err
		}
	}
	head := cmd
	if i := strings.IndexByte(head, ' '); i >= 0 {
		head = head[:i]
	}
	head = strings.ToLower(head)
	state, _ := parseView(s.capturePrompt(sessionID), s.deviceName(sessionID))

	if userViewCommands[head] {
		switch state {
		case viewSystem, viewDeep:
			if isAlignmentOnly(cmd) {
				return s.sendPreamble(ctx, sessionID, "return"), nil
			}
			// save / reboot ask a Y/N question: answer it inline the moment it
			// appears (saveWithPromptAnswer), not after the command completes.
			if head == "save" || head == "reboot" {
				out, _ := s.saveWithPromptAnswer(ctx, sessionID, cmd)
				return out, nil
			}
			s.sendPreamble(ctx, sessionID, "return")
			return s.runForeground(ctx, sessionID, cmd, 30000)
		default:
			if head == "save" || head == "reboot" {
				out, _ := s.saveWithPromptAnswer(ctx, sessionID, cmd)
				return out, nil
			}
			return s.runForeground(ctx, sessionID, cmd, 30000)
		}
	}
	switch state {
	case viewUser:
		s.sendPreamble(ctx, sessionID, "system-view")
		return s.runForeground(ctx, sessionID, cmd, 30000)
	case viewSystem:
		return s.runForeground(ctx, sessionID, cmd, 30000)
	default: // viewDeep (or unknown): probe as-is, climb on vendor error
		stdout, err := s.runForeground(ctx, sessionID, cmd, 30000)
		if err == nil && !discipline.LooksLikeVendorError(stdout) {
			return stdout, nil
		}
		if out, err := s.tryAfter(ctx, sessionID, "return", cmd); err == nil &&
			!discipline.LooksLikeVendorError(out) {
			return out, nil
		}
		if out, err := s.tryAfter(ctx, sessionID, "system-view", cmd); err == nil &&
			!discipline.LooksLikeVendorError(out) {
			return out, nil
		}
		if err != nil {
			return stdout, err
		}
		return stdout, fmt.Errorf("command %q not valid from any view", cmd)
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

// saveWithPromptAnswer sends cmd (save / reboot — commands whose devices
// confirm with a Y/N prompt) after view alignment, and answers the prompt
// the MOMENT it appears in the output stream — the poll loop checks every
// chunk, so the answer lands in milliseconds instead of after the job
// "completes" (which lost the race against the device's own timeout,
// defaulting the save to N). Returns the collected output and whether the
// prompt was auto-confirmed.
func (s *Server) saveWithPromptAnswer(ctx context.Context, sessionID, cmd string) (string, bool) {
	s.sendPreamble(ctx, sessionID, s.alignBeforeExec(sessionID, cmd))
	if s.env.Foreground == nil {
		return "", false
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
			return string(stdout), answered
		}
		if !answered && s.env.SendKey != nil && yNPromptDetected(string(stdout)) {
			if err := s.env.SendKey(sessionID, "y", "", true); err == nil {
				answered = true
			}
		}
		offset += len(stdout)
		if time.Now().After(deadline) {
			return string(stdout), answered
		}
		select {
		case <-ctx.Done():
			return string(stdout), answered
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
