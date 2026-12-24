//go:build !windows

package netops

import (
	"errors"
	"os/exec"
	"regexp"
	"strconv"
	"time"
)

var errNoARP = errors.New("ARP is Windows-only in this toolbox")

var pingRTT = regexp.MustCompile(`time[=<]([\d.]+)\s*ms`)

func pingOnce(target string, timeout time.Duration) (int64, bool) {
	secs := int(timeout / time.Second)
	if secs < 1 {
		secs = 1
	}
	out, err := exec.Command("ping", "-c", "1", "-W", strconv.Itoa(secs), target).Output()
	if err != nil {
		return 0, false
	}
	m := pingRTT.FindSubmatch(out)
	if m == nil {
		return 0, false
	}
	f, err := strconv.ParseFloat(string(m[1]), 64)
	if err != nil {
		return 0, false
	}
	return int64(f), true
}

func pingOnceSize(target string, timeout time.Duration, size int) (int64, bool) {
	return pingOnce(target, timeout)
}

func sendARP(string) (string, error) { return "", errNoARP }

func hideConsole(cmd *exec.Cmd) {}