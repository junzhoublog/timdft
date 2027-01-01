package discipline

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
)

// ── Configuration comparison (TIMDFT) ────────────────────────────────────
//
// Step 4 of the five-step change discipline ("发了什么不算数，设备里是什么
// 才算数") used to be a human eyeballing two display outputs. That misses
// exactly the dangerous case: a rollback that removes a line which was
// there BEFORE the change. On 2026-12-04 an `undo description` used to roll
// back a test value also deleted the interface's original description; the
// read-back of the changed section looked clean and the loss went unnoticed
// until a full 208-line comparison against the first-login backup.
//
// This file is the pure comparison logic so it stays testable without a
// live terminal; the mcp tool layer (timdft_config_diff) resolves the two
// sides (backup file / arbitrary file / inline text / live read-back) and
// feeds them here. It never generates write commands: a diff is evidence,
// restoring is a separate, confirmed five-step change.
//
// Design notes:
//   - No vendor dictionary for structure. Blocks are found generically: a
//     separator line ('#' for Huawei/H3C, a bare '!' for Cisco/Ruijie)
//     starts a new block, and so does any line that dedents to or above the
//     current block header's indentation. That covers Comware (globals
//     indented one space, interface headers at column 0), VRP and IOS
//     alike without naming a single command.
//   - Volatile header lines (software version banners, "last configuration
//     updated/saved at", "Current configuration : N bytes", "Building
//     configuration...") are dropped by default so two captures of an
//     unchanged device compare identical. They are reported, not hidden.
//   - Comparison is an LCS line diff over the normalized sequences, so
//     moves and repeats behave predictably; each differing line keeps the
//     block it belongs to and its ORIGINAL source line number, which is
//     what lets a report say "基线第 57 行".

// PageMarkers are pagination footers that must never count as configuration.
// Mirrors netdevPageMarkers in backend/mcp/netdev.go (the capture path strips
// them before a backup is written); a drift-guard test in the mcp package
// asserts the two lists agree.
var PageMarkers = []string{
	"---- More ----",
	"--More--",
	"Press any key to continue",
	"Press ENTER to continue",
	"请按任意键继续",
}

