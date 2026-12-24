// Package netops implements a compact, no-admin network maintenance toolbox
// used by both the NetOps toolbox UI and the timdft_netops_* MCP tools
// (built-in AI and external agents share these implementations).
package netops

import (
	"context"
	"net/http"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// Service is stateless; methods run a single probe and return its result.
type Service struct{}

type PingResult struct {
	Target   string    `json:"target"`
	Sent     int       `json:"sent"`
	Received int       `json:"received"`
	LossPct  float64   `json:"lossPct"`
	MinMs    float64   `json:"minMs"`
	MaxMs    float64   `json:"maxMs"`
	AvgMs    float64   `json:"avgMs"`
	JitterMs float64   `json:"jitterMs"`
	RTTs     []float64 `json:"rtts"`
}

type TracertHop struct {
	TTL      int       `json:"ttl"`
	IP       string    `json:"ip,omitempty"`
	Hostname string    `json:"hostname,omitempty"`
	Text     string    `json:"text"`
	RTTs     []float64 `json:"rtts"`
	AvgMs    float64   `json:"avgMs"`
	Timeout  bool      `json:"timeout"`
	Geo      string    `json:"geo,omitempty"`
	ISP      string    `json:"isp,omitempty"`
	AS       string    `json:"as,omitempty"`
}

type TracertResult struct {
	Target   string       `json:"target"`
	Hops     []TracertHop `json:"hops"`
	Output   string       `json:"output"`
	Reached  bool         `json:"reached"`
	EndMs    float64      `json:"endMs"`
	LossHops int          `json:"lossHops"`
	GeoOn    bool         `json:"geoOn"`
}

type IPCheckResult struct {
	IP     string `json:"ip"`
	Online bool   `json:"online"`
	RTTMs  int64  `json:"rttMs"`
	MAC    string `json:"mac,omitempty"`
	Note   string `json:"note,omitempty"`
}

type SessionStats struct {
	Total       int `json:"total"`
	Established int `json:"established"`
	Listen      int `json:"listen"`
	TimeWait    int `json:"timeWait"`
	CloseWait   int `json:"closeWait"`
	UDP         int `json:"udp"`
	UniquePIDs  int `json:"uniquePids"`
}

type WifiInfo struct {
	SSID      string `json:"ssid,omitempty"`
	BSSID     string `json:"bssid,omitempty"`
	Signal    string `json:"signal,omitempty"`
	State     string `json:"state,omitempty"`
	RadioType string `json:"radioType,omitempty"`
	Raw       string `json:"raw,omitempty"`
}

type SpeedResult struct {
	URL      string  `json:"url"`
	MBps     float64 `json:"mbps"`
	Bytes    int64   `json:"bytes"`
	Seconds  float64 `json:"seconds"`
	ErrorMsg string  `json:"error,omitempty"`
}

// Ping sends count ICMP echo requests (1s timeout each) to target.
func (s *Service) Ping(target string, count int) PingResult {
	target = strings.TrimSpace(target)
	if count <= 0 {
		count = 4
	}
	if count > 60 {
		count = 60
	}
	res := PingResult{Target: target, Sent: count, RTTs: []float64{}}
	for i := 0; i < count; i++ {
		ms, ok := pingOnce(target, 1000*time.Millisecond)
		if ok {
			res.Received++
			res.RTTs = append(res.RTTs, float64(ms))
		}
		if i < count-1 {
			time.Sleep(200 * time.Millisecond)
		}
	}
	if res.Sent > 0 {
		res.LossPct = 100 * float64(res.Sent-res.Received) / float64(res.Sent)
	}
	if len(res.RTTs) > 0 {
		res.MinMs, res.MaxMs = res.RTTs[0], res.RTTs[0]
		sum := 0.0
		for _, v := range res.RTTs {
			sum += v
			if v < res.MinMs {
				res.MinMs = v
			}
			if v > res.MaxMs {
				res.MaxMs = v
			}
		}
		res.AvgMs = sum / float64(len(res.RTTs))
		if len(res.RTTs) > 1 {
			j := 0.0
			for i := 1; i < len(res.RTTs); i++ {
				d := res.RTTs[i] - res.RTTs[i-1]
				if d < 0 {
					d = -d
				}
				j += d
			}
			res.JitterMs = j / float64(len(res.RTTs)-1)
		}
	}
	return res
}

var ipRe = regexp.MustCompile(`\d{1,3}(?:\.\d{1,3}){3}`)
var hopRe = regexp.MustCompile(`^\s*(\d+)\s+(.*)$`)
var rttRe = regexp.MustCompile(`(<\s*1|\d+)\s*(?:ms|毫秒)`)

// Tracert runs the OS traceroute with default limits and 归属地 enrichment.
func (s *Service) Tracert(target string) TracertResult {
	return s.TracertEx(target, 30, 800, true)
}

// TracertEx runs `tracert -d` with caller limits, parses per-hop RTT samples
// and (optionally) enriches each public hop with 归属地/ISP/AS.
func (s *Service) TracertEx(target string, maxHops, timeoutMs int, geo bool) TracertResult {
	target = strings.TrimSpace(target)
	out := TracertResult{Target: target, Hops: []TracertHop{}, GeoOn: geo}
	if target == "" {
		return out
	}
	if maxHops <= 0 || maxHops > 64 {
		maxHops = 30
	}
	if timeoutMs < 100 || timeoutMs > 10000 {
		timeoutMs = 800
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(maxHops*3+15)*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "tracert", "-d", "-h", strconv.Itoa(maxHops), "-w", strconv.Itoa(timeoutMs), target)
	} else {
		cmd = exec.CommandContext(ctx, "traceroute", "-n", "-m", strconv.Itoa(maxHops), "-w", "1", target)
	}
	hideConsole(cmd)
	b, _ := cmd.CombinedOutput()
	text := decodeBytes(b)
	out.Output = text
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		m := hopRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		ttl, _ := strconv.Atoi(m[1])
		rest := m[2]
		h := TracertHop{TTL: ttl, IP: ipRe.FindString(rest), Text: strings.TrimSpace(rest), RTTs: []float64{}}
		for _, sm := range rttRe.FindAllStringSubmatch(rest, -1) {
			v := strings.ReplaceAll(sm[1], " ", "")
			if v == "<1" {
				h.RTTs = append(h.RTTs, 0.5)
				continue
			}
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				h.RTTs = append(h.RTTs, f)
			}
		}
		if len(h.RTTs) > 0 {
			tot := 0.0
			for _, v := range h.RTTs {
				tot += v
			}
			h.AvgMs = tot / float64(len(h.RTTs))
		}
		h.Timeout = h.IP == "" && strings.Contains(rest, "*")
		if h.Timeout {
			out.LossHops++
		}
		out.Hops = append(out.Hops, h)
	}
	if n := len(out.Hops); n > 0 {
		last := out.Hops[n-1]
		out.Reached = last.IP != "" && !last.Timeout
		for i := n - 1; i >= 0; i-- {
			if out.Hops[i].AvgMs > 0 {
				out.EndMs = out.Hops[i].AvgMs
				break
			}
		}
	}
	if geo {
		s.enrichHopsGeo(out.Hops)
	}
	return out
}

