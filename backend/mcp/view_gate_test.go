package mcp

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

// F31: read-level vendor commands must pass the gate too. Under confirm_all
// the user sees the confirmation; under confirm_write read stays free; the
// echoed-output backstop (anti-injection) fires at any risk.

func TestExecNetdevReadGatedUnderConfirmAll(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	dev.on("display clock", "10:26:43 UTC Fri 01/01/2021\n<H3C>")
	s := newNetdevTestServer(dev)
	s.env.Policy = func() Policy { return PolicyConfirmAll }
	approvals := 0
	s.env.Approve = func(ApprovalRequest) error { approvals++; return nil }

	if _, err := s.execNetdevCommand(context.Background(), nil, "s1", "display clock"); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if approvals != 1 {
		t.Fatalf("confirm_all must confirm read commands: approvals = %d, want 1", approvals)
	}
	if wires := dev.wires(); !reflect.DeepEqual(wires, []string{"display clock"}) {
		t.Fatalf("wire = %q, want [display clock]", wires)
	}
}

func TestExecNetdevReadDeniedUnderConfirmAllNeverSent(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	s := newNetdevTestServer(dev)
	s.env.Policy = func() Policy { return PolicyConfirmAll }
	s.env.Approve = func(ApprovalRequest) error { return errors.New("denied by user") }

	if _, err := s.execNetdevCommand(context.Background(), nil, "s1", "display clock"); err == nil {
		t.Fatal("denied read command must fail")
	}
	if wires := dev.wires(); len(wires) != 0 {
		t.Fatalf("denied read command must not reach the wire, got %q", wires)
	}
}

func TestExecNetdevReadFreeUnderConfirmWrite(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	dev.on("display clock", "10:26:43 UTC\n<H3C>")
	s := newNetdevTestServer(dev)
	s.env.Policy = func() Policy { return PolicyConfirmWrite }
	approvals := 0
	s.env.Approve = func(ApprovalRequest) error { approvals++; return nil }

	if _, err := s.execNetdevCommand(context.Background(), nil, "s1", "display clock"); err != nil {
		t.Fatalf("err = %v", err)
	}
	if approvals != 0 {
		t.Fatalf("confirm_write must not confirm read commands: approvals = %d", approvals)
	}
}

// The echoed rule applies to read-level commands too: a read command copied
// out of observed output must be confirmed even under bypass.
func TestExecNetdevEchoedReadCommandConfirmedUnderBypass(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	s := newNetdevTestServer(dev) // PolicyBypass
	approvals := 0
	s.env.Approve = func(ApprovalRequest) error { approvals++; return errors.New("denied by user") }
	s.noteObservedOutput("10:26:43 UTC Fri 01/01/2021\n<H3C>\n", "")

	if _, err := s.execNetdevCommand(context.Background(), nil, "s1", "UTC Fri 01/01/2021"); err == nil {
		t.Fatal("echoed read command must be blocked after the denial")
	}
	if approvals != 1 {
		t.Fatalf("echoed read command must ask for confirmation even under bypass: approvals = %d", approvals)
	}
	if wires := dev.wires(); len(wires) != 0 {
		t.Fatalf("denied echoed read command reached the wire: %q", wires)
	}
}

func TestExecNetdevPlainReadFreeUnderBypass(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	dev.on("display clock", "10:26:43 UTC\n<H3C>")
	s := newNetdevTestServer(dev)
	approvals := 0
	s.env.Approve = func(ApprovalRequest) error { approvals++; return nil }

	if _, err := s.execNetdevCommand(context.Background(), nil, "s1", "display clock"); err != nil {
		t.Fatalf("err = %v", err)
	}
	if approvals != 0 {
		t.Fatalf("bypass must not confirm non-echoed read commands: approvals = %d", approvals)
	}
}

// A failed climb retry used to leave the session in the system view: the retry
// preamble had already been sent. The terminal must be stepped back to the
// user view.
func TestExecNetdevFailedClimbRestoresUserView(t *testing.T) {
	dev := newFakeDevice("<H3C>")
	dev.on("display x",
		"% Unrecognized command found at '^' position.\n<H3C>",
		"[H3C]display x\n% Unrecognized command found at '^' position.\n[H3C]")
	dev.on("system-view", "System View: return to User View with Ctrl+Z.\n[H3C]")
	s := newNetdevTestServer(dev)

	out, err := s.execNetdevCommand(context.Background(), nil, "s1", "display x")
	if err == nil {
		t.Fatalf("both views rejected the command; want an error (wires=%q out=%q)", dev.wires(), out)
	}
	want := []string{"display x", "system-view", "display x", "return"}
	if wires := dev.wires(); !reflect.DeepEqual(wires, want) {
		t.Fatalf("wire = %q, want %q", wires, want)
	}
	dev.mu.Lock()
	prompt := dev.prompt
	dev.mu.Unlock()
	if prompt != "<H3C>" {
		t.Fatalf("view after failed climb = %q, want <H3C> (restored)", prompt)
	}
}
