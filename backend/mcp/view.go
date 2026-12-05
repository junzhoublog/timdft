package mcp

import (
	"bytes"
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
//     retry, and ONLY for read-level commands: user view → "system-view",
//     system view → "return", deep view → "return" then "system-view" —
//     read queries land where they belong, while user-view commands
//     (screen-length / dir / boot / startup …) run clean with no preamble
//     at all. Write/danger commands are never retried (a false-positive
//     error match would re-send a state-changing command twice), so a
//     configuration script must carry its own view navigation — first
//     line "system-view", deeper levels via quit/return.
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
		// Huawei two-phase commit prefixes the system prompt with "~"
		// (committed) or "*" (changed, uncommitted). Both are the system view,
		// not a nested one — leaving "*" in made [*Device] look deeper than
		// [Device] and misclassified the view.
		inner = strings.TrimLeft(inner, "~*")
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
				// Cisco/Ruijie/ZTE: "R1(config)#" is global configuration (the
				// system view equivalent), "R1(config-if)#" is deeper. Returning
				// viewUser for both sent the climb into the wrong direction.
				mode := strings.TrimSuffix(name[j:], ")")
				mode = strings.TrimPrefix(mode, "(")
				name = name[:j]
				if mode == "config" {
					return viewSystem, name
				}
				return viewDeep, name
			}
			return viewUser, name
		}
	}
	return viewUnknown, ""
}

// navCommands returns the navigation vocabulary of the vendor implied by the
// prompt style. Huawei/H3C use <Name>/[Name] with system-view/return;
// Cisco/Ruijie/ZTE use Name#/Name(config)# with configure terminal/end.
// Sending Huawei's vocabulary to a Cisco-style prompt always failed, so the
// climb never recovered a rejected command on those devices.
func navCommands(prompt string) (enterConfig, exitToUser string) {
	p := strings.TrimSpace(prompt)
	if strings.HasPrefix(p, "<") || strings.HasPrefix(p, "[") {
		return "system-view", "return"
	}
	return "configure terminal", "end"
}

// commandHead returns cmd's first token, lowercased. Leading whitespace and
// tabs are stripped: a padded "  save" or a tab-separated "save\tflash:/x.cfg"
// otherwise produced an empty or glued head, so save/reboot/reload missed the
// pre-aligned interactive path and hung the job on their Y/N prompt.
func commandHead(cmd string) string {
	fields := strings.Fields(cmd)
	if len(fields) == 0 {
		return ""
	}
	return strings.ToLower(fields[0])
}

// userViewPreamble returns the preamble that steps the session back to the
// user view ("return" from a configuration view, "" when already there).
// Used only by the interactive Y/N commands (save / reboot / reload), which
// must be pre-aligned because probing one of them hangs the job on its
// confirmation prompt instead of failing fast.
func (s *Server) userViewPreamble(sessionID string) string {
	prompt := s.capturePrompt(sessionID)
	state, _ := parseView(prompt, s.deviceName(sessionID))
	if state == viewSystem || state == viewDeep {
		_, exitToUser := navCommands(prompt)
		return exitToUser
	}
	return ""
}

