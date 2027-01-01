package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withPythonProbe stubs the interpreter probe for discovery tests and resets
// the resolver cache around each test. ok is keyed by pythonInterp.String().
func withPythonProbe(t *testing.T, ok map[string]bool) *int {
	t.Helper()
	calls := 0
	old := pythonProbeFn
	pythonProbeFn = func(p pythonInterp) bool {
		calls++
		return ok[p.String()]
	}
	resetPythonInterp()
	t.Cleanup(func() {
		pythonProbeFn = old
		resetPythonInterp()
	})
	return &calls
}

// fakePython creates a file that stands in for an interpreter executable.
// size 0 is the Microsoft Store alias shape (0-byte WindowsApps stub).
func fakePython(t *testing.T, dir, name string, size int) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, make([]byte, size), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// F28 follow-up: the 0-byte Store alias sits earlier in PATH than the real
// Python. Enumerating bare names (LookPath) only ever hits the alias, so the
// resolver must walk PATH directories and probe the real interpreter's full
// path behind it.
func TestResolvePythonFindsRealPythonBehindStoreAlias(t *testing.T) {
	aliasDir := t.TempDir()
	realDir := t.TempDir()
	alias := fakePython(t, aliasDir, "python.exe", 0) // 0-byte Store alias
	real := fakePython(t, realDir, "python.exe", 16)

	t.Setenv(netcfgPythonEnv, "")
	t.Setenv("PATH", aliasDir+string(os.PathListSeparator)+realDir)
	withPythonProbe(t, map[string]bool{real: true})

	got, err := resolvePython()
	if err != nil {
		t.Fatalf("resolvePython: %v (must reach the real python behind the alias %q)", err, alias)
	}
	if got.exe != real {
		t.Fatalf("resolved = %q, want the real python %q behind the alias %q", got.String(), real, alias)
	}
}

func TestResolvePythonCandidateOrderWithinPath(t *testing.T) {
	dir := t.TempDir()
	py3 := fakePython(t, dir, "python3.exe", 16)
	_ = fakePython(t, dir, "python.exe", 16)
	t.Setenv(netcfgPythonEnv, "")
	t.Setenv("PATH", dir)
	withPythonProbe(t, map[string]bool{py3: true})

	got, err := resolvePython()
	if err != nil {
		t.Fatalf("resolvePython: %v", err)
	}
	if got.exe != py3 {
		t.Fatalf("resolved = %q, want %q (python3 before python in the same directory)", got.String(), py3)
	}
}

func TestResolvePythonEnvOverrideWins(t *testing.T) {
	override := filepath.Join(t.TempDir(), "custom-python.exe")
	dir := t.TempDir()
	real := fakePython(t, dir, "python.exe", 16)
	t.Setenv(netcfgPythonEnv, override)
	t.Setenv("PATH", dir)
	withPythonProbe(t, map[string]bool{override: true, real: true})

	got, err := resolvePython()
	if err != nil {
		t.Fatalf("resolvePython: %v", err)
	}
	if got.String() != override {
		t.Fatalf("resolved = %q, want the TIMDFT_PYTHON override %q", got.String(), override)
	}
}

func TestResolvePythonNoneFoundIsActionable(t *testing.T) {
	t.Setenv(netcfgPythonEnv, "")
	t.Setenv("PATH", t.TempDir()) // no interpreter anywhere
	withPythonProbe(t, map[string]bool{})

	_, err := resolvePython()
	if err == nil {
		t.Fatal("expected an error when every candidate fails the probe")
	}
	msg := err.Error()
	for _, want := range []string{"no working Python", "TIMDFT_PYTHON"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q must mention %q", msg, want)
		}
	}
}

func TestResolvePythonCachesUntilReset(t *testing.T) {
	dir := t.TempDir()
	real := fakePython(t, dir, "python.exe", 16)
	t.Setenv(netcfgPythonEnv, "")
	t.Setenv("PATH", dir)
	calls := withPythonProbe(t, map[string]bool{real: true})

	if _, err := resolvePython(); err != nil {
		t.Fatalf("resolvePython: %v", err)
	}
	first := *calls
	if first == 0 {
		t.Fatal("probe must have been called")
	}
	if _, err := resolvePython(); err != nil {
		t.Fatalf("resolvePython second: %v", err)
	}
	if *calls != first {
		t.Fatalf("probe called %d times on the cached path, want %d", *calls, first)
	}
	resetPythonInterp()
	if _, err := resolvePython(); err != nil {
		t.Fatalf("resolvePython after reset: %v", err)
	}
	if *calls == first {
		t.Fatal("probe must run again after resetPythonInterp")
	}
}

// probePython is the real thing: a missing executable must fail, never be
// mistaken for a working interpreter.
func TestProbePythonRejectsMissingExecutable(t *testing.T) {
	if probePython(pythonInterp{exe: "timdft-definitely-missing-python-xyz"}) {
		t.Fatal("a missing interpreter must not pass the probe")
	}
}
