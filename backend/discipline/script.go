// Package discipline implements the telecom installation & maintenance
// discipline layer: NetCfg-style script execution with dry-run plans,
// first-login configuration backups, per-day operation logs and a separate
// save gate. The mcp tool layer (backend/mcp) drives it; this package holds
// the pure logic so it stays testable without a live terminal.
package discipline

import (
	"strings"
)

// Risk mirrors mcp's risk classes but is declared here so the package has no
// dependency on mcp (mcp imports discipline for the vendor classifier).
type Risk int

const (
	RiskRead      Risk = iota // display / ping / show — no confirmation
	RiskWrite                 // configuration change — write-level policy
	RiskDangerous             // reboot / reset / delete — explicit approval
	RiskUnknown               // verb not in the vocabulary — never treated as read-only
)

func (r Risk) String() string {
	switch r {
	case RiskDangerous:
		return "danger"
	case RiskWrite:
		return "write"
	case RiskUnknown:
		return "unknown"
	default:
		return "read"
	}
}

// LineKind classifies one parsed script line.
type LineKind int

const (
	KindCommand LineKind = iota // a command to send
	KindConfirm                 // a bare "y" confirmation line, sent as-is
	KindSave                    // a save line — never executed inside a script
)

// ScriptLine is one parsed line of a NetCfg-style script.
type ScriptLine struct {
	No      int      `json:"no"`             // 1-based line number in the script
	Raw     string   `json:"raw"`            // original line text
	Kind    LineKind `json:"kind"`           // command / confirm / save
	Command string   `json:"command"`        // the command to send (KindCommand)
	Risk    Risk     `json:"risk"`           // graded risk of the command
	Note    string   `json:"note,omitempty"` // grading hint (e.g. unrecognized command)
}

// ParseScript parses a NetCfg-style script:
//   - '#' or '!' prefixed lines are comments (skipped)
//   - blank lines are skipped
//   - a lone "y" / "yes" (trimmed, case-insensitive) is a confirmation line
//   - a line whose first token is save is a save line: it is pulled
//     out of the execution plan and must go through the save gate instead
//   - everything else is a command, graded by the vendor classifier
func ParseScript(text string) []ScriptLine {
	var out []ScriptLine
	no := 0
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
			continue
		}
		no++
		sl := ScriptLine{No: no, Raw: raw}
		switch {
		case isConfirmLine(line):
			sl.Kind = KindConfirm
			sl.Command = line
		case isSaveLine(line):
			sl.Kind = KindSave
			sl.Command = line
		default:
			sl.Kind = KindCommand
			sl.Command = line
			sl.Risk = ClassifyNetdevCommand(line)
			if sl.Risk == RiskUnknown {
				sl.Note = "unrecognized command: not in the read/write vocabulary — graded unknown (confirmed under confirm_write; never auto-graded read-only)"
			}
		}
		out = append(out, sl)
	}
	return out
}

func isConfirmLine(line string) bool {
	return strings.EqualFold(strings.TrimSpace(line), "y") ||
		strings.EqualFold(strings.TrimSpace(line), "yes")
}

// isSaveLine pulls only the real save command out of the plan. "startup"
// is deliberately NOT treated as a save line: "startup saved-configuration
// xxx" changes the boot configuration (a write-level command that must
// execute inline with confirmation), and the save gate only ever sends
// "save" — a stripped startup line would silently never run.
func isSaveLine(line string) bool {
	head := line
	if i := strings.IndexByte(line, ' '); i >= 0 {
		head = line[:i]
	}
	return strings.EqualFold(head, "save")
}

// CommandLines returns the executable lines (confirm lines are sent verbatim
// by the executor; save lines are excluded entirely).
func CommandLines(lines []ScriptLine) []ScriptLine {
	var out []ScriptLine
	for i, l := range lines {
		if l.Kind == KindSave {
			continue
		}
		// save 紧随的 y 确认行由 saveWithPromptAnswer 在保存流程内联回答，
		// 不能再当普通命令单独发送（F18：否则设备报 Unrecognized command）。
		if l.Kind == KindConfirm && i > 0 && lines[i-1].Kind == KindSave {
			continue
		}
		out = append(out, l)
	}
	return out
}

// SaveLines returns the save lines a script pulled out (each must be run
// through the save gate after verification).
func SaveLines(lines []ScriptLine) []ScriptLine {
	var out []ScriptLine
	for _, l := range lines {
		if l.Kind == KindSave {
			out = append(out, l)
		}
	}
	return out
}

// VendorErrorMarkers are vendor error phrasings that mark a failed command
// line. Stopping the script on the first marker is the conservative
// discipline behavior (a real error mid-script rarely self-heals).
// The "command" phrasings are matched WITHOUT a vendor prefix: H3C and Cisco
// emit "% Ambiguous command …" / "% Unknown command …", which the earlier
// "error: ambiguous" entry never matched — a rejected command looked clean and
// the script kept running past the failure.
var VendorErrorMarkers = []string{
	"unrecognized command",
	"incomplete command",
	"ambiguous command",
	"unknown command",
	"invalid input",
	"wrong parameter",
	"too many parameters",
	"% error",
	"% invalid",
	"error: unrecognized",
	"error: incorrect",
	"error: ambiguous",
	"error: too many",
	"failed to",
}

// LooksLikeVendorError reports whether output contains a vendor error marker.
func LooksLikeVendorError(output string) bool {
	low := strings.ToLower(output)
	for _, m := range VendorErrorMarkers {
		if strings.Contains(low, m) {
			return true
		}
	}
	return false
}

// VendorRejectionMarkers are phrasings meaning the device REFUSED to parse or
// accept the command line, so NOTHING was executed. Only a rejection justifies
// re-sending a command from another view: an accepted-then-failed command may
// already have changed state, and re-sending it would repeat that change.
// Matched line-anchored (after stripping the vendor's "%" / "Error:" prefix)
// so a read-only command whose OUTPUT merely quotes an error — a log buffer
// containing "failed to" — is not mistaken for a rejection of the command.
var VendorRejectionMarkers = []string{
	"unrecognized command",
	"incomplete command",
	"ambiguous command",
	"unknown command",
	"invalid input",
	"wrong parameter",
	"too many parameters",
	"unrecognized",
	"incorrect",
	"ambiguous",
	"too many",
	"invalid",
}

// LooksLikeVendorRejection reports whether a line of output is a vendor
// parse/acceptance rejection, as opposed to an execution-time failure.
func LooksLikeVendorRejection(output string) bool {
	for _, line := range strings.Split(output, "\n") {
		s := strings.ToLower(strings.TrimSpace(line))
		s = strings.TrimSpace(strings.TrimPrefix(s, "%"))
		s = strings.TrimSpace(strings.TrimPrefix(s, "error:"))
		for _, m := range VendorRejectionMarkers {
			if strings.HasPrefix(s, m) {
				return true
			}
		}
	}
	return false
}
