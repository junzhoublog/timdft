//go:build !windows

package wireshark

import "os/exec"

func hideConsole(cmd *exec.Cmd) {}
