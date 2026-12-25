package netops

import (
	"bufio"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PortInfo is one open port with service identification, category and risk.
type PortInfo struct {
	Port      int     `json:"port"`
	Service   string  `json:"service"`
	Category  string  `json:"category"`
	Risk      string  `json:"risk"`
	LatencyMs float64 `json:"latencyMs"`
	Banner    string  `json:"banner,omitempty"`
	Note      string  `json:"note,omitempty"`
}

// PortScanState is the live state of a streaming port scan.
type PortScanState struct {
	ID        string     `json:"id"`
	Target    string     `json:"target"`
	Range     string     `json:"range"`
	Total     int        `json:"total"`
	Scanned   int        `json:"scanned"`
	OpenCount int        `json:"openCount"`
	HighRisk  int        `json:"highRisk"`
	MidRisk   int        `json:"midRisk"`
	Running   bool       `json:"running"`
	Stopped   bool       `json:"stopped"`
	ElapsedMs int64      `json:"elapsedMs"`
	Ports     []PortInfo `json:"ports"`
	Lines     []string   `json:"lines"`
}

type portJob struct {
	mu   sync.Mutex
	st   PortScanState
	stop chan struct{}
}

var (
	portJobsMu sync.Mutex
	portJobs   = map[string]*portJob{}
	portSeq    int
)

type portDef struct {
	service  string
	category string
	risk     string
	banner   bool // try to read a plaintext greeting
	http     bool // send an HTTP probe for the Server header
}

// Well-known services with 运维分类 and 风险分级 (mirrors the reference toolkit).
var portDefs = map[int]portDef{
	21:    {"FTP", "文件", "高", true, false},
	22:    {"SSH", "远程", "中", true, false},
	23:    {"Telnet", "远程", "高", true, false},
	25:    {"SMTP", "邮件", "中", true, false},
	53:    {"DNS", "其他", "低", false, false},
	67:    {"DHCP", "其他", "低", false, false},
	69:    {"TFTP", "文件", "高", false, false},
	80:    {"HTTP", "其他", "中", false, true},
	110:   {"POP3", "邮件", "中", true, false},
	111:   {"RPC", "其他", "中", false, false},
	123:   {"NTP", "其他", "低", false, false},
	135:   {"RPC", "其他", "中", false, false},
	137:   {"NetBIOS", "文件", "中", false, false},
	138:   {"NetBIOS", "文件", "中", false, false},
	139:   {"NetBIOS", "文件", "高", false, false},
	143:   {"IMAP", "邮件", "中", true, false},
	161:   {"SNMP", "其他", "高", false, false},
	389:   {"LDAP", "其他", "中", false, false},
	443:   {"HTTPS", "其他", "低", false, false},
	445:   {"SMB", "文件", "高", false, false},
	465:   {"SMTPS", "邮件", "低", false, false},
	514:   {"Syslog", "其他", "中", false, false},
	515:   {"Printer", "其他", "中", false, false},
	548:   {"AFP", "文件", "中", false, false},
	554:   {"RTSP", "物联", "中", false, false},
	587:   {"SMTP", "邮件", "中", true, false},
	636:   {"LDAPS", "其他", "低", false, false},
	873:   {"Rsync", "文件", "高", true, false},
	993:   {"IMAPS", "邮件", "低", false, false},
	995:   {"POP3S", "邮件", "低", false, false},
	1080:  {"SOCKS", "其他", "高", false, false},
	1433:  {"MSSQL", "数据库", "高", false, false},
	1521:  {"Oracle", "数据库", "高", false, false},
	1723:  {"PPTP", "远程", "高", false, false},
	1883:  {"MQTT", "物联", "高", false, false},
	2049:  {"NFS", "文件", "高", false, false},
	2181:  {"ZooKeeper", "其他", "高", false, false},
	2375:  {"Docker", "其他", "高", false, true},
	2376:  {"Docker-TLS", "其他", "中", false, false},
	3000:  {"HTTP-Alt", "其他", "中", false, true},
	3306:  {"MySQL", "数据库", "高", true, false},
	3389:  {"RDP", "远程", "高", false, false},
	3690:  {"SVN", "文件", "中", false, false},
	4440:  {"HTTP-Alt", "其他", "中", false, true},
	4848:  {"HTTP-Alt", "其他", "中", false, true},
	5000:  {"HTTP-Alt", "其他", "中", false, true},
	5432:  {"PostgreSQL", "数据库", "高", false, false},
	5555:  {"ADB", "物联", "高", false, false},
	5601:  {"Kibana", "其他", "中", false, true},
	5672:  {"AMQP", "其他", "中", false, false},
	5900:  {"VNC", "远程", "高", true, false},
	5985:  {"WinRM", "远程", "高", false, true},
	5986:  {"WinRM-TLS", "远程", "中", false, false},
	6379:  {"Redis", "缓存", "高", true, false},
	6443:  {"K8s-API", "其他", "高", false, false},
	7001:  {"WebLogic", "其他", "高", false, true},
	7077:  {"Spark", "其他", "中", false, false},
	8000:  {"HTTP-Alt", "其他", "中", false, true},
	8008:  {"HTTP-Alt", "其他", "中", false, true},
	8009:  {"AJP", "其他", "高", false, false},
	8080:  {"HTTP-Proxy", "其他", "中", false, true},
	8081:  {"HTTP-Alt", "其他", "中", false, true},
	8086:  {"InfluxDB", "数据库", "高", false, true},
	8088:  {"HTTP-Alt", "其他", "中", false, true},
	8090:  {"HTTP-Alt", "其他", "中", false, true},
	8443:  {"HTTPS-Alt", "其他", "低", false, false},
	8888:  {"HTTP-Alt", "其他", "中", false, true},
	8899:  {"ONVIF", "物联", "中", false, true},
	9000:  {"HTTP-Alt", "其他", "中", false, true},
	9042:  {"Cassandra", "数据库", "高", false, false},
	9092:  {"Kafka", "其他", "高", false, false},
	9100:  {"Printer", "其他", "中", false, false},
	9200:  {"Elasticsearch", "数据库", "高", false, true},
	9300:  {"Elasticsearch", "数据库", "高", false, false},
	9418:  {"Git", "文件", "中", false, false},
	9999:  {"HTTP-Alt", "其他", "中", false, true},
	10000: {"Webmin", "远程", "高", false, true},
	11211: {"Memcached", "缓存", "高", false, false},
	15672: {"RabbitMQ-Mgmt", "其他", "中", false, true},
	27017: {"MongoDB", "数据库", "高", false, false},
	27018: {"MongoDB", "数据库", "高", false, false},
	50000: {"HTTP-Alt", "其他", "中", false, true},
	50070: {"HDFS", "其他", "高", false, true},
}

// QuickPorts is the 运维高频离散口 set used by the 快速 preset.
var quickPorts = []int{
	21, 22, 23, 25, 53, 67, 69, 80, 110, 111, 123, 135, 137, 138, 139, 143, 161, 389, 443, 445,
	465, 514, 515, 548, 554, 587, 636, 873, 993, 995, 1080, 1433, 1521, 1723, 1883, 2049, 2181,
	2375, 2376, 3000, 3306, 3389, 3690, 4440, 4848, 5000, 5432, 5555, 5601, 5672, 5900, 5985,
	5986, 6379, 6443, 7001, 7077, 8000, 8008, 8009, 8080, 8081, 8086, 8088, 8090, 8443, 8888,
	8899, 9000, 9042, 9092, 9100, 9200, 9300, 9418, 9999, 10000, 11211, 15672, 27017, 27018,
	50000, 50070,
}

// PortScanStart launches a streaming TCP port scan. rangeSpec accepts
// "1-1024", "80,443,3389", "quick", "common", "full" or a single port.
func (s *Service) PortScanStart(target, rangeSpec string, threads, timeoutMs int) string {
	target = strings.TrimSpace(target)
	if threads <= 0 || threads > 512 {
		threads = 64
	}
	if timeoutMs < 100 || timeoutMs > 10000 {
		timeoutMs = 1200
	}
	ports, label := parsePortRange(rangeSpec)
	portSeq++
	id := fmt.Sprintf("port-%d-%d", time.Now().UnixMilli(), portSeq)
	j := &portJob{stop: make(chan struct{})}
	j.st = PortScanState{
		ID: id, Target: target, Range: label, Total: len(ports), Running: true,
		Ports: []PortInfo{}, Lines: []string{},
	}
	portJobsMu.Lock()
	portJobs[id] = j
	portJobsMu.Unlock()
	go j.run(target, ports, threads, timeoutMs)
	return id
}

func parsePortRange(spec string) ([]int, string) {
	spec = strings.TrimSpace(strings.ToLower(spec))
	switch spec {
	case "", "common", "常用":
		return seq(1, 1000), "常用 (1-1000)"
	case "normal", "常规":
		return seq(1, 1024), "常规 (1-1024)"
	case "quick", "快速":
		return append([]int{}, quickPorts...), fmt.Sprintf("快速 (关键口 %d)", len(quickPorts))
	case "full", "全端口":
		return seq(1, 65535), "全端口 (1-65535)"
	}
	if i := strings.Index(spec, "-"); i > 0 {
		a, e1 := strconv.Atoi(strings.TrimSpace(spec[:i]))
		b, e2 := strconv.Atoi(strings.TrimSpace(spec[i+1:]))
		if e1 == nil && e2 == nil && a > 0 && b < 65536 && a <= b {
			if b-a > 65535 {
				b = a + 65535
			}
			return seq(a, b), fmt.Sprintf("自定义 (%d-%d)", a, b)
		}
	}
	var out []int
	for _, tok := range strings.FieldsFunc(spec, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		if p, err := strconv.Atoi(strings.TrimSpace(tok)); err == nil && p > 0 && p < 65536 {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return append([]int{}, quickPorts...), "快速 (关键口)"
	}
	return out, fmt.Sprintf("自定义 (%d 个端口)", len(out))
}

func seq(a, b int) []int {
	out := make([]int, 0, b-a+1)
	for p := a; p <= b; p++ {
		out = append(out, p)
	}
	return out
}

func (s *Service) PortScanStatus(id string) PortScanState {
	portJobsMu.Lock()
	j := portJobs[id]
	portJobsMu.Unlock()
	if j == nil {
		return PortScanState{ID: id, Ports: []PortInfo{}, Lines: []string{}}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	st := j.st
	st.Ports = append([]PortInfo{}, j.st.Ports...)
	st.Lines = append([]string{}, j.st.Lines...)
	return st
}

func (s *Service) PortScanStop(id string) {
	portJobsMu.Lock()
	j := portJobs[id]
	portJobsMu.Unlock()
	if j != nil {
		select {
		case <-j.stop:
		default:
			close(j.stop)
		}
	}
}

func (j *portJob) run(target string, ports []int, threads, timeoutMs int) {
	start := time.Now()
	j.logf("开始扫描 %s · 范围 %s · 线程 %d · 超时 %dms", target, j.st.Range, threads, timeoutMs)
	to := time.Duration(timeoutMs) * time.Millisecond
	sem := make(chan struct{}, threads)
	var wg sync.WaitGroup
	for _, p := range ports {
		select {
		case <-j.stop:
			wg.Wait()
			j.finish(start, true)
			return
		default:
		}
		select {
		case sem <- struct{}{}:
		case <-j.stop:
			wg.Wait()
			j.finish(start, true)
			return
		}
		wg.Add(1)
		go func(p int) {
			defer wg.Done()
			defer func() { <-sem }()
			t0 := time.Now()
			c, err := net.DialTimeout("tcp", net.JoinHostPort(target, strconv.Itoa(p)), to)
			lat := float64(time.Since(t0).Microseconds()) / 1000.0
			j.mu.Lock()
			j.st.Scanned++
			j.st.ElapsedMs = time.Since(start).Milliseconds()
			j.mu.Unlock()
			if err != nil {
				return
			}
			info := identifyPort(target, p, c, to)
			info.LatencyMs = lat
			j.mu.Lock()
			j.st.Ports = append(j.st.Ports, info)
			j.st.OpenCount++
			if info.Risk == "高" {
				j.st.HighRisk++
			} else if info.Risk == "中" {
				j.st.MidRisk++
			}
			j.mu.Unlock()
			j.logf("开放 %d/%s %s 分类=%s 风险=%s %.1fms", p, info.Service, bannerShort(info.Banner), info.Category, info.Risk, lat)
		}(p)
	}
	wg.Wait()
	j.finish(start, false)
}

func bannerShort(b string) string {
	b = strings.TrimSpace(strings.ReplaceAll(b, "\n", " "))
	if len(b) > 60 {
		return b[:60] + "…"
	}
	if b == "" {
		return "(无明文 Banner)"
	}
	return b
}

func (j *portJob) finish(start time.Time, stopped bool) {
	j.mu.Lock()
	j.st.Running = false
	j.st.Stopped = stopped
	j.st.ElapsedMs = time.Since(start).Milliseconds()
	open, high, mid := j.st.OpenCount, j.st.HighRisk, j.st.MidRisk
	j.mu.Unlock()
	j.logf("扫描结束 · 开放 %d · 高风险 %d · 中风险 %d%s", open, high, mid, map[bool]string{true: " · 已停止", false: ""}[stopped])
	id := j.st.ID
	scheduleJobCleanup(func() {
		portJobsMu.Lock()
		if portJobs[id] == j {
			delete(portJobs, id)
		}
		portJobsMu.Unlock()
	})
}

func (j *portJob) logf(format string, a ...any) {
	j.mu.Lock()
	j.st.Lines = append(j.st.Lines, fmt.Sprintf(format, a...))
	if len(j.st.Lines) > 400 {
		j.st.Lines = j.st.Lines[len(j.st.Lines)-400:]
	}
	j.mu.Unlock()
}

// identifyPort reads a plaintext greeting or an HTTP Server header. It never
// sends credentials and never writes to the device.
func identifyPort(target string, p int, c net.Conn, to time.Duration) PortInfo {
	d, ok := portDefs[p]
	if !ok {
		d = portDef{service: fmt.Sprintf("port-%d", p), category: "其他", risk: "信息"}
	}
	info := PortInfo{Port: p, Service: d.service, Category: d.category, Risk: d.risk}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(to))
	if d.http {
		req := "HEAD / HTTP/1.0\r\nHost: " + target + "\r\nUser-Agent: TIMDFT-NetOps\r\n\r\n"
		if _, err := c.Write([]byte(req)); err == nil {
			r := bufio.NewReader(c)
			var lines []string
			for i := 0; i < 12; i++ {
				ln, err := r.ReadString('\n')
				if ln != "" {
					lines = append(lines, strings.TrimSpace(ln))
				}
				if err != nil || strings.TrimSpace(ln) == "" {
					break
				}
			}
			info.Banner = strings.Join(lines, " | ")
			for _, ln := range lines {
				if strings.HasPrefix(strings.ToLower(ln), "server:") {
					info.Note = strings.TrimSpace(ln[7:])
				}
			}
		}
	} else if d.banner {
		buf := make([]byte, 256)
		if n, err := c.Read(buf); err == nil && n > 0 {
			info.Banner = strings.TrimSpace(string(buf[:n]))
		}
	}
	if info.Banner == "" && !d.http && !d.banner {
		info.Note = "无明文 Banner / TLS 端口"
	}
	if len(info.Banner) > 400 {
		info.Banner = info.Banner[:400]
	}
	return info
}
