package netops

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os/exec"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// LanSample is one throughput observation for the LAN test.
type LanSample struct {
	AtMs     int64   `json:"atMs"`
	DownMbps float64 `json:"downMbps"`
	UpMbps   float64 `json:"upMbps"`
}

// LanState is the live state of a LAN speed test (client side).
type LanState struct {
	ID           string      `json:"id"`
	Target       string      `json:"target"`
	Port         int         `json:"port"`
	Engine       string      `json:"engine"`
	Mode         string      `json:"mode"`
	Running      bool        `json:"running"`
	Stopped      bool        `json:"stopped"`
	Ok           bool        `json:"ok"`
	DownloadMbps float64     `json:"downloadMbps"`
	UploadMbps   float64     `json:"uploadMbps"`
	ElapsedS     float64     `json:"elapsedS"`
	Samples      []LanSample `json:"samples"`
	Lines        []string    `json:"lines"`
	Error        string      `json:"error,omitempty"`
}

// LanServerState describes a running built-in test server.
type LanServerState struct {
	ID       string   `json:"id"`
	Bind     string   `json:"bind"`
	Port     int      `json:"port"`
	Engine   string   `json:"engine"`
	Running  bool     `json:"running"`
	Requests int      `json:"requests"`
	Lines    []string `json:"lines"`
	Error    string   `json:"error,omitempty"`
}

type lanJob struct {
	mu     sync.Mutex
	st     LanState
	cancel context.CancelFunc
	down   int64
	up     int64
}

type lanServer struct {
	mu       sync.Mutex
	st       LanServerState
	ln       net.Listener
	udp      *net.UDPConn
	cancel   context.CancelFunc
	requests int64
}

var (
	lanJobsMu    sync.Mutex
	lanJobs      = map[string]*lanJob{}
	lanSeq       int
	lanServersMu sync.Mutex
	lanServers   = map[string]*lanServer{}
	lanSrvSeq    int
)

// LanEngineReport says whether iperf3 is available on this machine.
func (s *Service) LanEngineReport() map[string]string {
	m := map[string]string{"tcp": "内置", "udp": "内置"}
	if p, err := exec.LookPath("iperf3"); err == nil {
		m["iperf3"] = p
	} else {
		m["iperf3"] = ""
	}
	return m
}

// LanServerStart starts a built-in TCP/UDP test server (or iperf3 -s).
func (s *Service) LanServerStart(bind string, port int, engine string) string {
	if bind == "" {
		bind = "0.0.0.0"
	}
	if port <= 0 || port > 65535 {
		port = 9527
	}
	if engine == "" {
		engine = "tcp"
	}
	lanSrvSeq++
	id := fmt.Sprintf("lansrv-%d-%d", time.Now().UnixMilli(), lanSrvSeq)
	sv := &lanServer{}
	sv.st = LanServerState{ID: id, Bind: bind, Port: port, Engine: engine, Running: true, Lines: []string{}}
	lanServersMu.Lock()
	lanServers[id] = sv
	lanServersMu.Unlock()
	go sv.run(bind, port, engine)
	return id
}

