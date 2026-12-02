package mcp

import (
	"context"
	"strings"
)

// ── View alignment (TIMDFT) ───────────────────────────────────────────
//
// Vendor CLIs reject commands typed in the wrong view ("Error: Unrecognized
// command" when save is sent from an interface view, or the command simply
// does nothing when interface X is sent from the user view). Before sending
// a script line or a single command, align the terminal's actual view with
// what the command expects: capture the prompt, infer the view, and send a
// preamble (return / system-view) when they disagree.

// viewState is the coarse view a vendor prompt implies.
type viewState int

const (
	viewUnknown viewState = iota
	viewUser              // <FZ-FW>
	viewSystem            // [FZ-FW]
	viewSub               // [FZ-FW-GigabitEthernet0/0/1] — a nested view
)

// parseView infers the view and its context name from a prompt line:
// "<FZ-FW>" → user/FZ-FW, "[FZ-FW]" → system/FZ-FW,
// "[FZ-FW-GigabitEthernet0/0/1]" → sub/FZ-FW-GigabitEthernet0/0/1.
func parseView(prompt string) (viewState, string) {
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
		// "[FZ-FW]" is the system view even though the hostname contains a
		// dash; a nested view ([H3C-GigabitEthernet0/0/1]) is only one when
		// the part after the first dash carries an interface marker.
		if i := strings.Index(inner, "-"); i > 0 {
			rest := inner[i+1:]
			if strings.Contains(rest, "/") || strings.Contains(rest, "Gigabit") ||
				strings.Contains(rest, "Ethernet") || strings.Contains(rest, "Vlanif") {
				return viewSub, inner
			}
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

// userViewCommands only work from the user view (save, return, …).
var userViewCommands = map[string]bool{
	"save": true, "return": true, "quit": true, "startup": true,
}

// systemViewCommands only work from the system (or nested) view.
var systemViewCommands = map[string]bool{
	"interface": true, "vlan": true, "aaa": true, "acl": true, "nat": true,
	"firewall": true, "ospf": true, "bgp": true, "isis": true, "rip": true,
	"dhcp": true, "stp": true, "mstp": true, "lldp": true, "ntp-service": true,
	"snmp-agent": true, "user-interface": true, "line": true, "username": true,
	"local-user": true, "radius": true, "hwtacacs": true, "qos": true,
	"mpls": true, "info-center": true, "ip": true, "ipv6": true,
	"undo": true, "no": true, "apply": true, "commit": true,
	"clock": true, "header": true, "banner": true, "description": true,
	"shutdown": true, "sysname": true, "vlanif": true, "zone": true,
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
// expects and returns an optional preamble command to send first ("" when
// the views already agree or cannot be determined). The caller sends the
// preamble (best-effort) and then the command itself.
//
// Rules:
//   - user-view-only commands (save/return/quit) sent from a config view →
//     preamble "return"
//   - system-view commands (interface/vlan/…) sent from the user view      →
//     preamble "system-view"
//   - system-view commands already in a config view → no preamble (the script
//     author's ordering is trusted)
//   - anything undeterminable → no preamble (send the command as-is; the
//     echo check still catches a wrong-view error)
func (s *Server) alignBeforeExec(sessionID, cmd string) string {
	prompt := s.capturePrompt(sessionID)
	state, _ := parseView(prompt)
	if state == viewUnknown {
		return ""
	}
	head := cmd
	if i := strings.IndexByte(head, ' '); i >= 0 {
		head = head[:i]
	}
	switch {
	case userViewCommands[strings.ToLower(head)]:
		if state == viewSystem || state == viewSub {
			return "return"
		}
	case systemViewCommands[strings.ToLower(head)]:
		if state == viewUser {
			return "system-view"
		}
	}
	return ""
}

// sendPreamble sends the alignment command and waits for it to settle.
// Failures are ignored — the command itself still goes out and the echo
// check decides.
func (s *Server) sendPreamble(ctx context.Context, sessionID, preamble string) {
	if preamble == "" || s.env.Foreground == nil {
		return
	}
	jobID, err := s.env.Foreground.StartForeground(sessionID, preamble, 10000)
	if err != nil {
		return
	}
	s.pollForeground(ctx, jobID, 12000)
}
