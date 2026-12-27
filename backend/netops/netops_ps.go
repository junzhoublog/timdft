package netops

import (
	"bytes"
	"context"
	_ "embed"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

//go:embed assets/netops.ps1
var psScript []byte

// PSResult is the parsed key=value output of a netops.ps1 command plus raw text.
type PSResult struct {
	Action string            `json:"action"`
	KV     map[string]string `json:"kv"`
	Raw    string            `json:"raw"`
	Error  string            `json:"error,omitempty"`
}

var psAllowed = map[string]bool{
	"scan": true, "ping": true, "trace": true, "loop": true, "conflict": true,
	"dhcp": true, "speed": true, "session": true, "port": true, "wifi": true,
	"camera": true, "mtu": true, "mac": true, "check": true, "lanprobe": true,
}

// psScriptPathFor materializes the embedded netops.ps1 under <dataDir>/netops
// (rewritten only when missing or changed) and returns its path. Shared by the
// synchronous RunPS and the async PSStart job.
func psScriptPathFor(dataDir string) string {
	dir := filepath.Join(dataDir, "netops")
	_ = os.MkdirAll(dir, 0o755)
	script := filepath.Join(dir, "netops.ps1")
	if b, err := os.ReadFile(script); err != nil || !bytes.Equal(b, psScript) {
		_ = os.WriteFile(script, psScript, 0o644)
	}
	return script
}

// RunPS runs the embedded netops.ps1 (the common-netops-toolbox CLI, which
// covers the full 0-10 set incl. Npcap-backed loop/dhcp/port/camera) with the
// given action/target/extra switches and returns parsed key=value output.
// The script is materialized to <dataDir>/netops/netops.ps1 on first use.
func (s *Service) RunPS(dataDir, action, target, extra string) PSResult {
	action = strings.TrimSpace(action)
	if action == "" {
		action = "help"
	}
	out := PSResult{Action: action, KV: map[string]string{}}
	if !psAllowed[action] {
		out.Error = "unsupported action: " + action
		return out
	}
	if dataDir == "" {
		out.Error = "no data dir"
		return out
	}
	args := []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", psScriptPathFor(dataDir), action}
	if strings.TrimSpace(target) != "" {
		args = append(args, target)
	}
	if strings.TrimSpace(extra) != "" {
		args = append(args, splitPSArgs(extra)...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell", args...)
	hideConsole(cmd)
	cmd.Env = append(os.Environ(), "PYTHONUTF8=1")
	b, err := cmd.CombinedOutput()
	text := decodeBytes(b)
	out.Raw = text
	out.KV = parsePSKV(text)
	if err != nil {
		out.Error = err.Error()
	}
	return out
}

// splitPSArgs splits optional PowerShell arguments while preserving quoted
// interface names and paths that contain spaces. Backslashes are left intact.
func splitPSArgs(text string) []string {
	var out []string
	var b strings.Builder
	var quote rune
	flush := func() {
		if b.Len() > 0 {
			out = append(out, b.String())
			b.Reset()
		}
	}
	for _, r := range text {
		if r == '\'' || r == '"' {
			if quote == 0 {
				quote = r
				continue
			}
			if quote == r {
				quote = 0
				continue
			}
		}
		if (r == ' ' || r == '\t' || r == '\r' || r == '\n') && quote == 0 {
			flush()
			continue
		}
		b.WriteRune(r)
	}
	flush()
	return out
}

// psKVRe matches `key=` tokens at line start or after whitespace, so a URL
// query string inside a value is not mistaken for a new key.
var psKVRe = regexp.MustCompile(`(?:^|\s)([A-Za-z_][A-Za-z0-9_]*)=`)

// parsePSKV extracts every key=value pair from the CLI output. Lines look like
// `[speed] down_mbps=72.1 up_mbps=skipped download_node=tencent-mirror (note)`;
// taking everything before the first '=' as the key (the old behaviour) lost
// every field but a bogus "[speed] down_mbps" one.
func parsePSKV(text string) map[string]string {
	kv := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if j := strings.Index(line, "]"); j > 0 && j <= 24 {
				line = strings.TrimSpace(line[j+1:])
			}
		}
		ms := psKVRe.FindAllStringSubmatchIndex(line, -1)
		for i, m := range ms {
			key := line[m[2]:m[3]]
			end := len(line)
			if i+1 < len(ms) {
				end = ms[i+1][0]
			}
			val := strings.TrimSpace(line[m[1]:end])
			if i == len(ms)-1 {
				for _, sep := range []string{" (", "（"} {
					if k := strings.Index(val, sep); k > 0 {
						val = strings.TrimSpace(val[:k])
					}
				}
			}
			if val != "" {
				kv[key] = val
			}
		}
	}
	return kv
}

// PSRun helpers live in the App layer (app_netops.go) to avoid a backend/main
// import cycle.
var _ = exec.ErrNotFound
