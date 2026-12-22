//go:build windows

package mcpclient

import (
	"os/exec"
	"syscall"
)

// hideConsole prevents a visible console window when the GUI process spawns a
// console-subsystem child (e.g. npx.cmd for @playwright/mcp). Without
// CREATE_NO_WINDOW + HideWindow every spawn / reconnect flashes a cmd window.
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}