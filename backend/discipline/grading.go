package discipline

import (
	"strings"
)

// ── Vendor command risk grading ─────────────────────────────────────

// netdevDangerVerbs are single-token destructive commands (whole-token
// match on the first word, plus unique-prefix abbreviation guard).
var netdevDangerVerbs = []string{"reboot", "reload", "factory-reset", "format", "halt", "poweroff", "erase", "upgrade"}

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
	"reset factory-configuration",
	"erase startup-config",
	"erase nvram:",
	"erase flash:",
	"erase config",
	"restore factory-configuration",
	"delete /unreserved",
	"delete /force",
	"delete flash:",
	"delete startup-config",
	"delete config.text",
	"write erase",
	"clear logging",
	"clear config",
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
	"write", "clear", "ssh", "stelnet", "telnet", "dns", "route", "route-static", "eth-trunk", "irf", "boot", "bootrom",
}

// netdevReadVerbs are read-only command heads. They exist to detect an
// abbreviation that is AMBIGUOUS between a read and a write verb: "sh" prefixes
// both "show" (read) and "shutdown" (write). Grading every "sh version" as a
// write command demanded confirmation for a harmless read; grading "sh" as a
// read everywhere would instead let an H3C interface-view "sh" (= shutdown)
// run unconfirmed. The ambiguity is resolved by CLI family at the call site.
var netdevReadVerbs = []string{
	"show", "display", "dir", "more", "type", "cat", "pwd",
	"ping", "tracert", "traceroute",
}

// netdevNeutralVerbs are recognised commands that neither modify state nor
// query the device: view switches and session control. They stay read-level;
// without them system-view/quit would be graded unknown after O12.
var netdevNeutralVerbs = []string{
	"system-view", "configure", "end", "quit", "exit", "return",
	"enable", "disable", "screen-length", "terminal", "help",
}

// netdevFilterVerbs are display-pipeline filter verbs. splitSegments cuts a
// command on '|', so "display current-configuration | include local-user"
// yields the segment "include local-user" — without this list its head was
// not in any vocabulary and the whole read-only command graded unknown (F46,
// prompted under confirm_write / confirm_dangerous). Exact match only:
// prefix matching would let short heads like "in" pass as read.
var netdevFilterVerbs = []string{"include", "exclude", "begin", "section", "count"}

// isNetdevKnownVerb reports whether the segment's head is a recognised read
// verb, a display pipeline filter verb or a neutral (view/session) verb. A
// segment that is neither dangerous nor write nor recognised gets the unknown
// grade instead of defaulting to read-only (O12).
func isNetdevKnownVerb(low string) bool {
	head := low
	if i := strings.IndexByte(low, ' '); i >= 0 {
		head = low[:i]
	}
	for _, v := range netdevReadVerbs {
		if prefixesVerb(head, v) {
			return true
		}
	}
	for _, v := range netdevNeutralVerbs {
		if prefixesVerb(head, v) {
			return true
		}
	}
	for _, v := range netdevFilterVerbs {
		if head == v {
			return true
		}
	}
	return false
}

// prefixesVerb reports whether head is verb itself or a unique-prefix-style
// abbreviation of it (same >=2 rune rule as the write matcher).
func prefixesVerb(head, verb string) bool {
	if head == verb {
		return true
	}
	return len(head) >= 2 && len(head) < len(verb) && strings.HasPrefix(verb, head)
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
// Per-segment, worst class wins. Without a CLI family it stays conservative:
// an ambiguous abbreviation such as "sh" keeps the write grade.
func ClassifyNetdevCommand(cmd string) Risk {
	return ClassifyNetdevCommandFamily(cmd, false)
}

// ClassifyNetdevCommandFamily is ClassifyNetdevCommand with the CLI family
// supplied by the caller (derived from the prompt style). ciscoStyle selects
// the Cisco/Ruijie/ZTE vocabulary, where an abbreviation that also prefixes a
// read-only verb is a read command ("sh" = show). On Huawei/H3C the same
// letters can be the unique abbreviation of a write verb ("sh" = shutdown),
// so the conservative write grade is kept there.
func ClassifyNetdevCommandFamily(cmd string, ciscoStyle bool) Risk {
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
		if isNetdevWrite(low) && !(ciscoStyle && ambiguousReadAbbrev(low)) {
			if overall == RiskRead || overall == RiskUnknown {
				overall = RiskWrite
			}
			continue
		}
		// O12: a head that is neither a write verb nor a known read/neutral
		// verb is graded unknown rather than read-only, so it cannot slip
		// past the write-level confirmation policy as a “read” command.
		if !isNetdevKnownVerb(low) {
			if overall == RiskRead {
				overall = RiskUnknown
			}
		}
	}
	return overall
}

// ambiguousReadAbbrev reports whether the segment's head also prefixes a
// read-only verb, i.e. the write match is an abbreviation collision rather
// than a clear configuration command.
func ambiguousReadAbbrev(low string) bool {
	head := low
	if i := strings.IndexByte(low, ' '); i >= 0 {
		head = low[:i]
	}
	for _, v := range netdevReadVerbs {
		if prefixesVerb(head, v) {
			return true
		}
	}
	return false
}
