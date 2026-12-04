package discipline

import (
	"strings"
)

// ── Vendor command risk grading ─────────────────────────────────────

// netdevDangerVerbs are single-token destructive commands (whole-token
// match on the first word, plus unique-prefix abbreviation guard).
var netdevDangerVerbs = []string{"reboot", "reload", "factory-reset", "format"}

// netdevResetDangerSubs are the destructive reset subcommands. H3C/Huawei
// accept unique-prefix abbreviations ("reset sav" = reset saved-
// configuration), so the subcommand match must work in both directions:
// an abbreviated input prefix OR the full subcommand with arguments.
var netdevResetDangerSubs = []string{"saved-configuration", "current-configuration", "recycle-bin"}

// netdevDangerPhrases are destructive multi-word commands, matched as a
// prefix so trailing arguments do not escape the grade.
var netdevDangerPhrases = []string{
	"reset saved-configuration",
	"reset current-configuration",
	"reset recycle-bin",
	"erase startup-config",
	"erase nvram:",
	"erase flash:",
	"restore factory-configuration",
	"delete /unreserved",
	"delete /force",
	"delete flash:",
}

func isResetAbbrevDanger(low string) bool {
	if !strings.HasPrefix(low, "reset ") {
		return false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(low, "reset "))
	if rest == "" {
		return false
	}
	sub := rest
	if i := strings.IndexByte(rest, ' '); i >= 0 {
		sub = rest[:i]
	}
	for _, d := range netdevResetDangerSubs {
		if len(sub) >= 1 && len(sub) < len(d) && strings.HasPrefix(d, sub) {
			return true
		}
		if strings.HasPrefix(sub, d) {
			return true
		}
	}
	return false
}

func isNetdevDanger(low string) bool {
	head := low
	if i := strings.IndexByte(low, ' '); i >= 0 {
		head = low[:i]
	}
	for _, v := range netdevDangerVerbs {
		if head == v {
			return true
		}
		// Unique-prefix abbreviations (e.g. "reb" = reboot, "fo" = format
		// on H3C/Huawei) must not escape the danger grade.
		if len(head) >= 2 && len(head) < len(v) && strings.HasPrefix(v, head) {
			return true
		}
	}
	if strings.HasPrefix(low, "format:") {
		return true
	}
	for _, p := range netdevDangerPhrases {
		if low == p || strings.HasPrefix(low, p) {
			return true
		}
	}
	if isResetAbbrevDanger(low) {
		return true
	}
	return false
}

// netdevWriteVerbs are configuration-level commands: they modify device
// state and default to write-level confirmation. Filesystem operations are
// included: copy/move/rename/mkdir/rmdir/delete change device storage just as
// a configuration command changes running state.
var netdevWriteVerbs = []string{
	"save", "startup", "clock", "header", "banner", "description", "shutdown",
	"sysname", "interface", "vlan", "acl", "nat", "aaa", "ospf", "bgp", "isis", "rip",
	"reset",
	"dhcp", "stp", "mstp", "lldp", "ntp-service", "snmp-agent",
	"user-interface", "line", "username", "local-user", "radius",
	"hwtacacs", "qos", "mpls", "info-center", "ip", "ipv6",
	"undo", "no", "apply", "commit",
	"copy", "move", "rename", "mkdir", "rmdir", "delete",
}

func isNetdevWrite(low string) bool {
	head := low
	if i := strings.IndexByte(low, ' '); i >= 0 {
		head = low[:i]
	}
	for _, v := range netdevWriteVerbs {
		if head == v {
			return true
		}
		// Unique-prefix abbreviations ("int g0/0/1" = interface, "shut" =
		// shutdown, "un" = undo) must not escape the write grade. A write
		// command graded read-only skips confirmation AND becomes eligible
		// for the automatic view-climb retry, which would execute it twice.
		// Over-matching only costs an extra confirmation; under-matching
		// costs an unconfirmed, possibly duplicated state change.
		if len(head) >= 2 && len(head) < len(v) && strings.HasPrefix(v, head) {
			return true
		}
	}
	return false
}

// splitSegments cuts a command line on ; && || | and newlines (same shape
// as the shell classifier's segmentation).
func splitSegments(cmd string) []string {
	return strings.FieldsFunc(cmd, func(r rune) bool {
		return r == ';' || r == '\n' || r == '|'
	})
}

// ClassifyNetdevCommand grades a command line typed on a network-device CLI.
// Per-segment, worst class wins.
func ClassifyNetdevCommand(cmd string) Risk {
	overall := RiskRead
	for _, seg := range splitSegments(cmd) {
		// Collapse every whitespace run to one space. The verb/phrase matchers
		// below split on ' ' only, so a tab-separated script line
		// ("interface\tGigabitEthernet0/0/1", "reset\tsaved-configuration")
		// otherwise kept the tab inside the head, matched nothing, and graded
		// a configuration or destructive command as read-only.
		low := strings.Join(strings.Fields(strings.ToLower(seg)), " ")
		if low == "" {
			continue
		}
		if isNetdevDanger(low) {
			return RiskDangerous
		}
		if isNetdevWrite(low) {
			overall = RiskWrite
		}
	}
	return overall
}
