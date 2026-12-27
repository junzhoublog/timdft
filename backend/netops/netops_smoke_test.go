package netops

import (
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
