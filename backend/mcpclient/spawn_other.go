//go:build !windows

package mcpclient

import "os/exec"

// hideConsole is a no-op on non-Windows platforms (no console-window concept).
func hideConsole(cmd *exec.Cmd) {}