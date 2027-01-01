package mcp

import (
	"bytes"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/junzhoublog/timdft/backend/discipline"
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
// [Hostname-GigabitEthernet0/0/1], [~Hostname], [*Hostname]) and Ruijie RGOS /
// Cisco IOS / ZTE ZXR10 (Hostname#, Hostname(config)#, Hostname>).
// Huawei's two-phase commit marks the system prompt with a leading "~"
// (committed) or "*" (configuration changed, not yet committed). Both are the
// SYSTEM view; without "*" every command on such a device failed prompt
// detection and ran to its hard timeout.
var netdevPromptPatterns = []*regexp.Regexp{
	regexp.MustCompile(`^<[\w\-.]+>$`),
	regexp.MustCompile(`^\[[~*]?[\w\-.]+(-[\w\-./]+)*\]$`),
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

// promptDeviceName extracts the device hostname from a vendor prompt line (the
// mcp-layer twin of the app's vendorHostname): "<H3C>" → H3C,
// "[H3C-GigabitEthernet0/0/1]" → H3C, "Switch#" → Switch.
func promptDeviceName(prompt string) string {
	p := strings.TrimSpace(prompt)
	if p == "" {
		return ""
	}
	// Buffers up to the closing bracket: a screen line may carry an echoed
	// command after the prompt ("<H3C>display clock").
	if strings.HasPrefix(p, "<") {
		if j := strings.Index(p, ">"); j > 1 {
			return strings.TrimSpace(p[1:j])
		}
	}
	if strings.HasPrefix(p, "[") {
		if j := strings.Index(p, "]"); j > 1 {
			inner := strings.TrimLeft(p[1:j], "~*")
			if i := strings.Index(inner, "-"); i > 0 {
				head := inner[:i]
				rest := strings.ToLower(inner[i+1:])
				if strings.Contains(rest, "/") || strings.Contains(rest, "gigabit") {
					return head
				}
			}
			return inner
		}
	}
	if i := strings.IndexAny(p, "#>"); i > 0 {
		name := p[:i]
		if j := strings.Index(name, "("); j > 0 {
			name = name[:j]
		}
		return strings.TrimSpace(name)
	}
	return ""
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

// isCiscoStylePrompt reports whether the prompt belongs to the Cisco/Ruijie/
// ZTE family (Name# / Name(config)#) rather than Huawei/H3C (<Name>/[Name]).
// Positive evidence is required: an empty or unidentified prompt is NOT
// treated as Cisco, so an ambiguous abbreviation keeps the conservative
// write grade instead of running unconfirmed.
func isCiscoStylePrompt(prompt string) bool {
	p := strings.TrimSpace(prompt)
	if strings.HasPrefix(p, "<") || strings.HasPrefix(p, "[") {
		return false
	}
	return strings.ContainsAny(p, "#>")
}

// classifyNetdevCommandFamily grades a vendor-CLI command via the shared
// discipline classifier (mcp tool calls and the script engine use the same
// vocabulary), with the CLI family known from the prompt so an ambiguous
// abbreviation ("sh" = show on Cisco, but possibly shutdown on H3C) is graded
// correctly.
func classifyNetdevCommandFamily(cmd string, ciscoStyle bool) RiskClass {
	switch discipline.ClassifyNetdevCommandFamily(cmd, ciscoStyle) {
	case discipline.RiskDangerous:
		return RiskDangerous
	case discipline.RiskWrite:
		return RiskWrite
	case discipline.RiskUnknown:
		return RiskUnknown
	default:
		return RiskRead
	}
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

// netdevANSI matches the escape sequences a vendor CLI interleaves with its
// pagination footer. Comware highlights "More" with reverse video, so the wire
// bytes read "---- \x1b[7mMore\x1b[0m ----" while the rendered screen shows
// "---- More ----". A literal match on the raw chunk therefore never fires.
var netdevANSI = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*(?:\x07|\x1b\\)|\x1b[()][0-9A-B]`)

// netdevPageTailMax bounds the rolling window kept for footer detection. A
// 9600-baud console delivers a 14-byte marker across several reads, so the
// match must span chunks; stripping ANSI from the whole window also survives
// an escape sequence split down the middle.
const netdevPageTailMax = 512

func netdevWantsPage(data []byte) bool {
	s := string(data)
	for _, m := range netdevPageMarkers {
		if strings.Contains(s, m) {
			return true
		}
	}
	return false
}

// isNetdevPageLine reports whether a captured row is nothing but a pagination
// footer. Only whole-line equality counts, so configuration text that merely
// mentions "More" is never touched.
func isNetdevPageLine(line string) bool {
	s := strings.TrimSpace(line)
	if s == "" {
		return false
	}
	for _, m := range netdevPageMarkers {
		if s == m {
			return true
		}
	}
	return false
}

// stripNetdevPageLines drops pagination footers the terminal flushed as ordinary
// rows. Answering a footer with a space does not always erase its row before the
// next page scrolls it above the cursor, so a paged display command otherwise
// leaves one "---- More ----" line per page in the captured text. That pollutes
// configuration backups (which must stay diffable and restorable) and can
// confuse vendor-error detection on script output.
func stripNetdevPageLines(text string) string {
	if text == "" || (!strings.Contains(text, "More") && !strings.Contains(text, "continue") && !strings.Contains(text, "继续")) {
		return text
	}
	lines := strings.Split(text, "\n")
	kept := lines[:0]
	for _, ln := range lines {
		if isNetdevPageLine(ln) {
			continue
		}
		kept = append(kept, ln)
	}
	return strings.Join(kept, "\n")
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
	// pageTail is the recent raw window used for footer detection (see
	// netdevPageTailMax): it spans read boundaries and is ANSI-stripped whole.
	pageTail []byte
	// pagePending marks a footer that was seen but not yet answered because
	// the rate limit had not elapsed. The watcher ticker retries it.
	pagePending bool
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
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pageTail = append(t.pageTail, data...)
	if len(t.pageTail) > netdevPageTailMax {
		t.pageTail = append([]byte(nil), t.pageTail[len(t.pageTail)-netdevPageTailMax:]...)
	}
	if !netdevWantsPage(netdevANSI.ReplaceAll(t.pageTail, nil)) {
		return false
	}
	return t.answerPageLocked(now)
}

// RetryPage answers a footer an earlier chunk saw but the rate limit deferred.
// Without this a deferred footer is never answered at all: the device is
// waiting for a key and sends nothing further, so no new data ever arrives to
// re-run the detection and the command hangs until its hard timeout.
func (t *netdevTracker) RetryPage(now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.pagePending {
		return false
	}
	return t.answerPageLocked(now)
}

// answerPageLocked applies the rate limit and consumes the recognised footer.
func (t *netdevTracker) answerPageLocked(now time.Time) bool {
	if !t.lastPage.IsZero() && now.Sub(t.lastPage) < netdevPageGap {
		t.pagePending = true
		return false
	}
	t.lastPage = now
	t.pagePending = false
	// Consume the footer so the same bytes cannot trigger a second space.
	t.pageTail = t.pageTail[:0]
	return true
}

// answerPendingPromptLocked is the device-prompt answering state machine for
// an armed job. Input is split into COMPLETE lines on \r or \n (H3C serial
// echoes CR); each complete line classifies once and is answered at most
// once. The line answering the question ends with ":" — so a question
// printed across two rows (H3C's file-name question: "…file name…" then
// "(To leave the existing filename unchanged, press the enter key):")
// is only answered when its actionable row is complete, never mid-print.
// The answer's own echo ("[Y/N]:y") starts with the answered line and is
// skipped, so the echo never re-triggers the same question.
func answerPendingPromptLocked(job *Job, data []byte) string {
	job.ynBuf = append(job.ynBuf, data...)
	// Only the MOST RECENT prompt in the buffer is answered. When the device
	// has already moved past an earlier prompt, several prompt-looking lines
	// can sit in one read (observed on H3C save: the stale "overwrite? [Y/N]:"
	// plus the re-asked "Before pressing ENTER … [Y/N]:"); answering each of
	// them sent a second "y" AFTER the save had completed, which the device
	// printed as "% Unrecognized command" (O4).
	candidate := ""
	for {
		i := bytes.IndexAny(job.ynBuf, "\r\n")
		if i < 0 {
			break
		}
		line := string(job.ynBuf[:i])
		job.ynBuf = job.ynBuf[i+1:]
		if classifyCompleteLine(strings.TrimSpace(line)) != promptNone {
			candidate = line
		}
	}
	// A device prompt sitting on the cursor row has NO trailing newline on
	// the wire (Comware "Are you sure? [Y/N]:" waits on the same row; the
	// newline only arrives when the device times the question out). Waiting
	// for a complete line therefore answered too late: the device had
	// already fallen back to its prompt and the late "y" was rejected as an
	// unknown command (F32, 2026-12-31 MSR1000 serial save). Classify the
	// unterminated tail once it ends with the actionable ":" — the same rule
	// the non-armed fallback in saveWithPromptAnswer already applies. The
	// tail is newer than any complete line, so it wins as the candidate.
	if tail := strings.TrimSpace(string(job.ynBuf)); tail != "" && strings.HasSuffix(tail, ":") && tailBracketsBalanced(tail) {
		if classifyCompleteLine(tail) != promptNone {
			candidate = tail
		}
	}
	if candidate != "" {
		if answer := answerPendingLine(job, candidate); answer != "" {
			return answer
		}
	}
	if len(job.ynBuf) > 1024 {
		job.ynBuf = job.ynBuf[len(job.ynBuf)-512:]
	}
	return ""
}

// answerPendingLine classifies one complete line and answers it once.
func answerPendingLine(job *Job, line string) string {
	t := strings.TrimSpace(line)
	if t == "" {
		return ""
	}
	if job.lastAnswered != "" && strings.HasPrefix(t, job.lastAnswered) {
		return "" // the device echoing our answer onto the prompt line
	}
	switch classifyCompleteLine(t) {
	case promptYN:
		job.lastAnswered = t
		return "y\n"
	case promptFilename:
		job.lastAnswered = t
		return "\n"
	}
	return ""
}

// tailBracketsBalanced reports whether an unterminated tail can be an
// actionable prompt line: its closing colon must not sit inside an unclosed
// [ ... ] or ( ... ). On a byte-streaming console the file-name prompt line
// passes through "Please input the file name(*.cfg)[flash:" — a tail that ends
// with ':' and mentions the file name, which the old heuristic answered with
// Enter mid-line; that premature Enter then answered the NEXT prompt (the
// device already read it as the file-name default) and every later answer
// landed one prompt late, leaving a stray "y" on the prompt (O4 root cause).
func tailBracketsBalanced(t string) bool {
	depth := 0
	for _, r := range t {
		switch r {
		case '[', '(', '（', '【':
			depth++
		case ']', ')', '）', '】':
			if depth > 0 {
				depth--
			}
		}
	}
	return depth == 0
}

// classifyCompleteLine classifies a COMPLETE device line: a Y/N question
// ("…? [Y/N]:") or a file-name entry (mentions a file name and ends with
// ":"). Requiring the ":" suffix keeps multi-row questions to their
// actionable row and never answers mid-print.
func classifyCompleteLine(t string) pendingPromptKind {
	if yNPromptDetected(t) {
		return promptYN
	}
	if strings.HasSuffix(t, ":") &&
		(strings.Contains(t, "file name") || strings.Contains(t, "filename")) {
		return promptFilename
	}
	return promptNone
}
