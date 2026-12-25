package netops

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	sysProxyOnce sync.Once
	sysProxyAddr string
)

// systemProxy reads the Windows per-user proxy (Internet Settings). Go's
// http.ProxyFromEnvironment only sees HTTP(S)_PROXY env vars, so tools that
// dial out directly would fail on machines that rely on the system proxy.
func systemProxy() string {
	sysProxyOnce.Do(func() {
		out := runPS("$p = Get-ItemProperty -Path 'HKCU:\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings' -ErrorAction SilentlyContinue; if ($p.ProxyEnable -eq 1 -and $p.ProxyServer) { [string]$p.ProxyServer } else { '' }")
		sysProxyAddr = strings.TrimSpace(out)
	})
	return sysProxyAddr
}

// proxyClient builds an HTTP client honouring env proxy first, then the
// Windows system proxy.
func proxyClient(timeout time.Duration) *http.Client {
	tr := &http.Transport{Proxy: http.ProxyFromEnvironment}
	if p := systemProxy(); p != "" {
		if i := strings.Index(p, "http="); i >= 0 {
			p = p[i+5:]
			if j := strings.Index(p, ";"); j >= 0 {
				p = p[:j]
			}
		} else if strings.Contains(p, ";") {
			p = strings.Split(p, ";")[0]
		}
		p = strings.TrimSpace(p)
		if p != "" {
			if !strings.Contains(p, "://") {
				p = "http://" + p
			}
			if u, err := url.Parse(p); err == nil {
				tr.Proxy = http.ProxyURL(u)
			}
		}
	}
	return &http.Client{Timeout: timeout, Transport: tr}
}

func hostname() (string, error) {
	return os.Hostname()
}

// parseJSONRows decodes PowerShell ConvertTo-Json output, which is a single
// object when there is exactly one row and an array otherwise.
func parseJSONRows(s string) []map[string]any {
	s = strings.TrimSpace(s)
	if s == "" || s == "null" {
		return nil
	}
	var arr []map[string]any
	if err := json.Unmarshal([]byte(s), &arr); err == nil {
		return arr
	}
	var one map[string]any
	if err := json.Unmarshal([]byte(s), &one); err == nil {
		return []map[string]any{one}
	}
	return nil
}

// pingDF sends one don't-fragment echo with the given payload size.
func pingDF(host string, payload int) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "ping", "-f", "-l", strconv.Itoa(payload), "-n", "1", "-w", "1200", host)
	} else {
		cmd = exec.CommandContext(ctx, "ping", "-M", "do", "-s", strconv.Itoa(payload), "-c", "1", "-W", "2", host)
	}
	hideConsole(cmd)
	b, _ := cmd.CombinedOutput()
	out := decodeBytes(b)
	return strings.Contains(out, "TTL=") || strings.Contains(out, "ttl=")
}