func (s *Service) LanServerStatus(id string) LanServerState {
	lanServersMu.Lock()
	sv := lanServers[id]
	lanServersMu.Unlock()
	if sv == nil {
		return LanServerState{ID: id, Lines: []string{}}
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	st := sv.st
	st.Requests = int(atomic.LoadInt64(&sv.requests))
	st.Lines = append([]string{}, sv.st.Lines...)
	return st
}

func (s *Service) LanServerStop(id string) {
	lanServersMu.Lock()
	sv := lanServers[id]
	lanServersMu.Unlock()
	if sv == nil {
		return
	}
	if sv.cancel != nil {
		sv.cancel()
	}
	if sv.ln != nil {
		sv.ln.Close()
	}
	if sv.udp != nil {
		sv.udp.Close()
	}
	sv.mu.Lock()
	sv.st.Running = false
	sv.st.Lines = append(sv.st.Lines, "服务端已停止")
	sv.mu.Unlock()
}

func (sv *lanServer) logf(format string, a ...any) {
	sv.mu.Lock()
	sv.st.Lines = append(sv.st.Lines, fmt.Sprintf(format, a...))
	if len(sv.st.Lines) > 200 {
		sv.st.Lines = sv.st.Lines[len(sv.st.Lines)-200:]
	}
	sv.mu.Unlock()
}

func (sv *lanServer) run(bind string, port int, engine string) {
	id := sv.st.ID
	defer func() {
		scheduleJobCleanup(func() {
			lanServersMu.Lock()
			if lanServers[id] == sv {
				delete(lanServers, id)
			}
			lanServersMu.Unlock()
		})
	}()
	ctx, cancel := context.WithCancel(context.Background())
	sv.mu.Lock()
	sv.cancel = cancel
	sv.mu.Unlock()
	defer cancel()

	if engine == "iperf3" {
		p, err := exec.LookPath("iperf3")
		if err != nil {
			sv.mu.Lock()
			sv.st.Running = false
			sv.st.Error = "未检测到 iperf3，请安装或改用内置 TCP/UDP"
			sv.mu.Unlock()
			return
		}
		cmd := exec.CommandContext(ctx, p, "-s", "-p", strconv.Itoa(port))
		hideConsole(cmd)
		sv.logf("iperf3 -s -p %d", port)
		if out, err := cmd.CombinedOutput(); err != nil && ctx.Err() == nil {
			sv.logf("iperf3 退出：%v %s", err, string(out))
		}
		sv.mu.Lock()
		sv.st.Running = false
		sv.mu.Unlock()
		return
	}

	addr := net.JoinHostPort(bind, strconv.Itoa(port))
	if engine == "udp" {
		ua, err := net.ResolveUDPAddr("udp", addr)
		if err != nil {
			sv.fail(err)
			return
		}
		c, err := net.ListenUDP("udp", ua)
		if err != nil {
			sv.fail(err)
			return
		}
		sv.mu.Lock()
		sv.udp = c
		sv.mu.Unlock()
		sv.logf("UDP 服务端已启动 → %s:%d", bind, port)
		buf := make([]byte, 65536)
		for {
			if ctx.Err() != nil {
				return
			}
			_ = c.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
			n, raddr, err := c.ReadFromUDP(buf)
			if err != nil {
				continue
			}
			if n >= 1 && buf[0] == 'D' {
				atomic.AddInt64(&sv.requests, 1)
				sv.logf("下载请求来自 %s", raddr.String())
				go sv.udpFlood(ctx, c, raddr)
			} else if n >= 1 && buf[0] == 'U' {
				atomic.AddInt64(&sv.requests, 1)
				sv.logf("上传数据来自 %s（%d B 首包）", raddr.String(), n)
			}
		}
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		sv.fail(err)
		return
	}
	sv.mu.Lock()
	sv.ln = ln
	sv.mu.Unlock()
	sv.logf("TCP 服务端已启动 → %s:%d", bind, port)
	for {
		if ctx.Err() != nil {
			return
		}
		_ = ln.(*net.TCPListener).SetDeadline(time.Now().Add(500 * time.Millisecond))
		c, err := ln.Accept()
		if err != nil {
			continue
		}
		atomic.AddInt64(&sv.requests, 1)
		go sv.handle(ctx, c)
	}
}

func (sv *lanServer) fail(err error) {
	sv.mu.Lock()
	sv.st.Running = false
	sv.st.Error = err.Error()
	sv.mu.Unlock()
	sv.logf("启动失败：%v", err)
}

func (sv *lanServer) handle(ctx context.Context, c net.Conn) {
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	hdr := make([]byte, 1)
	if _, err := io.ReadFull(c, hdr); err != nil {
		return
	}
	sv.logf("连接 %s 方向=%c", c.RemoteAddr().String(), hdr[0])
	_ = c.SetDeadline(time.Time{})
	if hdr[0] == 'D' {
		buf := make([]byte, 64<<10)
		for {
			if ctx.Err() != nil {
				return
			}
			if _, err := c.Write(buf); err != nil {
				return
			}
		}
	}
	_, _ = io.Copy(io.Discard, c)
}

func (sv *lanServer) udpFlood(ctx context.Context, c *net.UDPConn, raddr *net.UDPAddr) {
	buf := make([]byte, 1400)
	deadline := time.Now().Add(12 * time.Second)
	for {
		if ctx.Err() != nil || time.Now().After(deadline) {
			return
		}
		if _, err := c.WriteToUDP(buf, raddr); err != nil {
			return
		}
	}
}

// LanSpeedStart runs the client side. mode: down / up / both.
func (s *Service) LanSpeedStart(target string, port, durationS, streams int, mode, engine string) string {
	if port <= 0 {
		port = 9527
	}
	if durationS <= 0 || durationS > 60 {
		durationS = 8
	}
	if streams <= 0 || streams > 8 {
		streams = 4
	}
	switch mode {
	case "", "down", "download":
		mode = "down"
	case "up", "upload":
		mode = "up"
	case "both", "bidirectional":
		mode = "both"
	default:
		mode = "down"
	}
	if engine == "" {
		engine = "tcp"
	}
	lanSeq++
	id := fmt.Sprintf("lan-%d-%d", time.Now().UnixMilli(), lanSeq)
	j := &lanJob{}
	j.st = LanState{ID: id, Target: target, Port: port, Engine: engine, Mode: mode, Running: true, Samples: []LanSample{}, Lines: []string{}}
	lanJobsMu.Lock()
	lanJobs[id] = j
	lanJobsMu.Unlock()
	go j.run(target, port, durationS, streams, mode, engine)
	return id
}

func (s *Service) LanSpeedStatus(id string) LanState {
	lanJobsMu.Lock()
	j := lanJobs[id]
	lanJobsMu.Unlock()
	if j == nil {
		return LanState{ID: id, Samples: []LanSample{}, Lines: []string{}}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	st := j.st
	st.Samples = append([]LanSample{}, j.st.Samples...)
	st.Lines = append([]string{}, j.st.Lines...)
	return st
}

func (s *Service) LanSpeedStop(id string) {
	lanJobsMu.Lock()
	j := lanJobs[id]
	lanJobsMu.Unlock()
	if j != nil && j.cancel != nil {
		j.cancel()
	}
}

func (j *lanJob) logf(format string, a ...any) {
	j.mu.Lock()
	j.st.Lines = append(j.st.Lines, fmt.Sprintf(format, a...))
	if len(j.st.Lines) > 200 {
		j.st.Lines = j.st.Lines[len(j.st.Lines)-200:]
	}
	j.mu.Unlock()
}

func (j *lanJob) run(target string, port, durationS, streams int, mode, engine string) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(durationS+15)*time.Second)
	j.mu.Lock()
	j.cancel = cancel
	j.mu.Unlock()
	defer cancel()
	j.logf("目标 %s:%d · 引擎 %s · 模式 %s · %ds · %d 流", target, port, engine, mode, durationS, streams)

	if engine == "iperf3" {
		j.runIperf3(ctx, target, port, durationS, streams, mode, start)
		return
	}
	if engine == "udp" {
		j.runUDP(ctx, target, port, durationS, mode, start)
		return
	}

	var wg sync.WaitGroup
	if mode == "down" || mode == "both" {
		for i := 0; i < streams; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c, err := net.DialTimeout("tcp", net.JoinHostPort(target, strconv.Itoa(port)), 3*time.Second)
				if err != nil {
					j.logf("连接失败：%v", err)
					return
				}
				defer c.Close()
				if _, err := c.Write([]byte{'D'}); err != nil {
					return
				}
				buf := make([]byte, 64<<10)
				deadline := time.Now().Add(time.Duration(durationS) * time.Second)
				for time.Now().Before(deadline) && ctx.Err() == nil {
					_ = c.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
					n, err := c.Read(buf)
					if n > 0 {
						atomic.AddInt64(&j.down, int64(n))
					}
					if err != nil {
						if ne, ok := err.(net.Error); ok && ne.Timeout() {
							continue
						}
						return
					}
				}
			}()
		}
	}
	if mode == "up" || mode == "both" {
		for i := 0; i < streams; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c, err := net.DialTimeout("tcp", net.JoinHostPort(target, strconv.Itoa(port)), 3*time.Second)
				if err != nil {
					return
				}
				defer c.Close()
				if _, err := c.Write([]byte{'U'}); err != nil {
					return
				}
				buf := make([]byte, 64<<10)
				deadline := time.Now().Add(time.Duration(durationS) * time.Second)
				for time.Now().Before(deadline) && ctx.Err() == nil {
					n, err := c.Write(buf)
					if n > 0 {
						atomic.AddInt64(&j.up, int64(n))
					}
					if err != nil {
						return
					}
				}
			}()
		}
	}

	j.sampleLoop(ctx, start, durationS, &wg)
	j.finish(start, ctx.Err() == context.Canceled)
}

