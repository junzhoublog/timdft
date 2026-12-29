package netops

import (
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PingMultiState is the live snapshot of a batch/subnet ping job. It mirrors
// the reference tool's sping:cell / sping:progress / sping:complete events:
// per-host results stream in while Total/Scanned/Alive/Dead/Current advance.
type PingMultiState struct {
	ID        string            `json:"id"`
	Targets   string            `json:"targets"`
	Total     int               `json:"total"`
	Scanned   int               `json:"scanned"`
	Alive     int               `json:"alive"`
	Dead      int               `json:"dead"`
	Current   string            `json:"current"`
	Running   bool              `json:"running"`
	Stopped   bool              `json:"stopped"`
	ElapsedMs int64             `json:"elapsedMs"`
	Error     string            `json:"error"`
	Results   []HostPingSummary `json:"results"`
}

type pingMultiJob struct {
	mu      sync.Mutex
	state   PingMultiState
	stop    chan struct{}
	started time.Time
}

var pingMultiReg = newJobRegistry[*pingMultiJob]("pingmulti", func(j *pingMultiJob) {
	if j != nil {
		closeStop(j.stop)
	}
})

// StartPingMulti launches a concurrent batch/subnet ping job with live progress.
// targets is a CIDR (/24~/32) or a separated host list; count is packets per host,
// timeoutMs is the per-packet timeout, concurrency is the worker (threads) count.
func (s *Service) StartPingMulti(targets string, count, timeoutMs, sizeBytes, concurrency int) string {
	if count <= 0 {
		count = 1
	}
	if timeoutMs <= 0 {
		timeoutMs = 2000
	}
	if sizeBytes <= 0 {
		sizeBytes = 32
	}
	if concurrency <= 0 || concurrency > 256 {
		concurrency = 50
	}
	list := expandPingTargets(targets)
	id := pingMultiReg.nextID()
	j := &pingMultiJob{stop: make(chan struct{}), started: time.Now()}
	j.state = PingMultiState{ID: id, Targets: targets, Total: len(list), Running: true, Results: []HostPingSummary{}}
	pingMultiReg.put(id, j)
	if len(list) == 0 {
		j.state.Running = false
		j.state.Error = "网段格式错误或无可扫描主机：CIDR 仅支持 /24~/32，也可填逗号/空格/换行分隔的主机列表"
		pingMultiReg.cleanup(id, j)
		return id
	}
	go j.run(list, count, time.Duration(timeoutMs)*time.Millisecond, sizeBytes, concurrency)
	return id
}

// PingMultiStatus returns a consistent snapshot; results are sorted by IP so the
// UI table/host map stay stable while workers complete out of order.
func (s *Service) PingMultiStatus(id string) PingMultiState {
	j := pingMultiReg.get(id)
	if j == nil {
		return PingMultiState{ID: id}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	st := j.state
	st.Results = append([]HostPingSummary{}, j.state.Results...)
	sort.SliceStable(st.Results, func(a, b int) bool { return ipLess(st.Results[a].Target, st.Results[b].Target) })
	return st
}

// PingMultiStop cancels pending hosts; in-flight probes finish within timeout.
func (s *Service) PingMultiStop(id string) {
	j := pingMultiReg.get(id)
	if j == nil {
		return
	}
	closeStop(j.stop)
	j.mu.Lock()
	j.state.Stopped = true
	j.mu.Unlock()
}

func (j *pingMultiJob) run(list []string, count int, timeout time.Duration, sizeBytes, concurrency int) {
	start := time.Now()
	defer j.finish(start)
	if concurrency > len(list) {
		concurrency = len(list)
	}
	queue := make(chan string)
	var wg sync.WaitGroup
	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ip := range queue {
				j.probe(ip, count, timeout, sizeBytes)
			}
		}()
	}
feed:
	for _, ip := range list {
		select {
		case <-j.stop:
			break feed
		case queue <- ip:
		}
	}
	close(queue)
	wg.Wait()
}

func (j *pingMultiJob) probe(target string, count int, timeout time.Duration, sizeBytes int) {
	j.mu.Lock()
	j.state.Current = target
	j.mu.Unlock()
	sum := pingHostSummary(target, count, timeout, sizeBytes, j.stop)
	j.mu.Lock()
	j.state.Results = append(j.state.Results, sum)
	j.state.Scanned++
	if sum.Alive {
		j.state.Alive++
	} else {
		j.state.Dead++
	}
	j.state.ElapsedMs = time.Since(j.started).Milliseconds()
	j.mu.Unlock()
}

func (j *pingMultiJob) finish(start time.Time) {
	j.mu.Lock()
	j.state.Running = false
	j.state.Current = ""
	j.state.ElapsedMs = time.Since(start).Milliseconds()
	j.mu.Unlock()
	pingMultiReg.cleanup(j.state.ID, j)
}

// ipLess orders dotted IPv4 numerically, falling back to string compare.
func ipLess(a, b string) bool {
	na, oka := ipKey(a)
	nb, okb := ipKey(b)
	if oka && okb && na != nb {
		return na < nb
	}
	return a < b
}

func ipKey(ip string) (uint32, bool) {
	parts := strings.Split(ip, ".")
	if len(parts) != 4 {
		return 0, false
	}
	var v uint32
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || n > 255 {
			return 0, false
		}
		v = v<<8 | uint32(n)
	}
	return v, true
}
