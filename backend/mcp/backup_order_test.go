package mcp

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestNetdevCommandCreatesBackupBeforeExecution(t *testing.T) {
	device := newFakeDevice("<H3C>")
	device.on("screen-length disable", "screen-length disabled\n<H3C>")
	device.on("display current-configuration", fakeValidConfig())
	s := newNetdevTestServer(device)
	backupDir := t.TempDir()
	s.env.BackupsDir = func() string { return backupDir }

	_, out, err := s.toolUnitermExecFg(context.Background(), nil, fgExecIn{SessionID: "s1", Command: "screen-length disable"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"display current-configuration", "screen-length disable"}
	if wires := device.wires(); !reflect.DeepEqual(wires, want) {
		t.Fatalf("command order = %v, want %v", wires, want)
	}
	if out.SavedBackup == "" {
		t.Fatal("first-login backup path was not returned")
	}
}

type failingBackupDevice struct{ *fakeDevice }

func (f *failingBackupDevice) StartForeground(sessionID, command string, hardLimitMs int) (string, error) {
	if command == "display current-configuration" {
		return "", errors.New("backup failed")
	}
	return f.fakeDevice.StartForeground(sessionID, command, hardLimitMs)
}

func TestNetdevBackupFailureBlocksUserCommand(t *testing.T) {
	base := newFakeDevice("<H3C>")
	device := &failingBackupDevice{base}
	s := newNetdevTestServer(base)
	s.env.Foreground = device
	backupDir := t.TempDir()
	s.env.BackupsDir = func() string { return backupDir }

	_, _, err := s.toolUnitermExecFg(context.Background(), nil, fgExecIn{SessionID: "s1", Command: "vlan 10"})
	if err == nil {
		t.Fatal("user command ran without a first-login baseline")
	}
	if wires := base.wires(); len(wires) != 0 {
		t.Fatalf("user command reached the device after backup failure: %v", wires)
	}
}