// capturePrompt returns the vendor prompt line the terminal sits at — or ""
// when the last screen line is NOT a vendor prompt (mid-output text like
// "Description: GE0/0/3 --> PC" must not be parsed as a prompt; the caller
// then treats the view as undeterminable and navigates nowhere).
func (s *Server) capturePrompt(sessionID string) string {
	if s.env.Capture == nil {
		return ""
	}
	txt, err := s.env.Capture(sessionID, 5)
	if err != nil {
		return ""
	}
	line := lastPromptLine(txt)
	if line == "" || !isNetdevPromptLine(line) {
		return ""
	}
	return line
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
	// One prompt capture serves the risk gate, the view parse and the retry
	// navigation. The CLI family decides whether an ambiguous abbreviation
	// ("sh") is a read command, so it must be known before the gate.
	prompt := s.capturePrompt(sessionID)
	ciscoStyle := isCiscoStylePrompt(prompt)
	// Danger gate first: reboot / reset saved-configuration need explicit
	// approval no matter which view they are sent from.
	if risk := classifyNetdevCommandFamily(cmd, ciscoStyle); risk != RiskRead {
		if err := s.gateExec(ctx, req, sessionID, cmd, risk); err != nil {
			return "", err
		}
	}

	switch head := commandHead(cmd); {
	case head == "save" || head == "reboot" || head == "reload":
		// Interactive multi-prompt flow (Y/N → file name → overwrite Y/N on
		// H3C), answered inline as each prompt appears, with an honest
		// verdict — success only with a back-at-prompt device and (for save)
		// a recognized success marker.
		out, _, verr := s.saveWithPromptAnswer(ctx, sessionID, cmd)
		return out, verr
	case head == "quit" || head == "return":
		// Literal navigation — the echo is the receipt.
		return s.runForeground(ctx, sessionID, cmd, 30000)
	}

	state, _ := parseView(prompt, s.deviceName(sessionID))
	enterConfig, exitToUser := navCommands(prompt)

	// Everything else: probe as typed; retry from one view over only when the
	// device REJECTED the probe (refused to parse it, so nothing ran). An
	// accepted-then-failed command is never re-sent: it may already have
	// changed state. Destructive commands are never auto-retried either.
	// A mere substring match is not evidence the command failed: a successful
	// read-only command can legitimately quote "failed to" in its output, and
	// reporting that as a failure is a false negative. Only a line-anchored
	// vendor rejection counts.
	risk := classifyNetdevCommandFamily(cmd, ciscoStyle)
	stdout, err := s.runForeground(ctx, sessionID, cmd, 30000)
	if err != nil {
		return stdout, err
	}
	if discipline.LooksLikeVendorRejection(stdout) {
		if risk == RiskDangerous {
			return stdout, fmt.Errorf("destructive command %q rejected; not auto-retried — navigate the view explicitly and resend", cmd)
		}
		switch state {
		case viewUser:
			if out, err := s.tryAfter(ctx, sessionID, enterConfig, cmd); err == nil &&
				!discipline.LooksLikeVendorRejection(out) {
				return out, nil
			}
			return stdout, fmt.Errorf("command %q rejected at the user view and again after retrying from the system view", cmd)
		case viewSystem:
			if out, err := s.tryAfter(ctx, sessionID, exitToUser, cmd); err == nil &&
				!discipline.LooksLikeVendorRejection(out) {
				return out, nil
			}
			return stdout, fmt.Errorf("command %q rejected in the system view and again after retrying from the user view", cmd)
		case viewDeep:
			if out, err := s.tryAfter(ctx, sessionID, exitToUser, cmd); err == nil &&
				!discipline.LooksLikeVendorRejection(out) {
				return out, nil
			}
			if out, err := s.tryAfter(ctx, sessionID, enterConfig, cmd); err == nil &&
				!discipline.LooksLikeVendorRejection(out) {
				return out, nil
			}
			return stdout, fmt.Errorf("command %q not valid from any view", cmd)
		default: // viewUnknown: report the probe honestly, never navigate blind
			return stdout, fmt.Errorf("command %q rejected while the view is undeterminable; not retried blind", cmd)
		}
	}
	if discipline.LooksLikeVendorError(stdout) && risk != RiskRead {
		return stdout, fmt.Errorf("command %q failed after execution (not a parse rejection); not auto-retried because re-sending could repeat a state change", cmd)
	}
	return stdout, nil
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

// ── Interactive save flow (TIMDFT) ─────────────────────────────────
//
// Vendor save dialogs are MULTI-PROMPT conversations, not one question:
// H3C asks Y/N → file name (Enter = keep default) → overwrite Y/N
// (observed on an MSR1008 console, 2026-12-02); Huawei/Cisco ask a single
// Y/N. The earlier loop answered exactly ONE Y/N and dropped every output
// chunk except the last — the save gate returned {answered:true, stdout:""}
// while the device sat waiting at the file-name prompt, and the session
// stayed in input mode where the next business command would have been
// swallowed as the file name.

// Tunables of the save flow (vars so tests can shorten them).
var (
	saveFlowJobHardMs = 90000 // job hard limit: 3 prompts + Validating on slow consoles
	saveFlowIdleLimit = 25 * time.Second
	saveFlowHardLimit = 90 * time.Second
	saveFlowPollEvery = 200 * time.Millisecond
	saveFlowSettle    = 400 * time.Millisecond // prompt must stop growing before it is answered
)

// pendingPromptKind classifies what the device is waiting for.
type pendingPromptKind int

const (
	promptNone     pendingPromptKind = iota
	promptYN                         // a Y/N question → answer y
	promptFilename                   // a file-name entry → Enter keeps the default
)

// finalUnterminatedLine returns the trailing line of buf that has not been
// newline-terminated yet — the line a device awaiting input leaves open at
// its end. Prompt detection lives on THIS line only, so historical output
// can never trigger an answer and chunk-boundary splits do not matter (the
// buffer is complete even when a single chunk was not).
func finalUnterminatedLine(buf string) string {
	if buf == "" {
		return ""
	}
	if i := strings.LastIndexByte(buf, '\n'); i >= 0 {
		buf = buf[i+1:]
	}
	return buf
}

// classifyPendingPrompt reports what the device's open final line is asking
// for, if anything. Y/N wins over file-name: an overwrite question that
// happens to mention a file name still wants y, while H3C's file-name prompt
// ("*(.cfg)[flash:/startup.cfg] … (To leave the existing filename unchanged,
// press the enter key):") carries no Y/N marker.
func classifyPendingPrompt(tail string) pendingPromptKind {
	t := strings.TrimSpace(tail)
	if t == "" {
		return promptNone
	}
	low := strings.ToLower(t)
	if yNPromptDetected(low) {
		return promptYN
	}
	if strings.Contains(low, "file name") || strings.Contains(low, "filename") {
		return promptFilename
	}
	return promptNone
}

// saveFlowSuccess reports whether the collected save output carries a
// vendor success marker (Huawei "Save the configuration successfully",
// H3C "Saved the current configuration … successfully", Cisco "[OK]").
func saveFlowSuccess(buf string) bool {
	low := strings.ToLower(buf)
	for _, m := range []string{"successfully", "[ok]", "saved the current configuration"} {
		if strings.Contains(low, m) {
			return true
		}
	}
	return false
}

// tailSnippet returns the last ≤160 bytes of buf for honest error messages.
func tailSnippet(buf string) string {
	if len(buf) <= 160 {
		return buf
	}
	return "…" + buf[len(buf)-160:]
}

// saveFlowVerdict judges the ended interactive flow honestly: a device left
// waiting at a prompt is never a success, and a save without a recognized
// success marker is not a save (the discipline: 保存必须看到成功回显).
func (s *Server) saveFlowVerdict(cmd, buf, state string) error {
	tail := finalUnterminatedLine(buf)
	if classifyPendingPrompt(tail) != promptNone {
		if s.env.SendKey == nil {
			return fmt.Errorf("%s: device waiting at %q with no key channel to answer", cmd, tail)
		}
		return fmt.Errorf("%s incomplete: device last seen waiting at %q", cmd, tail)
	}
	if commandHead(cmd) == "save" && !saveFlowSuccess(buf) {
		return fmt.Errorf("save ended (%s) without a recognized success marker; verify the device manually, tail: %q", state, tailSnippet(buf))
	}
	return nil
}

// saveWithPromptAnswer drives a full interactive save/reboot dialog until
// the device is done: it pre-aligns to the user view, sends cmd, and answers
// EVERY prompt as it appears — y for Y/N questions, Enter (keeping the
// vendor's default file name) for file-name entries (H3C's three-prompt
// flow; Huawei/Cisco's single prompt). Detection runs on the accumulated
// buffer's unterminated final line, so a prompt split across chunks on a
// slow serial link is still seen; each answer is remembered by buffer
// position and only re-armed after a newline beyond it, so the device's echo
// never makes the same prompt be answered twice. All output ever received
// is returned (the echo is the receipt). The verdict comes from
// saveFlowVerdict: success is only claimed with the device back at its
// prompt AND (for save) a recognized success marker in the output.
// Returns the full collected output, whether any prompt was auto-confirmed,
// and the honest verdict error (nil = completed).
func (s *Server) saveWithPromptAnswer(ctx context.Context, sessionID, cmd string) (string, bool, error) {
	preamble := s.sendPreamble(ctx, sessionID, s.userViewPreamble(sessionID))
	if s.env.Foreground == nil {
		return preamble, false, fmt.Errorf("foreground job engine unavailable")
	}
	// Multi-prompt dialogs on slow consoles need a longer window than a
	// single command.
	jobID, err := s.env.Foreground.StartForeground(sessionID, cmd, saveFlowJobHardMs)
	if err != nil {
		return preamble, false, err
	}
	var buf []byte
	answered := false // at least one prompt auto-confirmed
	answeredAt := -1  // buffer length at the last answer; -1 = free to answer
	lastProgress := time.Now()
	deadline := time.Now().Add(saveFlowHardLimit)
	// A pending prompt is only answered once its line has stopped growing
	// for the settle window: a line still being PRINTED (H3C's two-line
	// file-name question, "…[flash:/startup.cfg]" then "press the enter
	// key):") must not be mistaken for a prompt awaiting input — answering
	// mid-print sent an extra Enter early in the dialog.
	candidate := ""
	candidateSince := time.Now()
	for {
		chunk, _, _, state, perr := s.env.Foreground.PollForeground(jobID, len(buf), DefaultMaxOutput)
		if len(chunk) > 0 {
			buf = append(buf, chunk...)
			lastProgress = time.Now()
		}
		if perr != nil || state == StateExited || state == StateError ||
			state == StateTimeout || state == StateSessionClosed {
			return preamble + string(buf), answered, s.saveFlowVerdict(cmd, string(buf), state)
		}
		// The device's answer echo / following output beyond the last answer
		// (a newline) re-arms answering: the next prompt may be a different
		// one, but the same line is never answered twice.
		if answeredAt >= 0 && bytes.IndexByte(buf[answeredAt:], '\n') >= 0 {
			answeredAt = -1
		}
		if tail := finalUnterminatedLine(string(buf)); classifyPendingPrompt(tail) != promptNone {
			if tail != candidate {
				candidate, candidateSince = tail, time.Now()
			} else if answeredAt < 0 && s.env.SendKey != nil && time.Since(candidateSince) >= saveFlowSettle {
				switch classifyPendingPrompt(tail) {
				case promptYN:
					if err := s.env.SendKey(sessionID, "y", "", true); err == nil {
						answered, answeredAt = true, len(buf)
					}
				case promptFilename:
					// Enter keeps the vendor's default file name. SendKey with
					// empty text is rejected at the app layer — Enter is a
					// control key.
					if err := s.env.SendKey(sessionID, "", "enter", false); err == nil {
						answered, answeredAt = true, len(buf)
					}
				}
				candidate = "" // answered; wait for the next distinct prompt line
			}
		} else {
			candidate = ""
		}
		if time.Now().After(deadline) {
			return preamble + string(buf), answered, s.saveFlowVerdict(cmd, string(buf), "deadline")
		}
		// A device that stops producing output without finishing is stuck —
		// end honestly instead of spinning to the hard limit.
		if time.Since(lastProgress) > saveFlowIdleLimit {
			return preamble + string(buf), answered, s.saveFlowVerdict(cmd, string(buf), "idle")
		}
		select {
		case <-ctx.Done():
			return preamble + string(buf), answered, s.saveFlowVerdict(cmd, string(buf), "cancelled")
		case <-time.After(saveFlowPollEvery):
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
