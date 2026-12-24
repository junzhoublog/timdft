//go:build !windows

package main

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// runProvisionCmd runs the provisioning child with a timeout, returning
// combined output for logs only (no console-window concept on non-Windows).
func runProvisionCmd(name string, env []string, args []string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}