func (j *lanJob) sampleLoop(ctx context.Context, start time.Time, durationS int, wg *sync.WaitGroup) {
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	var lastD, lastU int64
	var lastAt = time.Now()
	deadline := time.After(time.Duration(durationS+3) * time.Second)
loop:
	for {
		select {
		case <-done:
			break loop
		case <-ctx.Done():
			break loop
		case <-deadline:
			break loop
		case <-ticker.C:
			now := time.Now()
			d := atomic.LoadInt64(&j.down)
			u := atomic.LoadInt64(&j.up)
			dt := now.Sub(lastAt).Seconds()
			dm, um := 0.0, 0.0
			if dt > 0 {
				dm = float64(d-lastD) * 8 / 1e6 / dt
				um = float64(u-lastU) * 8 / 1e6 / dt
			}
			lastD, lastU, lastAt = d, u, now
			j.mu.Lock()
			j.st.Samples = append(j.st.Samples, LanSample{AtMs: time.Since(start).Milliseconds(), DownMbps: dm, UpMbps: um})
			if len(j.st.Samples) > 200 {
				j.st.Samples = j.st.Samples[len(j.st.Samples)-200:]
			}
			j.st.ElapsedS = time.Since(start).Seconds()
			j.mu.Unlock()
		}
	}
}

