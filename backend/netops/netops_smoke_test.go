package netops

import "testing"

func TestPingLocalhost(t *testing.T) {
	r := (&Service{}).Ping("127.0.0.1", 2)
	if r.Sent != 2 {
		t.Fatalf("sent=%d", r.Sent)
	}
	if r.Received < 1 {
		t.Fatalf("expected at least one echo reply on localhost: %+v", r)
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