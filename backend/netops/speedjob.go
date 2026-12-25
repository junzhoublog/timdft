package netops

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// SpeedSample is one throughput observation (Mbps) at a point in time.
type SpeedSample struct {
	AtMs     int64   `json:"atMs"`
	DownMbps float64 `json:"downMbps"`
	UpMbps   float64 `json:"upMbps"`
}

// SpeedState is the live state of a WAN speed test.
type SpeedState struct {
	ID           string        `json:"id"`
	Node         string        `json:"node"`
	Server       string        `json:"server"`
	Running      bool          `json:"running"`
	Stopped      bool          `json:"stopped"`
	Phase        string        `json:"phase"`
	DownloadMbps float64       `json:"downloadMbps"`
	PeakMbps     float64       `json:"peakMbps"`
	UploadMbps   float64       `json:"uploadMbps"`
	LatencyMs    float64       `json:"latencyMs"`
	JitterMs     float64       `json:"jitterMs"`
	Quality      string        `json:"quality"`
	Grade        string        `json:"grade"`
	DownloadedMB float64       `json:"downloadedMB"`
	ElapsedS     float64       `json:"elapsedS"`
	Samples      []SpeedSample `json:"samples"`
	Lines        []string      `json:"lines"`
	Error        string        `json:"error,omitempty"`
}

// SpeedNode describes a selectable download node.
type SpeedNode struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// SpeedNodes lists the domestic-first nodes offered by the UI.
func (s *Service) SpeedNodes() []SpeedNode {
	return []SpeedNode{
		{Key: "auto", Name: "自动（优先国内节点）", URL: ""},
		{Key: "tencent", Name: "腾讯镜像", URL: "https://mirrors.cloud.tencent.com/ubuntu/ls-lR.gz"},
		{Key: "ustc", Name: "中国科学技术大学测速", URL: "https://mirrors.ustc.edu.cn/ubuntu/ls-lR.gz"},
		{Key: "aliyun", Name: "阿里云镜像", URL: "https://mirrors.aliyun.com/ubuntu/ls-lR.gz"},
		{Key: "tuna", Name: "清华镜像", URL: "https://mirrors.tuna.tsinghua.edu.cn/ubuntu/ls-lR.gz"},
	}
}

type speedJob struct {
	mu     sync.Mutex
	st     SpeedState
	cancel context.CancelFunc
	bytes  int64
	up     int64
}

var (
	speedJobsMu sync.Mutex
	speedJobs   = map[string]*speedJob{}
	speedSeq    int
)

// SpeedStart launches a WAN speed test: TCP latency/jitter, multi-stream
// download sampling, optional upload. uploadURL may be empty (upload skipped).
func (s *Service) SpeedStart(nodeKey, uploadURL string, streams int) string {
	if streams <= 0 || streams > 8 {
		streams = 4
	}
	nodes := s.SpeedNodes()
	var chosen []SpeedNode
	for _, n := range nodes {
		if n.Key == nodeKey && n.URL != "" {
			chosen = []SpeedNode{n}
			break
		}
	}
	if len(chosen) == 0 {
		// "auto" (or an unknown key) means: try every domestic node in order.
		for _, n := range nodes {
			if n.URL != "" {
				chosen = append(chosen, n)
			}
		}
	}
	speedSeq++
	id := fmt.Sprintf("speed-%d-%d", time.Now().UnixMilli(), speedSeq)
	j := &speedJob{}
	j.st = SpeedState{ID: id, Node: nodeKey, Running: true, Phase: "初始化…", Samples: []SpeedSample{}, Lines: []string{}}
	speedJobsMu.Lock()
	speedJobs[id] = j
	speedJobsMu.Unlock()
	go j.run(chosen, uploadURL, streams)
	return id
}