// configANSI mirrors netdevANSI in backend/mcp/netdev.go: escape sequences a
// vendor CLI interleaves with its output (Comware highlights "More" with
// reverse video, so raw bytes differ from the rendered screen).
var configANSI = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*(?:\x07|\x1b\\)|\x1b[()][0-9A-B]`)

// volatilePrefixes are vendor header lines that change between captures of
// an identical configuration. Matched case-insensitively on the trimmed line.
var volatilePrefixes = []string{
	"!software version",
	"!last configuration was updated at",
	"!last configuration was saved at",
	"!last configuration change at",
	"!nvram config last updated at",
	"!configuration last updated at",
	"!configuration last saved at",
	"!last configuration was updated",
	"!last configuration was saved",
	"current configuration :",
	"building configuration",
	"!building configuration",
}

// volatileTimestamp catches vendor variants of the above without naming every
// verb: a '!' comment carrying an absolute date or a clock time is a capture
// stamp, not configuration.
var volatileTimestamp = regexp.MustCompile(`(?i)^!.*(\d{4}[-/]\d{1,2}[-/]\d{1,2}|\d{1,2}:\d{2}:\d{2})`)

// promptEcho matches a captured line that is the device echoing the command
// we typed, prefixed by its prompt: "<H3C>display current-configuration",
// "[FZ-FW]display current-configuration" or a Cisco/Ruijie/ZTE prompt
// "R1#show running-config" / "R1>display version".
var promptEcho = regexp.MustCompile(`^([<\[][^>\]]*[>\]]|\S*[#>])\s*(display|show)\b`)

// barePrompt matches a prompt on its own: <H3C>, [FZ-FW], [*FZ-FW], [~FZ-FW],
// or a Cisco/Ruijie/ZTE exec prompt "R1#" / "R1>".
var barePrompt = regexp.MustCompile(`^(<[^>]*>|\[[~*]?[^\]]*\]|\S*[#>])$`)

// DiffOptions tunes a comparison.
type DiffOptions struct {
	// KeepVolatile retains the normally-dropped capture stamps and banners.
	KeepVolatile bool
	// Section restricts the comparison to one block, matched against its
	// header (case-insensitive; exact match preferred, then prefix). Empty
	// compares the whole configuration.
	Section string
	// CommandEcho is the read command actually issued for a live capture
	// (e.g. "display current-configuration"). Whole lines equal to it are
	// dropped as the device's echo of our own command, on BOTH sides, so a
	// baseline captured without a prompt seed compares clean too. Empty
	// disables the check.
	CommandEcho string
}

// DiffLine is one differing configuration line, attributed to its block and
// carrying its 1-based line number in the ORIGINAL source text.
type DiffLine struct {
	Section string `json:"section"`
	Text    string `json:"text"`
	No      int    `json:"no"`
}

// DiffChange pairs a removed line with an added line in the same block that
// share the same command keyword — i.e. a value change rather than an
// unrelated add plus delete.
type DiffChange struct {
	Section  string `json:"section"`
	Before   string `json:"before"`
	BeforeNo int    `json:"before_no"`
	After    string `json:"after"`
	AfterNo  int    `json:"after_no"`
}

// SectionDiff groups every difference belonging to one configuration block.
type SectionDiff struct {
	Section string       `json:"section"`
	Status  string       `json:"status"` // added / removed / modified
	Added   []DiffLine   `json:"added,omitempty"`
	Removed []DiffLine   `json:"removed,omitempty"`
	Changed []DiffChange `json:"changed,omitempty"`
}

// DiffStats counts the comparison at a glance.
type DiffStats struct {
	LeftLines        int `json:"left_lines"`
	RightLines       int `json:"right_lines"`
	SectionsAdded    int `json:"sections_added"`
	SectionsRemoved  int `json:"sections_removed"`
	SectionsModified int `json:"sections_modified"`
	LinesAdded       int `json:"lines_added"`
	LinesRemoved     int `json:"lines_removed"`
	LinesChanged     int `json:"lines_changed"`
	Ignored          int `json:"ignored"`
}

// ConfigDiffResult is the whole comparison report.
type ConfigDiffResult struct {
	Identical bool          `json:"identical"`
	Stats     DiffStats     `json:"stats"`
	Sections  []SectionDiff `json:"sections"`
	Ignored   []string      `json:"ignored,omitempty"`
	Summary   string        `json:"summary"`
}

// configLine is one normalized configuration line with its provenance.
type configLine struct {
	text    string // trimmed of leading/trailing whitespace, for comparison
	raw     string // indentation preserved, for block detection
	indent  int
	no      int // 1-based line number in the original text
	section string
}

// ConfigFingerprint returns a stable hash of the comparable configuration
// lines, using exactly the volatility rules ConfigDiff applies. Two captures
// of an unchanged device therefore produce the same fingerprint even though
// their banners and timestamps differ. Used to detect configuration drift
// between approving a change and executing it.
func ConfigFingerprint(text, commandEcho string) string {
	lines, _ := normalizeConfig(text, false, commandEcho)
	var sb strings.Builder
	for _, l := range lines {
		sb.WriteString(l.text)
		sb.WriteByte('\n')
	}
	sum := sha256.Sum256([]byte(sb.String()))
	return hex.EncodeToString(sum[:])
}

// IsPageFooterLine reports whether a captured row is nothing but a pagination
// footer. Whole-line equality only, so configuration text that merely mentions
// "More" is never touched.
func IsPageFooterLine(line string) bool {
	s := strings.TrimSpace(line)
	if s == "" {
		return false
	}
	for _, m := range PageMarkers {
		if s == m {
			return true
		}
	}
	return false
}

// isVolatileLine reports whether a line is a capture stamp / banner rather
// than configuration.
func isVolatileLine(trimmed string) bool {
	low := strings.ToLower(trimmed)
	for _, p := range volatilePrefixes {
		if strings.HasPrefix(low, p) {
			return true
		}
	}
	return volatileTimestamp.MatchString(trimmed)
}

// isSeparator reports whether a line only delimits blocks ('#' for
// Huawei/H3C, a bare '!' for Cisco/Ruijie). A '!' with text after it is a
// comment, not a separator.
func isSeparator(trimmed string) bool {
	return trimmed == "#" || trimmed == "!"
}

// normalizeConfig turns a raw capture into comparable lines with block
// attribution. It returns the kept lines and the volatile lines it dropped.
func normalizeConfig(text string, keepVolatile bool, commandEcho string) ([]configLine, []string) {
	text = configANSI.ReplaceAllString(text, "")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	cmdEcho := strings.TrimSpace(commandEcho)

	var out []configLine
	var ignored []string
	seenIgnored := map[string]bool{}

	header := ""
	headerIndent := 0
	haveHeader := false
	afterSeparator := true

	for i, raw := range strings.Split(text, "\n") {
		no := i + 1
		// Tabs are not used by vendor CLIs for indentation; treat one as one
		// space so a tab-indented capture still blocks correctly.
		line := strings.ReplaceAll(raw, "\t", " ")
		line = strings.TrimRight(line, " ")
		trimmed := strings.TrimSpace(line)

		if trimmed == "" || IsPageFooterLine(line) {
			continue
		}
		if promptEcho.MatchString(trimmed) || barePrompt.MatchString(trimmed) {
			continue
		}
		// The device echoes the command we typed. Normally the prompt is painted
		// on the same row and promptEcho catches it, but when the job's prompt
		// seed is missing — the first command after connecting, while the login
		// banner still owns the prompt row — the echo arrives bare and would be
		// counted as configuration (field-confirmed 2026-12-04: a phantom
		// "added 1 section / 1 line" on the very first call after connect).
		// Exact whole-line equality with the command actually issued is precise
		// rather than a guess: no configuration line can equal
		// "display current-configuration".
		if cmdEcho != "" && trimmed == cmdEcho {
			continue
		}
		// The configuration terminator is not configuration.
		if trimmed == "return" {
			continue
		}
		if isVolatileLine(trimmed) {
			if !keepVolatile {
				if !seenIgnored[trimmed] {
					seenIgnored[trimmed] = true
					ignored = append(ignored, trimmed)
				}
				continue
			}
		}
		if isSeparator(trimmed) {
			afterSeparator = true
			haveHeader = false
			continue
		}

		indent := len(line) - len(strings.TrimLeft(line, " "))
		if afterSeparator || !haveHeader || indent <= headerIndent {
			header = trimmed
			headerIndent = indent
			haveHeader = true
			afterSeparator = false
		}
		out = append(out, configLine{
			text:    trimmed,
			raw:     line,
			indent:  indent,
			no:      no,
			section: header,
		})
	}
	return out, ignored
}

// filterSection keeps only lines whose block header matches want. Exact
// (case-insensitive) match wins; otherwise the header must start with want
// followed by a space, so "interface GigabitEthernet0/0/1" never silently
// matches "interface GigabitEthernet0/0/10".
func filterSection(lines []configLine, want string) []configLine {
	want = strings.ToLower(strings.TrimSpace(want))
	if want == "" {
		return lines
	}
	var exact, prefix []configLine
	for _, l := range lines {
		h := strings.ToLower(l.section)
		switch {
		case h == want:
			exact = append(exact, l)
		case strings.HasPrefix(h, want+" "):
			prefix = append(prefix, l)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return prefix
}

// SectionHeaders lists the distinct block headers of a capture, in order.
// Useful for telling the caller what it could have filtered on.
func SectionHeaders(text string) []string {
	lines, _ := normalizeConfig(text, false, "")
	seen := map[string]bool{}
	var out []string
	for _, l := range lines {
		if !seen[l.section] {
			seen[l.section] = true
			out = append(out, l.section)
		}
	}
	return out
}

// diffOp is one step of the edit script.
type diffOp struct {
	kind byte // '=' keep, '-' left only, '+' right only
	l, r int  // indices into the trimmed middle sequences
}

// lcsDiff produces an edit script between a and b. Common prefix and suffix
// are trimmed first (configurations usually share most of their lines), then
// a classic LCS table walks the middle. The product guard keeps a pathological
// pair from allocating an unbounded table; the caller is told to narrow the
// comparison instead of getting a silently wrong answer.
func lcsDiff(a, b []string) ([]diffOp, error) {
	var ops []diffOp
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		ops = append(ops, diffOp{kind: '=', l: start, r: start})
		start++
	}
	endA, endB := len(a), len(b)
	for endA > start && endB > start && a[endA-1] == b[endB-1] {
		endA--
		endB--
	}
	midA, midB := a[start:endA], b[start:endB]
	n, m := len(midA), len(midB)
	if n > 0 && m > 0 && int64(n)*int64(m) > 25_000_000 {
		return nil, fmt.Errorf("configuration too large to compare line by line (%d x %d lines); narrow it with the section parameter", n, m)
	}

	// table[i][j] = LCS length of midA[i:] and midB[j:]
	table := make([][]int32, n+1)
	buf := make([]int32, (n+1)*(m+1))
	for i := range table {
		table[i] = buf[i*(m+1) : (i+1)*(m+1)]
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if midA[i] == midB[j] {
				table[i][j] = table[i+1][j+1] + 1
			} else if table[i+1][j] >= table[i][j+1] {
				table[i][j] = table[i+1][j]
			} else {
				table[i][j] = table[i][j+1]
			}
		}
	}
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case midA[i] == midB[j]:
			ops = append(ops, diffOp{kind: '=', l: start + i, r: start + j})
			i++
			j++
		case table[i+1][j] >= table[i][j+1]:
			ops = append(ops, diffOp{kind: '-', l: start + i})
			i++
		default:
			ops = append(ops, diffOp{kind: '+', r: start + j})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, diffOp{kind: '-', l: start + i})
	}
	for ; j < m; j++ {
		ops = append(ops, diffOp{kind: '+', r: start + j})
	}
	// Re-attach the common suffix, which was trimmed off the end.
	for k := 0; k < len(a)-endA; k++ {
		ops = append(ops, diffOp{kind: '=', l: endA + k, r: endB + k})
	}
	return ops, nil
}

