package netops

import (
	"context"
	_ "embed"
	"os"
	"os/exec"
	"path/filepath"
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
	dir := filepath.Join(dataDir, "netops")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		out.Error = err.Error()
		return out
	}
	script := filepath.Join(dir, "netops.ps1")
	if b, err := os.ReadFile(script); err != nil || len(b) != len(psScript) {
		_ = os.WriteFile(script, psScript, 0o644)
	}

	args := []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script, action}
	if strings.TrimSpace(target) != "" {
		args = append(args, target)
	}
	if strings.TrimSpace(extra) != "" {
		args = append(args, strings.Fields(extra)...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell", args...)
	hideConsole(cmd)
	cmd.Env = append(os.Environ(), "PYTHONUTF8=1")
	b, err := cmd.CombinedOutput()
	text := decodeBytes(b)
	out.Raw = text
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if line == "" {
			continue
		}
		if i := strings.Index(line, "="); i > 0 {
			out.KV[line[:i]] = strings.TrimSpace(line[i+1:])
		}
	}
	if err != nil {
		out.Error = err.Error()
	}
	return out
}

// PSRun helpers live in the App layer (app_netops.go) to avoid a backend/main
// import cycle.
var _ = exec.ErrNotFound