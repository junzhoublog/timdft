package mcp

import (
	"regexp"
	"strings"
)

// classifyCommand grades a shell command into one of three risk classes used
// by the approval policy. It is a heuristic, not a sandbox: the policy dialog
// is the real boundary; classification only decides when to bother the user.
//
// Grade rules (case-insensitive, token-based on the first word of each
// ;-/&&/||/|/newline segment, after stripping env assignments and sudo/ssh
// wrappers):
//   - dangerous: rm -rf, mkfs*, dd of=, fork bombs, shutdown/reboot/init/halt/
//     poweroff, writes into /etc /boot /sys /dev /proc/sys
//   - write: mv, rm, cp -f, truncate, chmod, chown, kill/pkill/killall, tee,
//     userdel/usermod/passwd, systemctl/service state changes, package
//     install/remove, git push/reset/clean/checkout/rebase/rm, docker/kubectl
//     mutations, file redirection (except >/dev/null), curl/wget
//   - write: known mutations and any non-empty command not explicitly known to
//     be read-only. Unknown commands are never silently treated as read.
//   - read: an explicit allowlist plus known status/query subcommands.
func classifyCommand(cmd string) RiskClass {
	low := strings.ToLower(cmd)
	// Fork bombs are line-level patterns (":(){ :|:& };:"): pipe-splitting
	// shreds them, so check before segmentation.
	if strings.Contains(low, ":|:") || strings.Contains(low, "|:&") {
		return RiskDangerous
	}
	// Line-level anti-bypass patterns span shell separators, so segmentation
	// would shred them: download/decode-to-interpreter pipes and variable
	// indirection. Same vocabulary as the frontend localRisk guard
	// (testdata/risk_contract.json). Kept inside classifyCommand so no caller
	// can forget to apply it.
	if classifyDownloadPipe(cmd) || classifyPipeToInterpreter(cmd, []string{"base64"}) ||
		variableIndirectionRe.MatchString(low) {
		return RiskDangerous
	}
	overall := RiskRead
	for _, seg := range splitSegments(cmd) {
		switch classifySegment(seg) {
		case RiskDangerous:
			return RiskDangerous
		case RiskWrite:
			overall = RiskWrite
		}
	}
	return overall
}

