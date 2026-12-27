package netops

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

// SessionSample is one point of the success/fail curve during a session ramp test.
type SessionSample struct {
	AtMs    int64 `json:"atMs"`
	Success int   `json:"success"`
	Fail    int   `json:"fail"`
}

// SessionState is the live state of a session ramp (V9.2 会话测试) job.
type SessionState struct {
	ID         string          `json:"id"`
	Target     string          `json:"target"`
	Server     string          `json:"server"` // 主服务器 / 备用服务器
	DelayMs    int             `json:"delayMs"`
	Threads    int             `json:"threads"`
	MaxConn    int             `json:"maxConn"`
	FailLimit  int             `json:"failLimit"`
	Running    bool            `json:"running"`
	Stopped    bool            `json:"stopped"`
	Success    int             `json:"success"`
	Fail       int             `json:"fail"`
	Peak       int             `json:"peak"`
	Released   int             `json:"released"`
	StopReason string          `json:"stopReason"`
	ElapsedS   float64         `json:"elapsedS"`
	Samples    []SessionSample `json:"samples"`
	Lines      []string        `json:"lines"`
}

type sessionJob struct {
	mu    sync.Mutex
	st    SessionState
	stop  chan struct{}
	conns []net.Conn
	start time.Time
}

var sessionReg = newJobRegistry[*sessionJob]("session", func(j *sessionJob) {
	if j != nil {
		closeStop(j.stop)
	}
})

// SessionStart launches a V9.2-style session ramp test: every delayMs each
// worker dials target once. Successful connections are held (counted toward
// 并发峰值) until the test ends, then all released and counted (已释放 N).
// Stops on maxConn, failLimit, user stop or the 120s guard.
func (s *Service) SessionStart(target, server string, delayMs, threads, maxConn, failLimit int) string {
	target = strings.TrimSpace(target)
	if target == "" {
		target = "127.0.0.1:80"
	}
	if server == "" {
		server = "主服务器"
	}
	if delayMs <= 0 {
		delayMs = 100
	}
	if threads <= 0 || threads > 64 {
		threads = 10
	}
	if maxConn <= 0 {
		maxConn = 10000
	}
	if maxConn > 10000 {
		maxConn = 10000
	}
	if failLimit <= 0 {
		failLimit = 100
	}
	id := sessionReg.nextID()
	j := &sessionJob{stop: make(chan struct{})}
	j.st = SessionState{
		ID: id, Target: target, Server: server, DelayMs: delayMs, Threads: threads,
		MaxConn: maxConn, FailLimit: failLimit, Running: true,
		Samples: []SessionSample{}, Lines: []string{},
	}
	j.start = time.Now()
	j.logf("开始测试 · %s · %s · %d 线程 · 延迟 %dms · 最大连接 %d · 失败上限 %d",
		server, target, threads, delayMs, maxConn, failLimit)
	sessionReg.put(id, j)
	go j.run()
	return id
}

func (s *Service) SessionStatus(id string) SessionState {
	j := sessionReg.get(id)
	if j == nil {
		return SessionState{ID: id, Samples: []SessionSample{}, Lines: []string{}}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	st := j.st
	st.Samples = append([]SessionSample{}, j.st.Samples...)
	st.Lines = append([]string{}, j.st.Lines...)
	return st
}

func (s *Service) SessionStop(id string) { sessionReg.stop(id) }

func (j *sessionJob) logf(format string, a ...any) {
	j.mu.Lock()
	j.st.Lines = append(j.st.Lines, fmt.Sprintf(format, a...))
	if len(j.st.Lines) > 400 {
		j.st.Lines = j.st.Lines[len(j.st.Lines)-400:]
	}
	j.mu.Unlock()
}

func (j *sessionJob) releaseAll() {
	j.mu.Lock()
	for _, c := range j.conns {
		_ = c.Close()
		j.st.Released++
	}
	j.conns = nil
	j.mu.Unlock()
}

func (j *sessionJob) finish(reason string) {
	j.mu.Lock()
	if j.st.Stopped {
		j.mu.Unlock()
		return
	}
	j.st.Stopped = true
	j.mu.Unlock()
	j.releaseAll()
	j.mu.Lock()
	j.st.Running = false
	j.st.Stopped = true
	j.st.StopReason = reason
	j.st.ElapsedS = time.Since(j.start).Seconds()
	j.mu.Unlock()
	j.logf("结束 · %s · 成功 %d · 失败 %d · 已释放 %d", reason, j.st.Success, j.st.Fail, j.st.Released)
	sessionReg.cleanup(j.st.ID, j)
}

func (j *sessionJob) run() {
	defer j.finish("已达最大连接")
	var wg sync.WaitGroup
	stopAt := time.Now().Add(120 * time.Second)
	sample := time.NewTicker(400 * time.Millisecond)
	defer sample.Stop()
	go func() {
		for range sample.C {
			j.mu.Lock()
			j.st.Samples = append(j.st.Samples, SessionSample{
				AtMs: time.Since(j.start).Milliseconds(), Success: j.st.Success, Fail: j.st.Fail,
			})
			if len(j.st.Samples) > 300 {
				j.st.Samples = j.st.Samples[len(j.st.Samples)-300:]
			}
			j.mu.Unlock()
		}
	}()
	for i := 0; i < j.st.Threads; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-j.stop:
					return
				default:
				}
				if time.Now().After(stopAt) {
					return
				}
				j.mu.Lock()
				done := j.st.Success >= j.st.MaxConn || j.st.Fail >= j.st.FailLimit
				j.mu.Unlock()
				if done {
					return
				}
				c, err := net.DialTimeout("tcp", j.st.Target, 1500*time.Millisecond)
				if err != nil {
					j.mu.Lock()
					j.st.Fail++
					j.mu.Unlock()
				} else {
					j.mu.Lock()
					j.st.Success++
					n := len(j.conns) + 1
					j.conns = append(j.conns, c)
					if n > j.st.Peak {
						j.st.Peak = n
					}
					j.mu.Unlock()
					j.logf("连接成功 #%d (存活 %d)", j.st.Success, n)
				}
				select {
				case <-j.stop:
					return
				case <-time.After(time.Duration(j.st.DelayMs) * time.Millisecond):
				}
			}
		}()
	}
	wg.Wait()
	// 失败达到上限也记为结束原因；若提前手动停止/超时则覆盖。
	j.mu.Lock()
	failLimited := j.st.Fail >= j.st.FailLimit
	j.mu.Unlock()
	select {
	case <-j.stop:
		j.finish("已停止（手动）")
	case <-time.After(100 * time.Millisecond):
		if failLimited {
			j.finish("失败达到上限后停止")
		} else if time.Now().After(stopAt) {
			j.finish("达到时长上限")
		}
	}
}
