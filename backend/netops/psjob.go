package netops

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// PSJobState is the pollable state of an asynchronous netops.ps1 run.
type PSJobState struct {
	ID     string   `json:"id"`
	Action string   `json:"action"`
	Done   bool     `json:"done"`
	Result PSResult `json:"result"`
}

type psJob struct {
	cmd    *exec.Cmd
	result PSJobState
}

var (
	psJobsMu sync.Mutex
	psJobs   = map[string]*psJob{}
	psSeq    int
)

// PSStart launches netops.ps1 in the background and returns a job id. Unlike
// RunPS (synchronous, up to 6 minutes), the caller can poll PSStatus and cancel
// with PSStop — needed for long-running actions such as the session ramp test.
func (s *Service) PSStart(dataDir, action, target, extra string) string {
	psJobsMu.Lock()
	psSeq++
	id := fmt.Sprintf("ps-%d-%d", time.Now().UnixMilli(), psSeq)
	j := &psJob{}
	j.result = PSJobState{ID: id, Action: action}
	psJobs[id] = j
	psJobsMu.Unlock()
	go s.runPSJob(id, dataDir, action, target, extra)
	return id
}

func (s *Service) runPSJob(id string, dataDir, action, target, extra string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	args := []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", s.psScriptPath(dataDir), action}
	if strings.TrimSpace(target) != "" {
		args = append(args, target)
	}
	if strings.TrimSpace(extra) != "" {
		args = append(args, splitPSArgs(extra)...)
	}
	cmd := exec.CommandContext(ctx, "powershell", args...)
	hideConsole(cmd)
	cmd.Env = append(cmd.Environ(), "PYTHONUTF8=1")
	psJobsMu.Lock()
	j := psJobs[id]
	if j != nil {
		j.cmd = cmd
	}
	psJobsMu.Unlock()

	b, err := cmd.CombinedOutput()
	res := PSResult{Action: action, KV: map[string]string{}, Raw: decodeBytes(b)}
	res.KV = parsePSKV(res.Raw)
	if err != nil {
		if ctx.Err() != nil {
			res.Error = "已停止"
		} else {
			res.Error = err.Error()
		}
	}
	psJobsMu.Lock()
	if j := psJobs[id]; j != nil {
		j.result.Done = true
		j.result.Result = res
	}
	psJobsMu.Unlock()
	scheduleJobCleanup(func() {
		psJobsMu.Lock()
		delete(psJobs, id)
		psJobsMu.Unlock()
	})
}

// PSStatus returns the job state (Done=false while running).
func (s *Service) PSStatus(id string) (PSJobState, bool) {
	psJobsMu.Lock()
	defer psJobsMu.Unlock()
	j, ok := psJobs[id]
	if !ok {
		return PSJobState{ID: id, Done: true, Result: PSResult{Error: "job not found"}}, false
	}
	return j.result, true
}

// PSStop kills the powershell process of a running job (idempotent).
func (s *Service) PSStop(id string) {
	psJobsMu.Lock()
	j := psJobs[id]
	psJobsMu.Unlock()
	if j == nil || j.cmd == nil || j.cmd.Process == nil {
		return
	}
	_ = j.cmd.Process.Kill()
}

// psScriptPath materializes the embedded script the same way RunPS does.
func (s *Service) psScriptPath(dataDir string) string {
	return psScriptPathFor(dataDir)
}
