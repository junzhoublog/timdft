package mcp

import (
	"strings"
	"testing"
	"time"
)

// simSaveDialog simulates an H3C Comware save dialog on a byte-streaming
// console: every character is echoed as it is typed, and lines are acted on
// when a newline arrives.
type simSaveDialog struct {
	state int // 0 user prompt, 1 "Are you sure?", 2 file name, 3 overwrite, 4 overwrite re-ask
	line  strings.Builder
	cbs   []func([]byte)
	wrote []string
}

func (d *simSaveDialog) Write(b []byte) error {
	d.wrote = append(d.wrote, string(b))
	for _, ch := range string(b) {
		if ch == '\n' || ch == '\r' {
			d.process()
			continue
		}
		d.line.WriteRune(ch)
		d.out(string(ch)) // character echo
	}
	return nil
}

func (d *simSaveDialog) process() {
	l := strings.TrimSpace(d.line.String())
	d.line.Reset()
	switch d.state {
	case 0:
		if l == "save" {
			d.state = 1
			d.out("\r\n<H3C>save\r\nThe current configuration will be written to the device. Are you sure? [Y/N]:")
		} else {
			d.out("\r\n<H3C>")
		}
	case 1:
		if l == "y" {
			d.state = 2
			d.out("\r\nPlease input the file name(*.cfg)[flash:/startup.cfg]\r\n(To leave the existing filename unchanged, press the enter key):")
		} else {
			d.out("\r\nBefore pressing ENTER you must choose 'YES' or 'NO'[Y/N]:")
		}
	case 2:
		d.state = 3
		d.out("\r\nflash:/startup.cfg exists, overwrite? [Y/N]:")
	case 3:
		if l == "y" {
			d.state = 0
			d.out("\r\nValidating file. Please wait...\r\nSaved the current configuration to mainboard device successfully.\r\n<H3C>")
		} else {
			d.state = 4
			d.out("\r\nBefore pressing ENTER you must choose 'YES' or 'NO'[Y/N]:")
		}
	case 4:
		if l == "y" {
			d.state = 0
			d.out("\r\nValidating file. Please wait...\r\nSaved the current configuration to mainboard device successfully.\r\n<H3C>")
		} else {
			d.out("\r\nBefore pressing ENTER you must choose 'YES' or 'NO'[Y/N]:")
		}
	}
}

// out delivers one byte per callback — a 9600-baud serial console streams the
// output that way, and the prompt logic must survive truncated lines.
func (d *simSaveDialog) out(s string) {
	for i := 0; i < len(s); i++ {
		for _, cb := range d.cbs {
			cb([]byte{s[i]})
		}
	}
}

func (d *simSaveDialog) OnData(cb func([]byte)) func()         { d.cbs = append(d.cbs, cb); return func() {} }
func (d *simSaveDialog) OnStatusChange(cb func(string)) func() { return func() {} }
func (d *simSaveDialog) Alive() bool                           { return true }
func (d *simSaveDialog) ForegroundShell() string               { return "" }

// O4: on a byte-streaming console the file-name prompt line passes through
// "Please input the file name(*.cfg)[flash:" — a tail ending with ':' that
// mentions the file name. The old unterminated-tail heuristic answered that
// truncated line with Enter, which the device consumed as the file-name
// default; every later answer then landed one prompt late and the dialog ended
// with a stray "y" on the prompt ("% Unrecognized command").
func TestJobSaveDialogByteStreamAnswersCleanly(t *testing.T) {
	reg := NewRegistry()
	dev := &simSaveDialog{}
	job, err := reg.StartArmedWithScreen(dev, "s1", "save", "\n", 3*time.Second, 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && len(dev.wrote) < 4 {
		time.Sleep(10 * time.Millisecond)
	}
	got := append([]string(nil), dev.wrote...)
	want := []string{"save\n", "y\n", "\n", "y\n"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("answers = %q, want %q", got, want)
	}
	// The dialog is complete; the device is back at its prompt with no further answer.
	time.Sleep(50 * time.Millisecond)
	if len(dev.wrote) != len(want) {
		t.Fatalf("extra write after save completed: %q", dev.wrote[len(want):])
	}
	if job != nil && job.state == StateRunning {
		reg.Interrupt(job.ID)
	}
}
