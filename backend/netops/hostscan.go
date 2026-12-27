package netops

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// HostInfo is one discovered alive host.
type HostInfo struct {
	IP       string `json:"ip"`
	Hostname string `json:"hostname,omitempty"`
	MAC      string `json:"mac,omitempty"`
	Vendor   string `json:"vendor,omitempty"`
	Role     string `json:"role"`
	RTTMs    int64  `json:"rttMs"`
	Method   string `json:"method"`
	Ports    []int  `json:"ports,omitempty"`
}

// HostScanState is the live state of a host-discovery job.
type HostScanState struct {
	ID        string     `json:"id"`
	CIDR      string     `json:"cidr"`
	Mode      string     `json:"mode"`
	Total     int        `json:"total"`
	Done      int        `json:"done"`
	Alive     int        `json:"alive"`
	Gateway   string     `json:"gateway,omitempty"`
	ElapsedMs int64      `json:"elapsedMs"`
	Running   bool       `json:"running"`
	Error     string     `json:"error,omitempty"`
	Hosts     []HostInfo `json:"hosts"`
	Log       []string   `json:"log"`
}

type hostJob struct {
	mu    sync.Mutex
	state HostScanState
	stop  chan struct{}
	oui   map[string]string
}

var hostReg = newJobRegistry[*hostJob]("hs", func(j *hostJob) {
	if j != nil {
		closeStop(j.stop)
	}
})

// StartHostScan launches a concurrent host-discovery sweep over cidr.
// mode: tcp | ping | mixed. Returns a job id to poll via HostScanStatus.
func (s *Service) StartHostScan(cidr, mode string, threads, timeoutMs int) string {
	if threads <= 0 {
		threads = 50
	}
	if threads > 256 {
		threads = 256
	}
	if timeoutMs <= 0 {
		timeoutMs = 2000
	}
	if mode == "" {
		mode = "tcp"
	}
	ips, err := cidrHosts(cidr)
	if err != nil {
		// 非法 CIDR（F1：如 999.1.1.1/33）不再按单主机静默执行，直接出错误态。
		id := hostReg.nextID()
		j := &hostJob{stop: make(chan struct{})}
		j.state = HostScanState{ID: id, CIDR: cidr, Mode: mode, Running: false, Error: "非法网段: " + cidr, Hosts: []HostInfo{}, Log: []string{}}
		hostReg.put(id, j)
		return id
	}
	if len(ips) == 0 {
		ips = []string{cidr}
	}
	id := hostReg.nextID()
	j := &hostJob{stop: make(chan struct{}), oui: loadOUI()}
	j.state = HostScanState{ID: id, CIDR: cidr, Mode: mode, Total: len(ips), Running: true, Hosts: []HostInfo{}, Log: []string{}}
	j.state.Gateway = defaultGateway()
	hostReg.put(id, j)
	go j.run(ips, mode, threads, timeoutMs)
	return id
}