func (s *Service) SpeedStatus(id string) SpeedState {
	speedJobsMu.Lock()
	j := speedJobs[id]
	speedJobsMu.Unlock()
	if j == nil {
		return SpeedState{ID: id, Samples: []SpeedSample{}, Lines: []string{}}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	st := j.st
	st.Samples = append([]SpeedSample{}, j.st.Samples...)
	st.Lines = append([]string{}, j.st.Lines...)
	return st
}

func (s *Service) SpeedStop(id string) {
	speedJobsMu.Lock()
	j := speedJobs[id]
	speedJobsMu.Unlock()
	if j != nil && j.cancel != nil {
		j.cancel()
	}
}

func (j *speedJob) logf(format string, a ...any) {
	j.mu.Lock()
	j.st.Lines = append(j.st.Lines, fmt.Sprintf(format, a...))
	if len(j.st.Lines) > 300 {
		j.st.Lines = j.st.Lines[len(j.st.Lines)-300:]
	}
	j.mu.Unlock()
}

func (j *speedJob) run(nodes []SpeedNode, uploadURL string, streams int) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	j.mu.Lock()
	j.cancel = cancel
	j.mu.Unlock()
	defer cancel()

	var ok bool
	for _, n := range nodes {
		if ctx.Err() != nil {
			break
		}
		j.mu.Lock()
		j.st.Server = n.Name
		j.st.Phase = "延迟探测 · " + n.Name
		j.mu.Unlock()
		j.logf("节点：%s", n.Name)
		lat, jit := tcpLatency(n.URL, 5)
		j.mu.Lock()
		j.st.LatencyMs, j.st.JitterMs = lat, jit
		j.mu.Unlock()
		j.logf("延迟 %.1f ms · 抖动 %.1f ms", lat, jit)
		if j.download(ctx, n.URL, streams, start) {
			ok = true
			break
		}
		j.logf("节点 %s 下载失败，尝试下一个", n.Name)
	}
	if !ok {
		j.mu.Lock()
		j.st.Error = "所有节点均下载失败（检查网络/代理）"
		j.st.Phase = "失败"
		j.mu.Unlock()
		j.finish(start, ctx.Err() == context.Canceled)
		return
	}

	if strings.TrimSpace(uploadURL) != "" && ctx.Err() == nil {
		j.mu.Lock()
		j.st.Phase = "上传测试"
		j.mu.Unlock()
		j.upload(ctx, uploadURL, start)
	} else {
		j.logf("上传跳过（未填上传地址；公共端点在国内常被限速，不代表宽带上行）")
	}

	j.mu.Lock()
	d := j.st.DownloadMbps
	j.st.Grade = gradeOf(d)
	j.st.Quality = qualityOf(j.st.LatencyMs, j.st.JitterMs)
	j.mu.Unlock()
	j.finish(start, ctx.Err() == context.Canceled)
}

func gradeOf(mbps float64) string {
	switch {
	case mbps >= 100:
		return "优秀"
	case mbps >= 50:
		return "良好"
	case mbps >= 20:
		return "一般"
	default:
		return "较差"
	}
}

func qualityOf(lat, jit float64) string {
	switch {
	case lat <= 30 && jit <= 10:
		return "优"
	case lat <= 80 && jit <= 30:
		return "良"
	case lat <= 200:
		return "一般"
	default:
		return "差"
	}
}

// tcpLatency measures connect latency and jitter to the node's host:port.
func tcpLatency(rawURL string, n int) (float64, float64) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return 0, 0
	}
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	addr := net.JoinHostPort(u.Hostname(), port)
	var vals []float64
	for i := 0; i < n; i++ {
		t0 := time.Now()
		c, err := net.DialTimeout("tcp", addr, 2*time.Second)
		if err != nil {
			continue
		}
		c.Close()
		vals = append(vals, float64(time.Since(t0).Microseconds())/1000.0)
	}
	if len(vals) == 0 {
		return 0, 0
	}
	sum := 0.0
	for _, v := range vals {
		sum += v
	}
	avg := sum / float64(len(vals))
	jit := 0.0
	for i := 1; i < len(vals); i++ {
		d := vals[i] - vals[i-1]
		if d < 0 {
			d = -d
		}
		jit += d
	}
	if len(vals) > 1 {
		jit /= float64(len(vals) - 1)
	}
	return avg, jit
}

