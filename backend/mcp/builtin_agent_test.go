package mcp

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestBuiltinAgentCommandUsesSharedVendorExecutor(t *testing.T) {
	device := newFakeDevice("<H3C>")
	device.on("display current-configuration", fakeValidConfig())
	s := newNetdevTestServer(device)
	backupDir := t.TempDir()
	s.env.BackupsDir = func() string { return backupDir }
	s.env.Policy = func() Policy { return PolicyConfirmAll }
	s.env.Approve = func(ApprovalRequest) error { return errors.New("duplicate backend approval") }

	out, err := s.ExecuteBuiltinAgentCommand(context.Background(), "s1", "vlan 10")
	if err != nil {
		t.Fatal(err)
	}
	if out == "" {
		t.Fatal("vendor execution returned no output")
	}
	want := []string{"display current-configuration", "vlan 10"}
	if wires := device.wires(); !reflect.DeepEqual(wires, want) {
		t.Fatalf("command order = %v, want %v", wires, want)
	}
}
