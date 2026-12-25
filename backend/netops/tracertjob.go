package netops

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// TracertState is the live state of a streaming traceroute job. Hops appear one
// by one as the OS traceroute prints them, so the UI can draw the path while it
// is still being discovered (mirrors the reference toolkit's tracert page).
type TracertState struct {
	ID        string       `json:"id"`
	Target    string       `json:"target"`
	TargetIP  string       `json:"targetIp"`
	MaxHops   int          `json:"maxHops"`
	Fast      bool         `json:"fast"`
	Running   bool         `json:"running"`
	Stopped   bool         `json:"stopped"`
	Reached   bool         `json:"reached"`
	HopCount  int          `json:"hopCount"`
	TotalMs   float64      `json:"totalMs"`
	ElapsedMs int64        `json:"elapsedMs"`
	Hops      []TracertHop `json:"hops"`
	Lines     []string     `json:"lines"`
}

type tracertJob struct {
	mu     sync.Mutex
	state  TracertState
	cancel context.CancelFunc
}

var (
	tracertJobsMu sync.Mutex
	tracertJobs   = map[string]*tracertJob{}
	tracertSeq    int
)

// TracertStart launches a live traceroute. fast=true is `tracert -d` (no reverse
// DNS); fast=false lets the OS resolve hostnames. geo enriches each public hop
// with 归属地/运营商 as soon as that hop is parsed.
func (s *Service) TracertStart(target string, maxHops, timeoutMs int, fast, geo bool) string {
	target = strings.TrimSpace(target)
	if maxHops <= 0 || maxHops > 64 {
		maxHops = 30
	}
	if timeoutMs < 100 || timeoutMs > 10000 {
		timeoutMs = 800
	}
	tracertSeq++
	id := fmt.Sprintf("tracert-%d-%d", time.Now().UnixMilli(), tracertSeq)
	j := &tracertJob{}
	j.state = TracertState{
		ID: id, Target: target, MaxHops: maxHops, Fast: fast, Running: true,
		Hops: []TracertHop{}, Lines: []string{},
	}
	tracertJobsMu.Lock()
	tracertJobs[id] = j
	tracertJobsMu.Unlock()
	go j.run(s, target, maxHops, timeoutMs, fast, geo)
	return id
}

func (s *Service) TracertStatus(id string) TracertState {
	tracertJobsMu.Lock()
	j := tracertJobs[id]
	tracertJobsMu.Unlock()
	if j == nil {
		return TracertState{ID: id, Hops: []TracertHop{}, Lines: []string{}}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	st := j.state
	st.Hops = append([]TracertHop{}, j.state.Hops...)
	st.Lines = append([]string{}, j.state.Lines...)
	return st
}

func (s *Service) TracertStop(id string) {
	tracertJobsMu.Lock()
	j := tracertJobs[id]
	tracertJobsMu.Unlock()
	if j != nil && j.cancel != nil {
		j.cancel()
	}
}

func (j *tracertJob) run(s *Service, target string, maxHops, timeoutMs int, fast, geo bool) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(maxHops*4+20)*time.Second)
	j.mu.Lock()
	j.cancel = cancel
	j.mu.Unlock()
	defer cancel()

	if ips, err := net.LookupIP(target); err == nil && len(ips) > 0 {
		j.mu.Lock()
		j.state.TargetIP = ips[0].String()
		j.mu.Unlock()
	}

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		args := []string{"-h", strconv.Itoa(maxHops), "-w", strconv.Itoa(timeoutMs)}
		if fast {
			args = append(args, "-d")
		}
		args = append(args, target)
		cmd = exec.CommandContext(ctx, "tracert", args...)
	} else {
		args := []string{"-m", strconv.Itoa(maxHops), "-w", "1"}
		if fast {
			args = append(args, "-n")
		}
		args = append(args, target)
		cmd = exec.CommandContext(ctx, "traceroute", args...)
	}
	hideConsole(cmd)
	w := &tracertLineWriter{fn: func(line string) { j.onLine(s, line, geo, start) }}
	cmd.Stdout = w
	cmd.Stderr = w
	j.logf("开始追踪 %s · 最大跳数 %d · %s", target, maxHops, map[bool]string{true: "快速 tracert -d", false: "解析主机名"}[fast])
	err := cmd.Run()
	w.flush()

	j.mu.Lock()
	j.state.Running = false
	j.state.Stopped = ctx.Err() == context.Canceled
	j.state.ElapsedMs = time.Since(start).Milliseconds()
	if n := len(j.state.Hops); n > 0 {
		for i := n - 1; i >= 0; i-- {
			if j.state.Hops[i].AvgMs > 0 {
				j.state.TotalMs = j.state.Hops[i].AvgMs
				break
			}
		}
	}
	reached, stopped, hops := j.state.Reached, j.state.Stopped, len(j.state.Hops)
	j.mu.Unlock()
	if err != nil && !stopped {
		j.logf("追踪进程结束：%v", err)
	}
	j.logf("追踪结束 · 跳数 %d · %s", hops, map[bool]string{true: "已到达", false: "未到达"}[reached])
	id := j.state.ID
	scheduleJobCleanup(func() {
		tracertJobsMu.Lock()
		if tracertJobs[id] == j {
			delete(tracertJobs, id)
		}
		tracertJobsMu.Unlock()
	})
}

