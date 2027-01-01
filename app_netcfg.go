package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/junzhoublog/timdft/backend/platform"
)

// netcfgPythonEnv lets the user pin the interpreter used by the NetCfg
// validator (a python.exe path, or a launcher like "py" — extra arguments
// belong in the candidates below, not in the variable).
const netcfgPythonEnv = "TIMDFT_PYTHON"

// pythonProbeTimeout bounds the interpreter probe: a hung shim must not stall
// validation forever.
const pythonProbeTimeout = 5 * time.Second

// pythonInterp is a resolved interpreter command: the executable plus any
// leading arguments (the Windows py launcher needs "-3").
type pythonInterp struct {
	exe  string
	args []string
}

func (p pythonInterp) String() string {
	if len(p.args) == 0 {
		return p.exe
	}
	return p.exe + " " + strings.Join(p.args, " ")
}

var (
	pythonInterpMu     sync.Mutex
	pythonInterpCached *pythonInterp
	// pythonProbeFn is the probe used by resolvePython; swapped in tests.
	pythonProbeFn = probePython
)

// pythonCandidates lists interpreters in priority order:
//  1. the explicit TIMDFT_PYTHON override;
//  2. the Windows py launcher (when installed), with "-3";
//  3. every PATH directory's python3/python executable, in PATH order.
//
// Step 3 enumerates PATH directories instead of probing bare command names:
// exec.LookPath stops at the FIRST match, and on Windows a 0-byte Microsoft
// Store alias (WindowsApps\python.exe, which answers "Python was not found"
// with exit 9009) usually sits BEFORE the real Python in PATH — probing
// "python" by name only ever reached the alias and never the interpreter
// later in PATH (F28 follow-up, 2026-12-31). 0-byte files are skipped up
// front as the alias shape; everything else is verified by probePython.
func pythonCandidates() []pythonInterp {
	var out []pythonInterp
	if p := strings.TrimSpace(os.Getenv(netcfgPythonEnv)); p != "" {
		out = append(out, pythonInterp{exe: p})
	}
	if p, err := exec.LookPath("py"); err == nil {
		out = append(out, pythonInterp{exe: p, args: []string{"-3"}})
	}
	names := []string{"python3.exe", "python.exe"}
	if runtime.GOOS != "windows" {
		names = []string{"python3", "python"}
	}
	seen := make(map[string]bool)
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		dir = strings.Trim(strings.TrimSpace(dir), `"`)
		if dir == "" {
			continue
		}
		for _, name := range names {
			cand := filepath.Join(dir, name)
			if seen[cand] {
				continue
			}
			seen[cand] = true
			fi, err := os.Stat(cand)
			if err != nil || fi.IsDir() || fi.Size() == 0 {
				// Missing, a directory, or the 0-byte Store alias — never a
				// real interpreter, skip without spawning it.
				continue
			}
			out = append(out, pythonInterp{exe: cand})
		}
	}
	return out
}

// probePython reports whether p really runs Python >= 3.7: the candidate
// must exit 0 from a trivial version check. The Store alias exits 9009 with a
// "Python was not found" message, a missing launcher errors out — both fail
// the probe and the next candidate is tried.
func probePython(p pythonInterp) bool {
	ctx, cancel := context.WithTimeout(context.Background(), pythonProbeTimeout)
	defer cancel()
	args := append(append([]string(nil), p.args...), "-c",
		"import sys; sys.exit(0 if sys.version_info >= (3, 7) else 1)")
	cmd := exec.CommandContext(ctx, p.exe, args...)
	platform.HideConsoleWindow(cmd)
	cmd.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8")
	return cmd.Run() == nil
}

// resolvePython finds a working Python 3.7+ interpreter and caches it. On
// total failure the error names every attempted candidate so the user sees
// an actionable message instead of a Store alias hint.
func resolvePython() (pythonInterp, error) {
	pythonInterpMu.Lock()
	defer pythonInterpMu.Unlock()
	if pythonInterpCached != nil {
		return *pythonInterpCached, nil
	}
	cands := pythonCandidates()
	tried := make([]string, 0, len(cands))
	for _, c := range cands {
		tried = append(tried, c.String())
		if pythonProbeFn(c) {
			cc := c
			pythonInterpCached = &cc
			return c, nil
		}
	}
	return pythonInterp{}, fmt.Errorf(
		"no working Python 3.7+ interpreter found (tried: %s); install Python 3 or set %s to a python.exe path",
		strings.Join(tried, ", "), netcfgPythonEnv)
}

