package netops

import (
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"
)

// PingSample is one echo result.
type PingSample struct {
	Seq   int   `json:"seq"`
	RTTMs int64 `json:"rttMs"`
	OK    bool  `json:"ok"`
}

// PingState is the live state of a ping job.
type PingState struct {
	ID        string       `json:"id"`
	Target    string       `json:"target"`
	Mode      string       `json:"mode"`
	Count     int          `json:"count"`
	Sent      int          `json:"sent"`
	Received  int          `json:"received"`
	LossPct   float64      `json:"lossPct"`
	MinMs     float64      `json:"minMs"`
	MaxMs     float64      `json:"maxMs"`
	AvgMs     float64      `json:"avgMs"`
	JitterMs  float64      `json:"jitterMs"`
	Running   bool         `json:"running"`
	ElapsedMs int64        `json:"elapsedMs"`
	Samples   []PingSample `json:"samples"`
	Log       []string     `json:"log"`
}

type pingJob struct {
	mu    sync.Mutex
	state PingState
	stop  chan struct{}
}

var (
	pingJobsMu sync.Mutex
	pingJobs   = map[string]*pingJob{}
	pingSeq    int
)

const finishedJobRetention = 10 * time.Minute

func scheduleJobCleanup(fn func()) { time.AfterFunc(finishedJobRetention, fn) }

// StartPing launches a live ping job. count<=0 means continuous until stopped.
// tcpPort>0 switches to TCP-connect ping. sizeBytes sets ICMP payload size.
func (s *Service) StartPing(target string, count, intervalMs, timeoutMs, sizeBytes, tcpPort int) string {
	if intervalMs <= 0 {
		intervalMs = 1000
	}
	if timeoutMs <= 0 {
		timeoutMs = 3000
	}
	if sizeBytes <= 0 {
		sizeBytes = 32
	}
	pingSeq++
	id := fmt.Sprintf("ping-%d-%d", time.Now().UnixMilli(), pingSeq)
	mode := "icmp"
	if tcpPort > 0 {
		mode = "tcp"
	}
	j := &pingJob{stop: make(chan struct{})}
	j.state = PingState{ID: id, Target: target, Mode: mode, Count: count, Running: true, Samples: []PingSample{}, Log: []string{}}
	pingJobsMu.Lock()
	pingJobs[id] = j
	pingJobsMu.Unlock()
	go j.run(target, count, intervalMs, timeoutMs, sizeBytes, tcpPort)
	return id
}

func (s *Service) PingStatus(id string) PingState {
	pingJobsMu.Lock()
	j := pingJobs[id]
	pingJobsMu.Unlock()
	if j == nil {
		return PingState{ID: id}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	st := j.state
	st.Samples = append([]PingSample{}, j.state.Samples...)
	st.Log = append([]string{}, j.state.Log...)
	return st
}

func (s *Service) PingStop(id string) {
	pingJobsMu.Lock()
	j := pingJobs[id]
	pingJobsMu.Unlock()
	if j != nil {
		select {
		case <-j.stop:
		default:
			close(j.stop)
		}
	}
}

func (j *pingJob) run(target string, count, intervalMs, timeoutMs, sizeBytes, tcpPort int) {
	start := time.Now()
	j.logf("开始 Ping %s  次数=%d  包大小=%dB  超时=%dms", target, count, sizeBytes, timeoutMs)
	to := time.Duration(timeoutMs) * time.Millisecond
	var lastRTT float64
	var jitterSum float64
	var jitterN int
	for i := 1; ; i++ {
		if count > 0 && i > count {
			break
		}
		select {
		case <-j.stop:
			j.finish(start)
			return
		default:
		}
		var rtt int64
		var ok bool
		if tcpPort > 0 {
			t0 := time.Now()
			c, err := net.DialTimeout("tcp", net.JoinHostPort(target, strconv.Itoa(tcpPort)), to)
			if err == nil {
				c.Close()
				ok = true
				rtt = time.Since(t0).Milliseconds()
			}
		} else {
			rtt, ok = pingOnceSize(target, to, sizeBytes)
		}
		j.mu.Lock()
		j.state.Sent++
		smp := PingSample{Seq: i, RTTMs: rtt, OK: ok}
		j.state.Samples = append(j.state.Samples, smp)
		if len(j.state.Samples) > 600 {
			j.state.Samples = j.state.Samples[len(j.state.Samples)-600:]
		}
		if ok {
			j.state.Received++
			f := float64(rtt)
			if j.state.Received == 1 {
				j.state.MinMs, j.state.MaxMs = f, f
			} else {
				if f < j.state.MinMs {
					j.state.MinMs = f
				}
				if f > j.state.MaxMs {
					j.state.MaxMs = f
				}
				jitterSum += abs(f - lastRTT)
				jitterN++
			}
			lastRTT = f
			// running average
			j.state.AvgMs += (f - j.state.AvgMs) / float64(j.state.Received)
			if jitterN > 0 {
				j.state.JitterMs = jitterSum / float64(jitterN)
			}
		}
		j.state.LossPct = 100 * float64(j.state.Sent-j.state.Received) / float64(j.state.Sent)
		j.state.ElapsedMs = time.Since(start).Milliseconds()
		j.mu.Unlock()
		if ok {
			j.logf("来自 %s 的回复: 字节=%d 时间=%dms", target, sizeBytes, rtt)
		} else {
			j.logf("请求超时 (#%d)", i)
		}
		select {
		case <-j.stop:
			j.finish(start)
			return
		case <-time.After(time.Duration(intervalMs) * time.Millisecond):
		}
	}
	j.finish(start)
}

func (j *pingJob) finish(start time.Time) {
	j.mu.Lock()
	j.state.Running = false
	j.state.ElapsedMs = time.Since(start).Milliseconds()
	j.mu.Unlock()
	j.logf("Ping 结束: 发送=%d 接收=%d 丢包=%.1f%%", j.state.Sent, j.state.Received, j.state.LossPct)
	id := j.state.ID
	scheduleJobCleanup(func() {
		pingJobsMu.Lock()
		if pingJobs[id] == j {
			delete(pingJobs, id)
		}
		pingJobsMu.Unlock()
	})
}

func (j *pingJob) logf(format string, a ...any) {
	j.mu.Lock()
	j.state.Log = append(j.state.Log, fmt.Sprintf(format, a...))
	if len(j.state.Log) > 400 {
		j.state.Log = j.state.Log[len(j.state.Log)-400:]
	}
	j.mu.Unlock()
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}