// HostScanStatus returns a snapshot of the job state.
func (s *Service) HostScanStatus(id string) HostScanState {
	j := hostReg.get(id)
	if j == nil {
		return HostScanState{ID: id}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	st := j.state
	st.Hosts = append([]HostInfo{}, j.state.Hosts...)
	st.Log = append([]string{}, j.state.Log...)
	return st
}

// StopHostScan cancels a running job.
func (s *Service) StopHostScan(id string) {
	j := hostReg.get(id)
	if j != nil {
		select {
		case <-j.stop:
		default:
			close(j.stop)
		}
	}
}

func (j *hostJob) logf(format string, a ...any) {
	j.mu.Lock()
	j.state.Log = append(j.state.Log, fmt.Sprintf(format, a...))
	if len(j.state.Log) > 400 {
		j.state.Log = j.state.Log[len(j.state.Log)-400:]
	}
	j.mu.Unlock()
}

func (j *hostJob) run(ips []string, mode string, threads, timeoutMs int) {
	start := time.Now()
	j.logf("开始扫描 %s · %s · %d 主机 · 线程 %d · 超时 %dms · 网关 %s", j.state.CIDR, mode, len(ips), threads, timeoutMs, j.state.Gateway)
	sem := make(chan struct{}, threads)
	var wg sync.WaitGroup
	for _, ip := range ips {
		select {
		case <-j.stop:
			wg.Wait()
			j.finish(start)
			return
		default:
		}
		select {
		case sem <- struct{}{}:
		case <-j.stop:
			wg.Wait()
			j.finish(start)
			return
		}
		wg.Add(1)
		go func(ip string) {
			defer wg.Done()
			defer func() { <-sem }()
			h, alive := probeHost(ip, mode, timeoutMs, j.state.Gateway, j.oui)
			j.mu.Lock()
			j.state.Done++
			if alive {
				j.state.Alive++
				j.state.Hosts = append(j.state.Hosts, h)
			}
			j.mu.Unlock()
			if alive {
				j.logf("存活 %s · %dms · %s · %s · %s", h.IP, h.RTTMs, h.Hostname, h.MAC, h.Role)
			}
		}(ip)
	}
	wg.Wait()
	j.finish(start)
}

func (j *hostJob) finish(start time.Time) {
	j.mu.Lock()
	j.state.Running = false
	j.state.ElapsedMs = time.Since(start).Milliseconds()
	j.mu.Unlock()
	j.logf("扫描完成 · 存活 %d · 耗时 %dms", j.state.Alive, j.state.ElapsedMs)
	id := j.state.ID
	hostReg.cleanup(id, j)
}

func probeHost(ip, mode string, timeoutMs int, gateway string, oui map[string]string) (HostInfo, bool) {
	to := time.Duration(timeoutMs) * time.Millisecond
	h := HostInfo{IP: ip, Role: "主机"}
	alive := false
	if mode == "tcp" || mode == "mixed" {
		for _, p := range []int{80, 443, 22, 445, 3389, 554, 8000, 8080} {
			t0 := time.Now()
			c, err := net.DialTimeout("tcp", net.JoinHostPort(ip, strconv.Itoa(p)), to)
			if err == nil {
				c.Close()
				alive = true
				h.Method = "tcp"
				h.RTTMs = time.Since(t0).Milliseconds()
				h.Ports = append(h.Ports, p)
				break
			}
		}
	}
	if !alive && (mode == "ping" || mode == "mixed") {
		if ms, ok := pingOnce(ip, to); ok {
			alive = true
			h.Method = "ping"
			h.RTTMs = ms
		}
	}
	if !alive {
		return h, false
	}
	if mac, err := sendARP(ip); err == nil {
		h.MAC = mac
		if v, ok := oui[strings.ToUpper(strings.ReplaceAll(mac, ":", ""))[:6]]; ok {
			h.Vendor = v
		}
	}
	if names, err := net.LookupAddr(ip); err == nil && len(names) > 0 {
		h.Hostname = strings.TrimSuffix(names[0], ".")
	}
	h.Role = guessRole(h, gateway)
	return h, true
}

func guessRole(h HostInfo, gateway string) string {
	if h.IP == gateway {
		return "网关"
	}
	for _, p := range h.Ports {
		if p == 554 || p == 8000 {
			return "监控"
		}
		if p == 9100 || p == 631 {
			return "打印机"
		}
	}
	v := strings.ToLower(h.Vendor)
	for _, k := range []string{"h3c", "huawei", "cisco", "ruijie", "tp-link", "zte", "maipu", "new h3c"} {
		if strings.Contains(v, k) {
			return "网络设备"
		}
	}
	for _, p := range h.Ports {
		if p == 445 || p == 139 {
			return "存储"
		}
	}
	return "主机"
}

func cidrHosts(cidr string) ([]string, error) {
	_, n, err := net.ParseCIDR(cidr)
	if err != nil {
		return nil, err
	}
	ones, bits := n.Mask.Size()
	if bits != 32 {
		return nil, fmt.Errorf("ipv4 only")
	}
	count := 1 << (32 - ones)
	if count > 1024 {
		count = 1024
	}
	base := n.IP.To4()
	start := uint32(base[0])<<24 | uint32(base[1])<<16 | uint32(base[2])<<8 | uint32(base[3])
	var out []string
	for i := 1; i < count-1; i++ {
		v := start + uint32(i)
		out = append(out, fmt.Sprintf("%d.%d.%d.%d", byte(v>>24), byte(v>>16), byte(v>>8), byte(v)))
	}
	return out, nil
}

func defaultGateway() string {
	out, err := exec.Command("powershell", "-NoProfile", "-Command", "(Get-NetRoute -DestinationPrefix '0.0.0.0/0' | Select-Object -First 1).NextHop").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func loadOUI() map[string]string {
	m := map[string]string{}
	for _, p := range []string{`C:\Program Files\网络测试工具箱\oui.txt`, `oui.txt`} {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			if i := strings.Index(line, "(hex)"); i > 0 {
				key := strings.ToUpper(strings.TrimSpace(line[:i]))
				key = strings.ReplaceAll(key, "-", "")
				val := strings.TrimSpace(line[i+5:])
				if key != "" && val != "" {
					m[key] = val
				}
			}
		}
		break
	}
	return m
}
