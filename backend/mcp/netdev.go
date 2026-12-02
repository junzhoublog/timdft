package mcp

import (
	"regexp"
	"strings"
	"sync"
	"time"
)

// ── Network-device CLI support (TIMDFT) ─────────────────────────────────
//
// Network devices (routers, switches, OLTs, firewalls) expose a vendor CLI,
// not a shell: there is no place to append a __UT_-style completion marker,
// no exit codes, and long output pauses behind "---- More ----" footers.
// The helpers here give the foreground job engine a second completion
// strategy — a vendor prompt on the cursor line plus an idle window — and a
// risk classifier for vendor configuration commands that the shell-oriented
// classifier in risk.go does not know.

// netdevPromptPatterns matches the prompt forms of the vendors TIMDFT
// targets: Huawei VRP / H3C Comware (<Hostname>, [Hostname],
// [Hostname-GigabitEthernet0/0/1], [~Hostname]) and Ruijie RGOS / Cisco IOS /
// ZTE ZXR10 (Hostname#, Hostname(config)#, Hostname>).
var netdevPromptPatterns = []*regexp.Regexp{
	regexp.MustCompile(`^<[\w\-.]+>$`),
	regexp.MustCompile(`^\[~?[\w\-.]+(-[\w\-./]+)*\]$`),
	regexp.MustCompile(`^[\w\-.@]+(\([\w\-.]+\))?#$`),
	regexp.MustCompile(`^[\w\-.@]+>$`),
}

// netdevPromptStopwords filters tokens that match a prompt pattern but are
// really output text (<CR>, <OK>, <NONE> …).
var netdevPromptStopwords = map[string]bool{
	"CR": true, "LF": true, "TAB": true, "NONE": true, "NULL": true,
	"Y": true, "N": true, "YES": true, "NO": true, "OK": true,
	"FAIL": true, "ERROR": true, "TRUE": true, "FALSE": true,
}

const netdevPromptMaxLen = 64

// isNetdevPromptLine reports whether line (a screen row, trimmed) looks like
// a network-device CLI prompt.
func isNetdevPromptLine(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" || len(line) > netdevPromptMaxLen {
		return false
	}
	for _, re := range netdevPromptPatterns {
		if !re.MatchString(line) {
			continue
		}
		if strings.HasPrefix(line, "<") && strings.HasSuffix(line, ">") {
			inner := strings.ToUpper(strings.TrimSuffix(strings.TrimPrefix(line, "<"), ">"))
			if netdevPromptStopwords[inner] {
				return false
			}
		}
		return true
	}
	return false
}

// ── Risk classification for vendor commands ─────────────────────────────

// netdevDangerVerbs are single-token destructive commands (matched as the
// whole first token).
var netdevDangerVerbs = []string{"reboot", "reload", "factory-reset"}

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

func isNetdevDanger(low string) bool {
	head := low
	if i := strings.IndexByte(low, ' '); i >= 0 {
		head = low[:i]
	}
	for _, v := range netdevDangerVerbs {
		if head == v {
			return true
		}
	}
	if low == "format" || strings.HasPrefix(low, "format ") || strings.HasPrefix(low, "format:") {
		return true
	}
	for _, p := range netdevDangerPhrases {
		if low == p || strings.HasPrefix(low, p) {
			return true
		}
	}
	return false
}

// netdevWriteVerbs are configuration-level commands: they modify device state
// and default to requiring write-level confirmation.
var netdevWriteVerbs = []string{
	"save", "startup", "clock", "header", "banner", "description", "shutdown",
	"sysname", "interface", "vlan", "acl", "nat", "aaa", "ospf", "bgp", "isis", "rip",
	"dhcp", "stp", "mstp", "lldp", "ntp-service", "snmp-agent",
	"user-interface", "line", "username", "local-user", "radius",
	"hwtacacs", "qos", "mpls", "info-center", "ip", "ipv6",
	"undo", "no", "apply", "commit",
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
	}
	return false
}

// classifyNetdevCommand grades a command line typed on a network-device CLI.
// Same shape as classifyCommand: per-segment, worst class wins.
func classifyNetdevCommand(cmd string) RiskClass {
	overall := RiskRead
	for _, seg := range splitSegments(cmd) {
		low := strings.ToLower(strings.TrimSpace(seg))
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

// ── Pagination ──────────────────────────────────────────────────────────

// netdevPageMarkers are pagination footers that pause output waiting for a
// key. Covered: Huawei/H3C "---- More ----", Cisco/Ruijie/ZTE "--More--",
// and the generic press-any-key prompts.
var netdevPageMarkers = []string{
	"---- More ----",
	"--More--",
	"Press any key to continue",
	"Press ENTER to continue",
	"请按任意键继续",
}

func netdevWantsPage(data []byte) bool {
	s := string(data)
	for _, m := range netdevPageMarkers {
		if strings.Contains(s, m) {
			return true
		}
	}
	return false
}

// ── Completion tracker ─────────────────────────────────────────────────

const (
	// netdevIdleWindow is how long the terminal must stay quiet before the
	// cursor-line prompt counts as a completion. Long enough to ride out
	// output pauses between pagination pages; short enough to feel instant.
	netdevIdleWindow = 700 * time.Millisecond
	// netdevPageGap rate-limits pagination spaces: split chunks and the
	// terminal echo of the marker must not send a burst of spaces.
	netdevPageGap = 600 * time.Millisecond
	// netdevMinRun is the minimum job age before idle completion applies,
	// so the pre-command prompt cannot finish the job instantly.
	netdevMinRun = 400 * time.Millisecond
)

// netdevTracker adapts the foreground job engine to network-device CLIs:
// the command is complete when no data has arrived for netdevIdleWindow and
// the cursor row holds a vendor prompt. It also answers pagination footers
// with a space so long display output (display current-configuration spans
// many pages) completes without manual intervention.
type netdevTracker struct {
	mu       sync.Mutex
	lastData time.Time
	lastPage time.Time
}

func newNetdevTracker(now time.Time) *netdevTracker {
	return &netdevTracker{lastData: now}
}

// Touch records output activity.
func (t *netdevTracker) Touch(now time.Time) {
	t.mu.Lock()
	t.lastData = now
	t.mu.Unlock()
}

// Idle reports whether the terminal has been quiet for the idle window.
func (t *netdevTracker) Idle(now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return !t.lastData.IsZero() && now.Sub(t.lastData) >= netdevIdleWindow
}

// PageRequest reports whether data carried a pagination footer that should be
// acknowledged with a space, rate-limited so one logical footer sends one
// space even when its bytes arrive split across chunks.
func (t *netdevTracker) PageRequest(data []byte, now time.Time) bool {
	if !netdevWantsPage(data) {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.lastPage.IsZero() && now.Sub(t.lastPage) < netdevPageGap {
		return false
	}
	t.lastPage = now
	return true
}