// commandKeyword is the first token of a configuration line, used only to
// decide whether a removed and an added line in the SAME block are two ends
// of one value change. It is deliberately not a vendor verb dictionary.
func commandKeyword(line string) string {
	f := strings.Fields(line)
	if len(f) == 0 {
		return ""
	}
	return strings.ToLower(f[0])
}

// ConfigDiff compares a baseline (left) against a current capture (right).
// Both are raw configuration text: a backup file, an arbitrary .cfg, or a
// live display current-configuration / show running-config capture.
func ConfigDiff(left, right string, opts DiffOptions) (ConfigDiffResult, error) {
	lLines, lIgnored := normalizeConfig(left, opts.KeepVolatile, opts.CommandEcho)
	rLines, rIgnored := normalizeConfig(right, opts.KeepVolatile, opts.CommandEcho)

	if strings.TrimSpace(opts.Section) != "" {
		lSel := filterSection(lLines, opts.Section)
		rSel := filterSection(rLines, opts.Section)
		if len(lSel) == 0 && len(rSel) == 0 {
			return ConfigDiffResult{}, fmt.Errorf("section %q not found on either side", opts.Section)
		}
		lLines, rLines = lSel, rSel
	}

	ignored := append([]string{}, lIgnored...)
	for _, s := range rIgnored {
		found := false
		for _, have := range ignored {
			if have == s {
				found = true
				break
			}
		}
		if !found {
			ignored = append(ignored, s)
		}
	}

	res := ConfigDiffResult{
		Stats: DiffStats{
			LeftLines:  len(lLines),
			RightLines: len(rLines),
			Ignored:    len(ignored),
		},
		Ignored: ignored,
	}

	lText := make([]string, len(lLines))
	for i, l := range lLines {
		lText[i] = l.text
	}
	rText := make([]string, len(rLines))
	for i, l := range rLines {
		rText[i] = l.text
	}

	ops, err := lcsDiff(lText, rText)
	if err != nil {
		return ConfigDiffResult{}, err
	}

	// Block presence decides a section's status: a header only on the right
	// is a new block, only on the left is a deleted one.
	lHeaders := map[string]bool{}
	rHeaders := map[string]bool{}
	for _, l := range lLines {
		lHeaders[l.section] = true
	}
	for _, l := range rLines {
		rHeaders[l.section] = true
	}

	var removed, added []DiffLine
	for _, op := range ops {
		switch op.kind {
		case '-':
			l := lLines[op.l]
			removed = append(removed, DiffLine{Section: l.section, Text: l.text, No: l.no})
		case '+':
			r := rLines[op.r]
			added = append(added, DiffLine{Section: r.section, Text: r.text, No: r.no})
		}
	}

	// Pair removed/added lines inside the same block that share a keyword:
	// that is a value change, not an unrelated delete plus add.
	bySectionRemoved := map[string][]DiffLine{}
	bySectionAdded := map[string][]DiffLine{}
	for _, d := range removed {
		bySectionRemoved[d.Section] = append(bySectionRemoved[d.Section], d)
	}
	for _, d := range added {
		bySectionAdded[d.Section] = append(bySectionAdded[d.Section], d)
	}
	changed := map[string][]DiffChange{}
	for sec, rems := range bySectionRemoved {
		adds := bySectionAdded[sec]
		usedAdd := make([]bool, len(adds))
		var keepRem []DiffLine
		for _, rem := range rems {
			paired := false
			for k, add := range adds {
				if usedAdd[k] {
					continue
				}
				if rem.Text != add.Text && commandKeyword(rem.Text) == commandKeyword(add.Text) {
					changed[sec] = append(changed[sec], DiffChange{
						Section:  sec,
						Before:   rem.Text,
						BeforeNo: rem.No,
						After:    add.Text,
						AfterNo:  add.No,
					})
					usedAdd[k] = true
					paired = true
					break
				}
			}
			if !paired {
				keepRem = append(keepRem, rem)
			}
		}
		var keepAdd []DiffLine
		for k, add := range adds {
			if !usedAdd[k] {
				keepAdd = append(keepAdd, add)
			}
		}
		bySectionRemoved[sec] = keepRem
		bySectionAdded[sec] = keepAdd
	}

	// Hierarchy carries meaning on a vendor CLI: a line whose trimmed text is
	// unchanged but whose indentation or owning block moved IS a configuration
	// change. The LCS aligns on trimmed text, so such pairs arrive as '=' keeps
	// and used to be reported as identical. Compare the kept pairs structurally
	// and report them as changes, rendering the raw lines so the indentation
	// difference is visible.
	for _, op := range ops {
		if op.kind != '=' {
			continue
		}
		l, r := lLines[op.l], rLines[op.r]
		if l.indent == r.indent && l.section == r.section {
			continue
		}
		before, after := l.raw, r.raw
		if before == after {
			// Same raw line, different owning block: show the move explicitly.
			before = l.section + " > " + l.text
			after = r.section + " > " + r.text
		}
		changed[r.section] = append(changed[r.section], DiffChange{
			Section:  r.section,
			Before:   before,
			BeforeNo: l.no,
			After:    after,
			AfterNo:  r.no,
		})
	}

	// Emit one entry per touched block, in baseline order then right-only
	// blocks, so a report reads top-to-bottom like the configuration does.
	order := make([]string, 0, len(lHeaders)+len(rHeaders))
	seen := map[string]bool{}
	for _, l := range lLines {
		if !seen[l.section] {
			seen[l.section] = true
			order = append(order, l.section)
		}
	}
	for _, l := range rLines {
		if !seen[l.section] {
			seen[l.section] = true
			order = append(order, l.section)
		}
	}
	for _, sec := range order {
		rems := bySectionRemoved[sec]
		adds := bySectionAdded[sec]
		chgs := changed[sec]
		if len(rems) == 0 && len(adds) == 0 && len(chgs) == 0 {
			continue
		}
		status := "modified"
		switch {
		case !lHeaders[sec] && rHeaders[sec]:
			status = "added"
			res.Stats.SectionsAdded++
		case lHeaders[sec] && !rHeaders[sec]:
			status = "removed"
			res.Stats.SectionsRemoved++
		default:
			res.Stats.SectionsModified++
		}
		res.Sections = append(res.Sections, SectionDiff{
			Section: sec, Status: status, Added: adds, Removed: rems, Changed: chgs,
		})
		res.Stats.LinesRemoved += len(rems)
		res.Stats.LinesAdded += len(adds)
		res.Stats.LinesChanged += len(chgs)
	}

	res.Identical = len(res.Sections) == 0
	res.Summary = summarizeDiff(res, opts)
	return res, nil
}