func (j *lanJob) runUDP(ctx context.Context, target string, port, durationS int, mode string, start time.Time) {
	addr, err := net.ResolveUDPAddr("udp", net.JoinHostPort(target, strconv.Itoa(port)))
	if err != nil {
		j.fail(err, start)
		return
	}
	c, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		j.fail(err, start)
		return
	}
	defer c.Close()
	var wg sync.WaitGroup
	if mode == "down" || mode == "both" {
		if _, err := c.Write([]byte{'D'}); err != nil {
			j.fail(err, start)
			return
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, 65536)
			deadline := time.Now().Add(time.Duration(durationS) * time.Second)
			for time.Now().Before(deadline) && ctx.Err() == nil {
				_ = c.SetReadDeadline(time.Now().Add(400 * time.Millisecond))
				n, err := c.Read(buf)
				if n > 0 {
					atomic.AddInt64(&j.down, int64(n))
				}
				if err != nil {
					if ne, ok := err.(net.Error); ok && ne.Timeout() {
						continue
					}
					return
				}
			}
		}()
	}
	if mode == "up" || mode == "both" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, 1400)
			buf[0] = 'U'
			deadline := time.Now().Add(time.Duration(durationS) * time.Second)
			for time.Now().Before(deadline) && ctx.Err() == nil {
				n, err := c.Write(buf)
				if n > 0 {
					atomic.AddInt64(&j.up, int64(n))
				}
				if err != nil {
					return
				}
			}
		}()
	}
	j.sampleLoop(ctx, start, durationS, &wg)
	j.finish(start, ctx.Err() == context.Canceled)
}