// onLine parses one traceroute output line and publishes the hop immediately.
func (j *tracertJob) onLine(s *Service, line string, geo bool, start time.Time) {
	j.mu.Lock()
	j.state.Lines = append(j.state.Lines, line)
	if len(j.state.Lines) > 400 {
		j.state.Lines = j.state.Lines[len(j.state.Lines)-400:]
	}
	j.state.ElapsedMs = time.Since(start).Milliseconds()
	m := hopRe.FindStringSubmatch(line)
	if m == nil {
		j.mu.Unlock()
		return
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
	// hostname: `router.local [192.168.1.1]` (only when not running with -d).
	// The prefix also carries the three RTT tokens, so strip those first.
	if h.IP != "" {
		if i := strings.Index(rest, "["+h.IP+"]"); i > 0 {
			h.Hostname = strings.TrimSpace(rttRe.ReplaceAllString(rest[:i], ""))
		}
	}
	idx := -1
	for i := range j.state.Hops {
		if j.state.Hops[i].TTL == ttl {
			idx = i
			break
		}
	}
	if idx >= 0 {
		h.Geo, h.ISP, h.AS = j.state.Hops[idx].Geo, j.state.Hops[idx].ISP, j.state.Hops[idx].AS
		j.state.Hops[idx] = h
	} else {
		j.state.Hops = append(j.state.Hops, h)
		idx = len(j.state.Hops) - 1
	}
	j.state.HopCount = len(j.state.Hops)
	if h.AvgMs > 0 {
		j.state.TotalMs = h.AvgMs
	}
	if h.IP != "" && j.state.TargetIP != "" && h.IP == j.state.TargetIP {
		j.state.Reached = true
	}
	j.mu.Unlock()

	if geo && h.IP != "" {
		go func(ttl int, ip string) {
			g := s.Geo(ip)
			j.mu.Lock()
			for i := range j.state.Hops {
				if j.state.Hops[i].TTL == ttl {
					j.state.Hops[i].Geo = g.Label
					j.state.Hops[i].ISP = g.ISP
					j.state.Hops[i].AS = g.AS
					if g.Label == "" && g.Note != "" {
						j.state.Hops[i].Geo = g.Note
					}
					break
				}
			}
			j.mu.Unlock()
		}(ttl, h.IP)
	}
}

func (j *tracertJob) logf(format string, a ...any) {
	j.mu.Lock()
	j.state.Lines = append(j.state.Lines, fmt.Sprintf(format, a...))
	if len(j.state.Lines) > 400 {
		j.state.Lines = j.state.Lines[len(j.state.Lines)-400:]
	}
	j.mu.Unlock()
}

// tracertLineWriter splits the process output into lines as it arrives.
type tracertLineWriter struct {
	mu  sync.Mutex
	buf []byte
	fn  func(string)
}

func (w *tracertLineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		raw := w.buf[:i]
		w.buf = w.buf[i+1:]
		line := strings.TrimRight(decodeBytes(raw), "\r")
		if strings.TrimSpace(line) != "" {
			w.fn(line)
		}
	}
	return len(p), nil
}

func (w *tracertLineWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.buf) > 0 {
		line := strings.TrimSpace(decodeBytes(w.buf))
		w.buf = nil
		if line != "" {
			w.fn(line)
		}
	}
}
