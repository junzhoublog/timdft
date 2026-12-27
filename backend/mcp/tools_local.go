package mcp

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// 本地 shell 与设备终端隔离（F12）：内置 AI 的「执行命令」若目标是本地解释器
// （python / node / powershell / cmd / bash 等），不得逐行写进串口/Telnet/设备
// CLI。仅当目标会话没有 shell（网络设备 CLI）时才改投到本机 local 终端；
// SSH 到 Linux/Windows 主机的会话保持原行为（远端解释器仍可用）。

var localShellPrefixes = []string{
	"python", "python3", "py", "pip", "pip3",
	"node", "npm", "npx",
	"powershell", "pwsh", "cmd", "cmd.exe",
	"bash", "sh", "wsl", "git",
}

func isLocalShellCommand(cmd string) bool {
	t := strings.ToLower(strings.TrimSpace(cmd))
	if t == "" {
		return false
	}
	for _, p := range localShellPrefixes {
		if t == p || strings.HasPrefix(t, p+" ") || strings.HasPrefix(t, p+"\t") {
			return true
		}
	}
	return false
}

// shouldUseLocalShell decides whether cmd must run in a local shell instead of
// the target device CLI (SessionShell=="" means a network-device CLI).
func (s *Server) shouldUseLocalShell(sessionID, cmd string) bool {
	if s.env.SessionShell == nil || s.env.SessionShell(sessionID) != "" {
		return false
	}
	return isLocalShellCommand(cmd)
}

// execLocalShell runs cmd in a lazily-created local PowerShell terminal,
// reusing it across calls. Output is returned verbatim; failures reset the
// cached terminal so the next call recreates it. The id is kept on the Server
// (no package-level state, so tests stay isolated).
func (s *Server) execLocalShell(ctx context.Context, req *mcp.CallToolRequest, cmd string) (string, error) {
	s.mu.Lock()
	id := s.localID
	s.mu.Unlock()
	if id == "" && s.env.OpenTerminal != nil {
		var err error
		id, err = s.env.OpenTerminal("", "local", "")
		if err != nil {
			return "", err
		}
		s.mu.Lock()
		s.localID = id
		s.mu.Unlock()
	}
	if id == "" {
		return "", &localShellError{"local terminal is unavailable"}
	}
	out, err := s.runForeground(ctx, id, cmd, 120000)
	if err != nil {
		// Terminal may have been closed by the user: drop it so the next call
		// recreates instead of failing forever.
		s.mu.Lock()
		s.localID = ""
		s.mu.Unlock()
	}
	return out, err
}

type localShellError struct{ msg string }

func (e *localShellError) Error() string { return e.msg }