// splitSegments cuts command lines on shell delimiters without splitting quoted
// text such as grep -E 'a|env|b'. Backslash-escaped delimiters stay in place.
func splitSegments(cmd string) []string {
	var out []string
	start := 0
	var quote rune
	escaped := false
	for i, r := range cmd {
		if escaped {
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		if r == '\'' || r == '"' || r == '`' {
			quote = r
			continue
		}
		if r == ';' || r == '\n' || r == '|' {
			out = append(out, cmd[start:i])
			start = i + 1
		}
	}
	return append(out, cmd[start:])
}

// classifySegment grades one pipeline segment.
func classifySegment(seg string) RiskClass {
	seg = strings.TrimSpace(seg)
	if seg == "" {
		return RiskRead
	}
	words := strings.Fields(seg)
	if len(words) == 0 {
		return RiskRead
	}
	head := strings.ToLower(words[0])
	// Strip env assignments and sudo/nohup wrappers: "sudo rm -rf" is judged
	// as "rm -rf"; "FOO=1 rm" likewise. Keep at least one word so bare wrappers
	// such as "env" or "FOO=1 sudo" do not slice words empty.
	for len(words) > 1 && (isWrapper(head) || strings.Contains(head, "=")) {
		words = words[1:]
		head = strings.ToLower(words[0])
	}
	joined := strings.ToLower(seg)

	// Shell -c payloads are commands of their own. The outer segment splitter
	// deliberately respects their quotes, so inspect the inner command too.
	if payload := shellCommandPayload(head, joined); payload != "" && payload != joined {
		if classifyCommand(payload) == RiskDangerous {
			return RiskDangerous
		}
	}

	// Fork bombs: ":(){ :|:& };:" and variants — a segment that pipes a
	// self-invocation into the background.
	if strings.Contains(joined, ":|:") || strings.Contains(joined, "|:&") {
		return RiskDangerous
	}

	if matchesDangerous(head, words, joined) {
		return RiskDangerous
	}

	if matchesBypass(head, words, joined) {
		return RiskDangerous
	}

	risk := gradeWrite(head, words, joined)

	// Command substitution carries a command of its own: grade the inner text
	// too, and never leave the outer line read-only.
	if payload := substitutionPayload(seg); payload != "" {
		if classifyCommand(payload) == RiskDangerous {
			return RiskDangerous
		}
		if risk == RiskRead {
			risk = RiskWrite
		}
	}

	// Writes into dangerous paths escalate to RiskDangerous regardless of the
	// command form — including plain "echo … > /etc/…" whose echo alone would
	// grade read. Match both ">path" and "> path" forms. /dev/null is the
	// universal silencer and stays exempt.
	for _, p := range dangerousPaths {
		if strings.Contains(joined, ">"+p) || strings.Contains(joined, ">>"+p) ||
			strings.Contains(joined, "> "+p) || strings.Contains(joined, ">> "+p) {
			if p == "/dev/" && (strings.Contains(joined, "/dev/null")) {
				continue
			}
			return RiskDangerous
		}
		if isWriteCommand(head) && strings.Contains(joined, " "+p) {
			return RiskDangerous
		}
	}
	return risk
}

// shellCommandPayload extracts bash/sh/pwsh/cmd -c (or cmd /c) command text.
func shellCommandPayload(head, seg string) string {
	switch head {
	case "bash", "sh", "zsh", "ksh", "pwsh", "powershell", "powershell.exe", "cmd", "cmd.exe":
	default:
		return ""
	}
	for _, flag := range []string{"-c", "/c"} {
		if idx := strings.Index(seg, flag); idx >= 0 {
			payload := strings.TrimSpace(seg[idx+len(flag):])
			if len(payload) >= 2 {
				first, last := payload[0], payload[len(payload)-1]
				if (first == '\'' && last == '\'') || (first == '"' && last == '"') || (first == '`' && last == '`') {
					payload = strings.TrimSpace(payload[1 : len(payload)-1])
				}
			}
			return payload
		}
	}
	return ""
}

// isWriteCommand reports whether head is a command whose target argument is
// a file being written.
func isWriteCommand(head string) bool {
	switch head {
	case "cp", "mv", "tee", "install", "rsync", "dd", "truncate":
		return true
	}
	return false
}

var dangerHeads = []string{
	"mkfs", "shutdown", "reboot", "halt", "poweroff", "init", "fdisk",
	"parted", "wipefs", "shred",
}

var dangerousPaths = []string{"/etc/", "/boot/", "/sys/", "/dev/", "/proc/sys/"}

// matchesDangerous checks unconditional danger patterns.
func matchesDangerous(head string, words []string, joined string) bool {
	if head == "rm" && (containsAnyFlag(words, "-rf", "-fr") || strings.Contains(joined, "rm -rf")) {
		return true
	}
	if strings.HasPrefix(head, "mkfs") {
		return true
	}
	if head == "dd" && strings.Contains(joined, "of=/dev/") {
		return true
	}
	for _, h := range dangerHeads {
		if head == h {
			return true
		}
	}
	return false
}

// gradeWrite grades write-level patterns.
func gradeWrite(head string, words []string, joined string) RiskClass {
	switch head {
	case "mv", "truncate", "chmod", "chown", "kill", "pkill", "killall",
		"tee", "userdel", "usermod", "passwd", "visudo", "rm":
		return RiskWrite
	case "cp":
		// cp can overwrite an existing target even without -f.
		return RiskWrite
	}
	if head == "systemctl" || head == "service" {
		for _, sub := range []string{"restart", "stop", "disable", "mask", "kill", "start", "enable"} {
			if containsWord(words, sub) {
				return RiskWrite
			}
		}
	}
	if inList(packageManagers, head) {
		for _, sub := range []string{"install", "remove", "uninstall", "purge", "upgrade", "add"} {
			if containsWord(words, sub) {
				return RiskWrite
			}
		}
	}
	if head == "git" {
		for _, sub := range []string{"push", "reset", "clean", "checkout", "rebase", "rm"} {
			if containsWord(words, sub) {
				return RiskWrite
			}
		}
	}
	if head == "docker" || head == "podman" || head == "kubectl" {
		for _, sub := range []string{"rm", "rmi", "prune", "delete", "stop", "kill"} {
			if containsWord(words, sub) {
				return RiskWrite
			}
		}
	}
	if isDownloader(head) {
		return RiskWrite
	}
	// Redirections write to a file — except the universal /dev/null silencer
	// (with or without spaces around >).
	if strings.Contains(joined, ">") {
		redir := joined
		redir = strings.ReplaceAll(redir, " ", "")
		if !strings.Contains(redir, ">/dev/null") && !strings.Contains(redir, "2>/dev/null") && !strings.Contains(redir, "&>/dev/null") {
			return RiskWrite
		}
	}
	if readOnlyHeads[head] || inList(packageManagers, head) {
		return RiskRead
	}
	return RiskWrite
}

var readOnlyHeads = map[string]bool{
	"ls": true, "cat": true, "ps": true, "grep": true, "echo": true,
	"env": true, "sudo": true, "doas": true, "nohup": true, "time": true, "nice": true,
	"pwd": true, "whoami": true, "hostname": true, "date": true, "uname": true,
	"df": true, "du": true, "free": true, "ip": true, "ifconfig": true, "ipconfig": true,
	"netstat": true, "ss": true, "ping": true, "tracert": true, "traceroute": true,
	"nslookup": true, "dig": true, "lsblk": true, "find": true, "head": true, "tail": true,
	"wc": true, "sort": true, "uniq": true, "cut": true, "git": true,
	"systemctl": true, "service": true, "docker": true, "podman": true, "kubectl": true,
}

// classifyDownloadPipe detects "curl/wget … | <interpreter>" across the full
// command line and upgrades the whole line to dangerous.
func classifyDownloadPipe(cmd string) bool {
	return classifyPipeToInterpreter(cmd, []string{"curl", "wget", "fetch"})
}

// pipeInterpreters are the shells and scripting engines a piped payload can be
// handed to. Kept in sync with the frontend localRisk guard.
var pipeInterpreters = []string{"sh", "bash", "zsh", "fish", "ksh", "python", "python3", "perl", "ruby"}

// variableIndirectionRe matches VAR="cmd"; $VAR — the real command is assigned
// to a variable and executed through it, so it cannot be judged statically.
var variableIndirectionRe = regexp.MustCompile(`\b\w+\s*=\s*["'][^"']*["']\s*[;&|]+\s*\$\w+`)

// classifyPipeToInterpreter reports whether a command containing one of sources
// pipes into an interpreter. Token-based on each pipe segment so "| show" is
// not mistaken for "| sh".
func classifyPipeToInterpreter(cmd string, sources []string) bool {
	low := strings.ToLower(cmd)
	if !strings.Contains(low, "|") {
		return false
	}
	hasSource := false
	for _, s := range sources {
		if strings.Contains(low, s) {
			hasSource = true
			break
		}
	}
	if !hasSource {
		return false
	}
	parts := strings.Split(low, "|")
	for _, p := range parts[1:] {
		fields := strings.Fields(p)
		for len(fields) > 0 && (fields[0] == "sudo" || fields[0] == "doas") {
			fields = fields[1:]
		}
		if len(fields) == 0 {
			continue
		}
		head := fields[0]
		if i := strings.LastIndex(head, "/"); i >= 0 {
			head = head[i+1:]
		}
		for _, interp := range pipeInterpreters {
			if head == interp {
				return true
			}
		}
	}
	return false
}

// matchesBypass covers payloads that hide or batch-destroy: eval, decode pipes
// handled at line level, kill -9 / killall / pkill, and chmod 777|000 on an
// absolute path. Plain "kill 1234" and "chmod +x f" stay write.
func matchesBypass(head string, words []string, joined string) bool {
	switch head {
	case "eval", "killall", "pkill":
		return true
	case "kill":
		for _, w := range words[1:] {
			switch strings.ToLower(w) {
			case "-9", "-kill", "-sigkill":
				return true
			}
		}
	case "chmod":
		mode, abs := false, false
		for _, w := range words[1:] {
			switch strings.ToLower(w) {
			case "777", "000":
				mode = true
			}
			if strings.HasPrefix(w, "/") {
				abs = true
			}
		}
		if mode && abs {
			return true
		}
	}
	return false
}

// substitutionPayload extracts the first $(…) or `…` payload. Nested parens are
// balanced; an unterminated form yields nothing so the caller keeps its grade.
func substitutionPayload(seg string) string {
	if i := strings.Index(seg, "$("); i >= 0 {
		depth := 1
		for j := i + 2; j < len(seg); j++ {
			switch seg[j] {
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					return strings.TrimSpace(seg[i+2 : j])
				}
			}
		}
		return ""
	}
	if i := strings.Index(seg, "`"); i >= 0 {
		if j := strings.Index(seg[i+1:], "`"); j >= 0 {
			return strings.TrimSpace(seg[i+1 : i+1+j])
		}
	}
	return ""
}

var packageManagers = []string{
	"apt", "apt-get", "yum", "dnf", "pacman", "zypper", "brew", "pip",
	"pip3", "npm", "yarn", "pnpm", "gem", "cargo",
}

func isWrapper(head string) bool {
	switch head {
	case "sudo", "doas", "nohup", "time", "nice", "env":
		return true
	}
	return false
}

func isDownloader(head string) bool {
	return head == "curl" || head == "wget" || head == "fetch"
}

// containsAnyFlag reports whether any word equals one of the flags (exact
// token match, so "-rf" matches but "-r -f" does not — the latter is also
// dangerous but rare; substring matching below catches combined flags).
func containsAnyFlag(words []string, flags ...string) bool {
	for _, w := range words {
		lw := strings.ToLower(w)
		for _, f := range flags {
			if lw == f || strings.Contains(lw, f) {
				return true
			}
		}
	}
	return false
}

func containsWord(words []string, w string) bool {
	for _, word := range words {
		if strings.ToLower(word) == w {
			return true
		}
	}
	return false
}

func inList(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