// download pulls up to ~24MB across `streams` ranged connections, sampling
// aggregate throughput every 400ms. Returns false when nothing was received.
func (j *speedJob) download(ctx context.Context, rawURL string, streams int, start time.Time) bool {
	const totalTarget = 24 << 20
	client := proxyClient(30 * time.Second)
	// probe size
	req, _ := http.NewRequestWithContext(ctx, "HEAD", rawURL, nil)
	size := int64(0)
	if resp, err := client.Do(req); err == nil {
		size = resp.ContentLength
		resp.Body.Close()
	}
	if size <= 0 {
		size = totalTarget
	}
	if size > totalTarget {
		size = totalTarget
	}
	j.mu.Lock()
	j.st.Phase = "下载中 · " + strconv.Itoa(streams) + " 流"
	j.mu.Unlock()

	var done int64
	var wg sync.WaitGroup
	chunk := size / int64(streams)
	for i := 0; i < streams; i++ {
		lo := int64(i) * chunk
		hi := lo + chunk - 1
		if i == streams-1 {
			hi = size - 1
		}
		if lo > hi {
			continue
		}
		wg.Add(1)
		go func(lo, hi int64) {
			defer wg.Done()
			r, _ := http.NewRequestWithContext(ctx, "GET", rawURL, nil)
			r.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", lo, hi))
			resp, err := client.Do(r)
			if err != nil {
				return
			}
			defer resp.Body.Close()
			buf := make([]byte, 64<<10)
			for {
				if ctx.Err() != nil {
					return
				}
				n, err := resp.Body.Read(buf)
				if n > 0 {
					atomic.AddInt64(&j.bytes, int64(n))
					atomic.AddInt64(&done, int64(n))
				}
				if err != nil {
					return
				}
			}
		}(lo, hi)
	}

	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	finish := make(chan struct{})
	go func() { wg.Wait(); close(finish) }()
	var lastBytes int64
	var lastAt = time.Now()
	var peak float64
loop:
	for {
		select {
		case <-finish:
			break loop
		case <-ctx.Done():
			break loop
		case <-ticker.C:
			now := time.Now()
			cur := atomic.LoadInt64(&j.bytes)
			dt := now.Sub(lastAt).Seconds()
			mbps := 0.0
			if dt > 0 {
				mbps = float64(cur-lastBytes) * 8 / 1e6 / dt
			}
			lastBytes, lastAt = cur, now
			if mbps > peak {
				peak = mbps
			}
			j.mu.Lock()
			j.st.Samples = append(j.st.Samples, SpeedSample{AtMs: time.Since(start).Milliseconds(), DownMbps: mbps})
			if len(j.st.Samples) > 240 {
				j.st.Samples = j.st.Samples[len(j.st.Samples)-240:]
			}
			j.st.DownloadedMB = float64(cur) / (1 << 20)
			j.st.PeakMbps = peak
			j.st.ElapsedS = time.Since(start).Seconds()
			j.mu.Unlock()
		}
	}
	total := atomic.LoadInt64(&j.bytes)
	secs := time.Since(start).Seconds()
	if total < 262144 {
		return false
	}
	avg := float64(total) * 8 / 1e6 / secs
	j.mu.Lock()
	j.st.DownloadMbps = avg
	j.st.DownloadedMB = float64(total) / (1 << 20)
	j.st.ElapsedS = secs
	j.mu.Unlock()
	j.logf("下载 %.2f Mbps · 峰值 %.2f Mbps · 已下 %.1f MB · 耗时 %.1fs", avg, peak, float64(total)/(1<<20), secs)
	return true
}

func (j *speedJob) upload(ctx context.Context, uploadURL string, start time.Time) {
	const upBytes = 4 << 20
	body := make([]byte, upBytes)
	if _, err := rand.Read(body); err != nil {
		return
	}
	t0 := time.Now()
	req, _ := http.NewRequestWithContext(ctx, "POST", uploadURL, strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/octet-stream")
	c := proxyClient(40 * time.Second)
	resp, err := c.Do(req)
	if err != nil {
		j.logf("上传失败：%v", err)
		return
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	secs := time.Since(t0).Seconds()
	mbps := float64(upBytes) * 8 / 1e6 / secs
	j.mu.Lock()
	j.st.UploadMbps = mbps
	j.st.Samples = append(j.st.Samples, SpeedSample{AtMs: time.Since(start).Milliseconds(), UpMbps: mbps})
	j.mu.Unlock()
	j.logf("上传 %.2f Mbps（%s）", mbps, uploadURL)
}

func (j *speedJob) finish(start time.Time, stopped bool) {
	j.mu.Lock()
	j.st.Running = false
	j.st.Stopped = stopped
	j.st.Phase = map[bool]string{true: "已停止", false: "完成"}[stopped]
	j.st.ElapsedS = time.Since(start).Seconds()
	d, g := j.st.DownloadMbps, j.st.Grade
	j.mu.Unlock()
	j.logf("完成 · %.1f Mbps · %s", d, g)
	id := j.st.ID
	scheduleJobCleanup(func() {
		speedJobsMu.Lock()
		if speedJobs[id] == j {
			delete(speedJobs, id)
		}
		speedJobsMu.Unlock()
	})
}