// IPCheck probes an IP with ping + SendARP: online + MAC (same-subnet).
func (s *Service) IPCheck(ip string) IPCheckResult {
	ip = strings.TrimSpace(ip)
	r := IPCheckResult{IP: ip}
	if ip == "" {
		return r
	}
	if ms, ok := pingOnce(ip, 1000*time.Millisecond); ok {
		r.Online = true
		r.RTTMs = ms
	}
	if mac, err := sendARP(ip); err == nil && mac != "" {
		r.MAC = mac
		if !r.Online {
			r.Note = "ARP 有应答但 Ping 不通（可能禁 Ping）"
		}
	} else if r.Online {
		r.Note = "Ping 通但未拿到 ARP（可能跨网段）"
	}
	if !r.Online && r.MAC == "" {
		r.Note = "无应答（可能离线或跨网段）"
	}
	return r
}

// Sessions counts current TCP/UDP sessions via `netstat -ano`.
func (s *Service) Sessions() SessionStats {
	out, _ := exec.Command("netstat", "-ano").Output()
	text := decodeBytes(out)
	var st SessionStats
	pids := map[string]struct{}{}
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		proto := strings.ToUpper(f[0])
		if proto != "TCP" && proto != "UDP" {
			continue
		}
		st.Total++
		if proto == "UDP" {
			st.UDP++
		} else if len(f) >= 4 {
			switch strings.ToUpper(f[3]) {
			case "ESTABLISHED":
				st.Established++
			case "LISTENING":
				st.Listen++
			case "TIME_WAIT":
				st.TimeWait++
			case "CLOSE_WAIT":
				st.CloseWait++
			}
		}
		pid := f[len(f)-1]
		if pid != "" {
			pids[pid] = struct{}{}
		}
	}
	st.UniquePIDs = len(pids)
	return st
}

// Wifi reads the current wireless interface via `netsh wlan show interfaces`.
func (s *Service) Wifi() WifiInfo {
	if runtime.GOOS != "windows" {
		return WifiInfo{}
	}
	out, err := exec.Command("netsh", "wlan", "show", "interfaces").Output()
	if err != nil {
		return WifiInfo{}
	}
	text := decodeBytes(out)
	info := WifiInfo{Raw: text}
	for _, line := range strings.Split(text, "\n") {
		parts := strings.SplitN(strings.TrimSpace(strings.TrimRight(line, "\r")), ":", 2)
		if len(parts) != 2 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(parts[0]))
		v := strings.TrimSpace(parts[1])
		switch {
		case k == "ssid" || k == "ssid 名称" || k == "名称":
			if info.SSID == "" {
				info.SSID = v
			}
		case k == "bssid":
			info.BSSID = v
		case k == "signal" || k == "信号":
			info.Signal = v
		case k == "state" || k == "状态":
			info.State = v
		case k == "radio type" || k == "无线电类型":
			info.RadioType = v
		}
	}
	return info
}

// Speedtest downloads url for up to ~6 seconds and measures throughput.
func (s *Service) Speedtest(url string) SpeedResult {
	url = strings.TrimSpace(url)
	r := SpeedResult{URL: url}
	if url == "" {
		return r
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		r.ErrorMsg = err.Error()
		return r
	}
	client := &http.Client{}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		r.ErrorMsg = err.Error()
		return r
	}
	defer resp.Body.Close()
	buf := make([]byte, 256*1024)
	var n int64
	for {
		k, rerr := resp.Body.Read(buf)
		n += int64(k)
		if rerr != nil {
			break
		}
	}
	el := time.Since(start).Seconds()
	r.Bytes = n
	r.Seconds = el
	if el > 0 {
		r.MBps = float64(n) * 8 / el / 1e6
	}
	return r
}

// decodeBytes converts console output (possibly GBK on Chinese Windows) to
// UTF-8 text best-effort.
func decodeBytes(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	if s, err := simplifiedchinese.GBK.NewDecoder().Bytes(b); err == nil {
		return string(s)
	}
	return string(b)
}