// summarizeDiff renders the one-line Chinese verdict a report leads with.
func summarizeDiff(res ConfigDiffResult, opts DiffOptions) string {
	scope := "全量配置"
	if strings.TrimSpace(opts.Section) != "" {
		scope = "配置段「" + opts.Section + "」"
	}
	if res.Identical {
		s := fmt.Sprintf("%s一致：归一化后左侧 %d 行、右侧 %d 行，无差异。",
			scope, res.Stats.LeftLines, res.Stats.RightLines)
		if res.Stats.Ignored > 0 {
			s += fmt.Sprintf("已忽略 %d 行易变行（版本横幅／配置时间戳）。", res.Stats.Ignored)
		}
		return s
	}
	var parts []string
	if res.Stats.SectionsAdded > 0 {
		parts = append(parts, fmt.Sprintf("新增 %d 段", res.Stats.SectionsAdded))
	}
	if res.Stats.SectionsRemoved > 0 {
		parts = append(parts, fmt.Sprintf("缺失 %d 段", res.Stats.SectionsRemoved))
	}
	if res.Stats.SectionsModified > 0 {
		parts = append(parts, fmt.Sprintf("段内变更 %d 段", res.Stats.SectionsModified))
	}
	s := fmt.Sprintf("%s存在差异：%s；新增 %d 行、删除 %d 行、修改 %d 行。",
		scope, strings.Join(parts, "、"),
		res.Stats.LinesAdded, res.Stats.LinesRemoved, res.Stats.LinesChanged)
	if res.Stats.LinesRemoved > 0 {
		s += "删除行需重点核对：回退操作可能连原有配置一起删掉了。"
	}
	if res.Stats.Ignored > 0 {
		s += fmt.Sprintf("已忽略 %d 行易变行。", res.Stats.Ignored)
	}
	return s
}