// resetPythonInterp drops the cached interpreter so the next resolve retries
// discovery (used when a previously working interpreter stops working).
func resetPythonInterp() {
	pythonInterpMu.Lock()
	pythonInterpCached = nil
	pythonInterpMu.Unlock()
}

// netcfgValidate 生成后自动预检回灌：调用技能内 validate_config.py，
// 返回严重/警告/提示与行号及结论（生成后不再依赖 AI 自觉执行校验）。
func (a *App) netcfgValidate(vendor, script string) (string, error) {
	validator := a.findNetcfgValidator()
	if validator == "" {
		return "", fmt.Errorf("validate_config.py not found (netcfg-studio skill not seeded)")
	}
	tmpFile, err := os.CreateTemp("", "timdft-netcfg-*.txt")
	if err != nil {
		return "", err
	}
	tmp := tmpFile.Name()
	defer os.Remove(tmp)
	if _, err := tmpFile.WriteString(script); err != nil {
		_ = tmpFile.Close()
		return "", err
	}
	if err := tmpFile.Close(); err != nil {
		return "", err
	}
	args := []string{validator, tmp}
	if strings.TrimSpace(vendor) != "" {
		args = append(args, "--vendor", strings.TrimSpace(vendor))
	}
	return runNetcfgValidator(args)
}

// runNetcfgValidator runs the validator through the first working interpreter
// (F28). Interpreter discovery happens here instead of exec'ing a bare
// "python": on Windows the Store alias shadowing PATH's real Python made every
// validation fail with exit 9009 and blocked the whole five-step flow.
//
// A cached interpreter that turns out to be the Store alias (path or alias
// changed after discovery) triggers one re-discovery.
func runNetcfgValidator(validatorArgs []string) (string, error) {
	interp, err := resolvePython()
	if err != nil {
		return "", fmt.Errorf("netcfg validator: %w", err)
	}
	for attempt := 0; ; attempt++ {
		text, exitCode, startErr := execValidatorOnce(interp, validatorArgs)
		if exitCode != 9009 || attempt >= 1 {
			// exitCode 0/1/2 are the script's own verdicts (1 = critical
			// findings, 2 = input error) and travel in the report text.
			_ = startErr
			return text, nil
		}
		// The Store alias answered: drop the cached interpreter and rescan.
		resetPythonInterp()
		next, rerr := resolvePython()
		if rerr != nil {
			return "", fmt.Errorf("netcfg validator: %w", rerr)
		}
		if next.String() == interp.String() {
			return text, nil
		}
		interp = next
	}
}

// execValidatorOnce runs validate_config.py with one interpreter. exitCode is
// the process exit code (0/1/2 from the script, 9009 from the Windows Store
// alias, -1 when the process could not be started at all). The returned text
// preserves the original report shape: on any process error the "(validator
// exit: …)" suffix is appended, which netcfgAccepted reads as not accepted.
func execValidatorOnce(interp pythonInterp, validatorArgs []string) (text string, exitCode int, startErr error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	args := append(append([]string(nil), interp.args...), validatorArgs...)
	cmd := exec.CommandContext(ctx, interp.exe, args...)
	platform.HideConsoleWindow(cmd)
	cmd.Env = append(os.Environ(), "PYTHONUTF8=1", "PYTHONIOENCODING=utf-8")
	out, err := cmd.CombinedOutput()
	text = string(out)
	if err == nil {
		return text, 0, nil
	}
	text += fmt.Sprintf("\n(validator exit: %v)", err)
	if ee, ok := err.(*exec.ExitError); ok {
		return text, ee.ExitCode(), nil
	}
	return text, -1, err
}

// findNetcfgValidator 定位技能内的 validate_config.py（首启释放的技能目录优先，
// 其后是开发仓库路径）。
func (a *App) findNetcfgValidator() string {
	candidates := []string{
		filepath.Join(a.dataDir, "skills", ".system", "netcfg-studio", "scripts", "validate_config.py"),
		filepath.Join(a.dataDir, "skills", "netcfg-studio", "scripts", "validate_config.py"),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
