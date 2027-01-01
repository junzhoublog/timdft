package mcp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLocalPathGuard(t *testing.T) {
	root := t.TempDir()
	s := NewServer(Env{StateDir: func() string { return root }})
	inside := filepath.Join(root, "backups", "device.cfg")
	if err := os.MkdirAll(filepath.Dir(inside), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inside, []byte("vlan 10"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.allowLocalPath(inside); err != nil {
		t.Fatalf("inside path denied: %v", err)
	}
	if _, err := s.readConfigFileAllowed(inside); err != nil {
		t.Fatalf("inside config denied: %v", err)
	}
	outside := filepath.Join(filepath.Dir(root), "outside.cfg")
	if err := s.allowLocalPath(outside); err == nil {
		t.Fatal("outside path was allowed")
	}

	legacy := NewServer(Env{})
	if err := legacy.allowLocalPath(outside); err != nil {
		t.Fatalf("legacy test environment must remain unchanged: %v", err)
	}
}
