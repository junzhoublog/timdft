package netops

import (
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestTracertJobHostname(t *testing.T) {
	s := &Service{}
	id := s.TracertStart("127.0.0.1", 2, 500, false, false)
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		st := s.TracertStatus(id)
		if !st.Running {
			if len(st.Hops) == 0 {
				t.Fatal("no hops")
			}
			h := st.Hops[0]
			if strings.Contains(h.Hostname, "毫秒") || strings.Contains(h.Hostname, "ms") {
				t.Fatalf("hostname must not carry RTT tokens: %q", h.Hostname)
			}
			t.Logf("hostname=%q ip=%s rtts=%v", h.Hostname, h.IP, h.RTTs)
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	s.TracertStop(id)
	t.Fatal("tracert job did not finish in time")
}

func TestTracertJobLocalhost(t *testing.T) {
	s := &Service{}
	id := s.TracertStart("127.0.0.1", 3, 500, true, false)
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		st := s.TracertStatus(id)
		if !st.Running {
			if st.HopCount < 1 {
				t.Fatalf("expected at least one hop: %+v", st)
			}
			if !st.Reached {
				t.Fatalf("localhost should be reached: %+v", st)
			}
			if len(st.Lines) == 0 {
				t.Fatal("expected raw output lines")
			}
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	s.TracertStop(id)
	t.Fatal("tracert job did not finish in time")
}

func TestPingLocalhost(t *testing.T) {
	r := (&Service{}).Ping("127.0.0.1", 2)
	if r.Sent != 2 {
		t.Fatalf("sent=%d", r.Sent)
	}
	if r.Received < 1 {
		t.Fatalf("expected at least one echo reply on localhost: %+v", r)
	}
}

func TestPingLocalhostLargePayload(t *testing.T) {
	if rtt, ok := pingOnceSize("127.0.0.1", 2*time.Second, 8192); !ok {
		t.Fatalf("8 KB localhost echo failed; reply buffer must grow with payload (rtt=%d)", rtt)
	}
}

func TestSplitPSArgsPreservesQuotedNames(t *testing.T) {
	got := splitPSArgs(`-Wait 8 -Iface "Ethernet 2" -Target 'A B'`)
	want := []string{"-Wait", "8", "-Iface", "Ethernet 2", "-Target", "A B"}
	if len(got) != len(want) {
		t.Fatalf("splitPSArgs()=%q want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("splitPSArgs()[%d]=%q want %q", i, got[i], want[i])
		}
	}
}

func TestIPCheckLocalhost(t *testing.T) {
	r := (&Service{}).IPCheck("127.0.0.1")
	if !r.Online {
		t.Fatalf("localhost should be online: %+v", r)
	}
}

func TestSessions(t *testing.T) {
	r := (&Service{}).Sessions()
	if r.Total <= 0 {
		t.Skip("no sessions parsed on this platform/output")
	}
}

func TestTracertParse(t *testing.T) {
	h := hopRe.FindStringSubmatch("  1    <1 ms    2 ms    3 ms  192.168.0.1")
	if h == nil {
		t.Fatal("hop line not parsed")
	}
	if h[1] != "1" {
		t.Fatalf("ttl=%s", h[1])
	}
	if ipRe.FindString(h[2]) != "192.168.0.1" {
		t.Fatalf("ip parse: %s", h[2])
	}
}

func TestPingMultiListAndCIDR(t *testing.T) {
	s := &Service{}
	r := s.PingMulti("127.0.0.1, 127.0.0.2", 2, 800, 32, 32)
	if len(r) != 2 {
		t.Fatalf("expected 2 summaries, got %d", len(r))
	}
	if r[0].Sent != 2 || !r[0].Alive || r[0].Received < 1 {
		t.Fatalf("localhost should reply: %+v", r[0])
	}
	c := s.PingMulti("127.0.0.0/30", 1, 800, 32, 32)
	if len(c) != 2 {
		t.Fatalf("cidr /30 should expand to 2 hosts, got %d", len(c))
	}
}

func TestPingMultiJobProgressAndStop(t *testing.T) {
	s := &Service{}
	id := s.StartPingMulti("127.0.0.0/30", 1, 800, 32, 4)
	deadline := time.Now().Add(20 * time.Second)
	var st PingMultiState
	for {
		st = s.PingMultiStatus(id)
		if !st.Running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not finish: %+v", st)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if st.Total != 2 || st.Scanned != 2 || len(st.Results) != 2 {
		t.Fatalf("unexpected totals: %+v", st)
	}
	if st.Alive < 1 || st.Results[0].Target != "127.0.0.1" {
		t.Fatalf("localhost alive + IP-sorted results expected: %+v", st.Results)
	}
	bad := s.StartPingMulti("999.1.1.1/33", 1, 500, 32, 4)
	if bs := s.PingMultiStatus(bad); bs.Running || bs.Error == "" {
		t.Fatalf("invalid CIDR must surface error: %+v", bs)
	}
	// 停止需幂等并置 Stopped，且作业能在超时内收尾
	id2 := s.StartPingMulti("127.0.0.0/24", 3, 800, 32, 8)
	s.PingMultiStop(id2)
	s.PingMultiStop(id2)
	deadline = time.Now().Add(20 * time.Second)
	for {
		st2 := s.PingMultiStatus(id2)
		if !st2.Running {
			if !st2.Stopped {
				t.Fatalf("stopped flag lost: %+v", st2)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("stop did not end job")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// TCP Ping：本地监听验证握手计数与日志（start_tcp_ping host/port/count/timeoutSec 对齐）
func TestTCPPingJob(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("listener unavailable: %v", err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	s := &Service{}
	id := s.StartPing("127.0.0.1", 2, 50, 1000, 32, port)
	deadline := time.Now().Add(10 * time.Second)
	for {
		st := s.PingStatus(id)
		if !st.Running {
			if st.Mode != "tcp" || st.Sent != 2 || st.Received != 2 || st.LossPct != 0 {
				t.Fatalf("tcp ping should connect twice: %+v", st)
			}
			joined := strings.Join(st.Log, "\n")
			if !strings.Contains(joined, "开始 TCP Ping") || !strings.Contains(joined, "TCP 连接 127.0.0.1") {
				t.Fatalf("tcp log lines missing: %s", joined)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("tcp ping job timeout")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// 端口扫描：本地双监听验证开放识别、时延与按端口排序
func TestPortScanJobOpenDetect(t *testing.T) {
	listen := func() (net.Listener, int) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Skipf("listener unavailable: %v", err)
		}
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				c.Close()
			}
		}()
		return ln, ln.Addr().(*net.TCPAddr).Port
	}
	ln1, p1 := listen()
	defer ln1.Close()
	ln2, p2 := listen()
	defer ln2.Close()
	lo, hi := p1, p2
	if lo > hi {
		lo, hi = hi, lo
	}
	s := &Service{}
	// 故意逆序传入，验证快照按端口升序
	id := s.PortScanStart("127.0.0.1", fmt.Sprintf("%d,%d", hi, lo), 4, 800)
	deadline := time.Now().Add(15 * time.Second)
	for {
		st := s.PortScanStatus(id)
		if !st.Running {
			if st.Total != 2 || st.Scanned != 2 || st.OpenCount != 2 || len(st.Ports) != 2 {
				t.Fatalf("expected 2 open ports: %+v", st)
			}
			if st.Ports[0].Port != lo || st.Ports[1].Port != hi {
				t.Fatalf("ports not sorted: %+v", st.Ports)
			}
			for _, p := range st.Ports {
				// 回环握手在 Windows 计时粒度下可能测得 0ms，只校验非负与识别字段
				if p.Service == "" || p.Category == "" || p.LatencyMs < 0 {
					t.Fatalf("identification/latency missing: %+v", p)
				}
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("port scan job timeout")
		}
		time.Sleep(80 * time.Millisecond)
	}
}

// 内网测速：内置 TCP 服务端 + 客户端回环打流，验证真实吞吐非零
func TestLanSpeedLoopback(t *testing.T) {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("listener unavailable: %v", err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	probe.Close()
	s := &Service{}
	srvID := s.LanServerStart("127.0.0.1", port, "tcp")
	defer s.LanServerStop(srvID)
	time.Sleep(400 * time.Millisecond)
	if sv := s.LanServerStatus(srvID); !sv.Running {
		t.Fatalf("server not running: %+v", sv)
	}
	id := s.LanSpeedStart("127.0.0.1", port, 2, 2, "down", "tcp")
	deadline := time.Now().Add(20 * time.Second)
	for {
		st := s.LanSpeedStatus(id)
		if !st.Running {
			if st.Error != "" {
				t.Fatalf("lan speed error: %s (logs %v)", st.Error, st.Lines)
			}
			if st.DownloadMbps <= 0 {
				t.Fatalf("expected non-zero loopback throughput: %+v", st)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("lan speed job timeout")
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// 会话测试：本地监听实测并发爬坡、峰值、停止原因与连接释放
func TestSessionRampLocal(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("listener unavailable: %v", err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) { time.Sleep(8 * time.Second); c.Close() }(c)
		}
	}()
	s := &Service{}
	id := s.SessionStart(ln.Addr().String(), "主服务器", 5, 4, 20, 5)
	deadline := time.Now().Add(20 * time.Second)
	for {
		st := s.SessionStatus(id)
		if !st.Running {
			if st.Success < 20 || st.Fail > 0 {
				t.Fatalf("expected at least 20 successful connections: %+v", st)
			}
			if st.StopReason != "已达最大连接" {
				t.Fatalf("unexpected stop reason: %s", st.StopReason)
			}
			if st.Peak <= 0 || st.Released != st.Success {
				t.Fatalf("peak/release mismatch: peak=%d released=%d success=%d", st.Peak, st.Released, st.Success)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("session ramp timeout")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestTracertRTTParse(t *testing.T) {
	m := hopRe.FindStringSubmatch("  3     5 ms     4 ms    <1 ms  10.0.0.1")
	if m == nil {
		t.Fatal("hop line not parsed")
	}
	rs := rttRe.FindAllStringSubmatch(m[2], -1)
	if len(rs) != 3 {
		t.Fatalf("expected 3 RTT samples, got %d", len(rs))
	}
	if ipRe.FindString(m[2]) != "10.0.0.1" {
		t.Fatalf("ip parse: %s", m[2])
	}
}

func TestGeoLocalNoNetwork(t *testing.T) {
	g := (&Service{}).Geo("192.168.1.1")
	if !g.Local || g.Label != "局域网" {
		t.Fatalf("private IP must be labelled locally: %+v", g)
	}
}

func TestGeoPublicOnline(t *testing.T) {
	g := (&Service{}).Geo("223.5.5.5")
	if g.Label == "" {
		t.Skipf("public geo lookup unavailable (offline/blocked): %+v", g)
	}
	t.Logf("public geo: %+v", g)
}

func TestParsePSKVSpeedLine(t *testing.T) {
	text := "[speed] mode=domestic_public (下载：国内镜像 CDN 5MB Range)\r\n" +
		"[speed] download node=tencent-mirror url=https://mirrors.cloud.tencent.com/ubuntu/ls-lR.gz bytes=5000000 time=0.55s mbps=72.1\r\n" +
		"[speed] down_mbps=72.1 up_mbps=skipped download_node=tencent-mirror (国内镜像 CDN 口径，仅供参考)\r\n"
	kv := parsePSKV(text)
	for k, want := range map[string]string{
		"down_mbps": "72.1", "up_mbps": "skipped", "download_node": "tencent-mirror",
		"bytes": "5000000", "mode": "domestic_public",
	} {
		if kv[k] != want {
			t.Fatalf("kv[%s]=%q want %q (all=%v)", k, kv[k], want, kv)
		}
	}
}

func TestWifiProfilesDiag(t *testing.T) {
	s := &Service{}
	p := s.WifiProfiles()
	t.Logf("profiles=%d %v", len(p), p)
	all := s.WifiAllProfiles()
	t.Logf("all=%d", len(all))
	for _, r := range all {
		t.Logf("ssid=%s auth=%q hasKey=%v", r.SSID, r.Auth, r.Password != "")
	}
}

func TestWifiAllProfilesBatch(t *testing.T) {
	s := &Service{}
	rows := s.WifiAllProfiles()
	t.Logf("batch rows=%d", len(rows))
	for i, r := range rows {
		if i >= 3 {
			break
		}
		t.Logf("ssid=%s auth=%q hasKey=%v", r.SSID, r.Auth, r.Password != "")
	}
	if len(rows) == 0 {
		t.Skip("no saved Wi-Fi profiles or WLAN service unavailable on this machine")
	}
}

func TestRunPSSelfCheck(t *testing.T) {
	dir := t.TempDir()
	r := (&Service{}).RunPS(dir, "check", "", "")
	if r.Raw == "" {
		t.Fatalf("expected script output: %+v", r)
	}
	if _, ok := r.KV["os"]; !ok && len(r.KV) == 0 {
		t.Logf("no key=value parsed (ok if selftest prints prose): %s", r.Raw)
	}
}
