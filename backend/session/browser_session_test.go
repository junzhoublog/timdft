package session

import (
	"strings"
	"testing"
)

func TestBrowserURL(t *testing.T) {
	cases := []struct {
		host string
		port int
		want string
	}{
		{"192.168.1.1", 0, "http://192.168.1.1"},
		{"192.168.1.1", 8080, "http://192.168.1.1:8080"},
		{"https://192.168.1.1", 0, "https://192.168.1.1"},
		{"https://192.168.1.1/web", 0, "https://192.168.1.1/web"},
		{"http://10.0.0.1:8081", 0, "http://10.0.0.1:8081"},
		{"", 0, ""}, // no start URL: open the browser, user types the address
		{"  ", 0, ""},
	}
	for _, c := range cases {
		got := BrowserURL(ConnectionConfig{Host: c.host, Port: c.port})
		if got != c.want {
			t.Errorf("BrowserURL(%q, %d) = %q, want %q", c.host, c.port, got, c.want)
		}
	}
}

func TestBrowserProfileDirIsStableAndSafe(t *testing.T) {
	a := browserProfileDir("conn-123")
	b := browserProfileDir("conn-123")
	if a != b {
		t.Fatalf("profile dir not stable: %q vs %q", a, b)
	}
	if !strings.Contains(a, "browser-profiles") {
		t.Fatalf("profile dir missing marker: %q", a)
	}
	if got := browserProfileDir("conn/../../evil"); strings.Contains(got, "..") {
		t.Fatalf("profile dir not sanitized: %q", got)
	}
	if got := browserProfileDir(""); !strings.Contains(got, "default") {
		t.Fatalf("empty id should map to default: %q", got)
	}
}

func TestBrowserExecutableAvailable(t *testing.T) {
	exe, err := browserExecutable()
	if err != nil {
		t.Skipf("no browser on this machine: %v", err)
	}
	if exe == "" {
		t.Fatal("empty browser path")
	}
}

func TestProbeBrowserWithoutStartURL(t *testing.T) {
	msg, err := probeBrowser(ConnectionConfig{})
	if err != nil {
		t.Fatalf("probe without URL should succeed: %v", err)
	}
	if !strings.Contains(msg, "address bar") {
		t.Fatalf("probe message should explain typing the address: %q", msg)
	}
}