func (j *lanJob) runIperf3(ctx context.Context, target string, port, durationS, streams int, mode string, start time.Time) {
	p, err := exec.LookPath("iperf3")
	if err != nil {
		j.fail(fmt.Errorf("未检测到 iperf3，请安装或改用内置 TCP/UDP"), start)
		return
	}
	args := []string{"-c", target, "-p", strconv.Itoa(port), "-t", strconv.Itoa(durationS), "-P", strconv.Itoa(streams), "-J"}
	if mode == "up" {
		args = append(args, "-R")
	}
	cmd := exec.CommandContext(ctx, p, args...)
	hideConsole(cmd)
	out, err := cmd.Output()
	if err != nil {
		j.fail(fmt.Errorf("iperf3 执行失败：%v", err), start)
		return
	}
	var r struct {
		End struct {
			SumReceived struct {
				BitsPerSecond float64 `json:"bits_per_second"`
			} `json:"sum_received"`
			SumSent struct {
				BitsPerSecond float64 `json:"bits_per_second"`
			} `json:"sum_sent"`
		} `json:"end"`
	}
	if json.Unmarshal(out, &r) != nil {
		j.fail(fmt.Errorf("iperf3 输出解析失败"), start)
		return
	}
	down := r.End.SumReceived.BitsPerSecond / 1e6
	up := r.End.SumSent.BitsPerSecond / 1e6
	j.mu.Lock()
	if mode == "up" {
		j.st.UploadMbps = down
	} else {
		j.st.DownloadMbps = down
		j.st.UploadMbps = up
	}
	j.st.Ok = true
	j.st.Samples = append(j.st.Samples, LanSample{AtMs: time.Since(start).Milliseconds(), DownMbps: j.st.DownloadMbps, UpMbps: j.st.UploadMbps})
	j.mu.Unlock()
	j.logf("iperf3 完成 · 下 %.1f / 上 %.1f Mbps", j.st.DownloadMbps, j.st.UploadMbps)
	j.finish(start, false)
}

func (j *lanJob) fail(err error, start time.Time) {
	j.mu.Lock()
	j.st.Running = false
	j.st.Ok = false
	j.st.Error = err.Error()
	j.st.ElapsedS = time.Since(start).Seconds()
	j.mu.Unlock()
	j.logf("失败：%v", err)
	j.cleanup()
}

func (j *lanJob) finish(start time.Time, stopped bool) {
	secs := time.Since(start).Seconds()
	if secs <= 0 {
		secs = 0.001
	}
	d := float64(atomic.LoadInt64(&j.down)) * 8 / 1e6 / secs
	u := float64(atomic.LoadInt64(&j.up)) * 8 / 1e6 / secs
	j.mu.Lock()
	if j.st.Engine != "iperf3" {
		j.st.DownloadMbps = d
		j.st.UploadMbps = u
	}
	j.st.Running = false
	j.st.Stopped = stopped
	j.st.Ok = j.st.Error == ""
	j.st.ElapsedS = secs
	dm, um := j.st.DownloadMbps, j.st.UploadMbps
	j.mu.Unlock()
	j.logf("完成 · 上 %.1f / 下 %.1f Mbps · 耗时 %.1fs", um, dm, secs)
	j.cleanup()
}

func (j *lanJob) cleanup() {
	id := j.st.ID
	scheduleJobCleanup(func() {
		lanJobsMu.Lock()
		if lanJobs[id] == j {
			delete(lanJobs, id)
		}
		lanJobsMu.Unlock()
	})
}
