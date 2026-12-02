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
// preamble (return / system-view / both) when they disagree.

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
// expects and returns an optional preamble to send first ("" when the
// views already agree or cannot be determined). The preamble may carry
// several lines ("return\nsystem-view") — the job engine types them
// sequentially.
//
// Rules:
//   - user-view-only commands (save/return/quit) sent from any config view
//     (system or deeper) → preamble "return"
//   - system-view commands (interface/vlan/…) sent from the user view      → preamble "system-view"
//   - system-view commands sent from a DEEP view (policy-rule, interface,
//     vlan…) → preamble "return\nsystem-view" (return jumps straight to
//     the user view on Huawei/H3C; then re-enter the system view)
//   - system-view commands already in the system view → no preamble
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
	switch {
	case userViewCommands[strings.ToLower(head)]:
		if state == viewSystem || state == viewDeep {
			return "return"
		}
	case systemViewCommands[strings.ToLower(head)]:
		switch state {
		case viewUser:
			return "system-view"
		case viewDeep:
			return "return\nsystem-view"
		}
	}
	return ""
}

// sendPreamble sends the alignment command(s) and waits for them to settle.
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
