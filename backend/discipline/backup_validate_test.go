package discipline

import (
	"os"
	"strings"
	"testing"
)

// O7: BackupStore.Save must refuse a capture that cannot be a complete running
// configuration — a 156-byte capture of a botched command once got stored as
// a baseline (ends in a CLI error line, no return/end).
func TestValidateBackup(t *testing.T) {
	good := "display current-configuration\n" +
		strings.Repeat("#\ninterface Vlan-interface1\n description test\n", 5) +
		"#\nreturn\n<H3C>\n"
	if err := ValidateBackup(good); err != nil {
		t.Fatalf("valid capture rejected: %v", err)
	}

	malformed := "<H3C>erase display current-configuration\n" +
		"<H3C>delete display current-configuration\n" +
		"                    ^\n" +
		" % Too many parameters found at '^' position.\n" +
		"<H3C>"
	if len(malformed) >= minBackupBytes {
		t.Fatalf("fixture drift: malformed sample is %d bytes", len(malformed))
	}

	cases := map[string]string{
		"empty":              "",
		"too small":          "display current-configuration\nreturn\n",
		"no return/end":      strings.Repeat("vlan 10\n", 40),
		"cli error line":     "display current-configuration\n" + strings.Repeat("#\nvlan 10\n", 10) + "% Unrecognized command found at '^' position.\nreturn\n",
		"o7 malformed trace": malformed,
	}
	for name, content := range cases {
		if err := ValidateBackup(content); err == nil {
			t.Errorf("%s: invalid capture accepted", name)
		}
	}

	// Cisco/IOS style captures end with "end".
	cisco := strings.Repeat("interface GigabitEthernet0/1\n switchport mode access\n", 6) + "end\n"
	if err := ValidateBackup(cisco); err != nil {
		t.Fatalf("end-terminated capture rejected: %v", err)
	}
	// A trailing prompt line after return is tolerated.
	if err := ValidateBackup(good + "Switch#"); err != nil {
		t.Fatalf("trailing prompt rejected: %v", err)
	}
}

func TestBackupStoreSaveRejectsInvalid(t *testing.T) {
	store := NewBackupStore(t.TempDir())
	if _, err := store.Save("H3C", "ok\n"); err == nil {
		t.Fatal("invalid capture was stored")
	}
	if store.HasBackup("H3C") {
		t.Fatal("a refused capture must not count as a backup")
	}
	good := strings.Repeat("vlan 10\n", 40) + "return\n"
	if _, err := store.Save("H3C", good); err != nil {
		t.Fatalf("valid capture refused: %v", err)
	}
	if !store.HasBackup("H3C") {
		t.Fatal("valid backup not recorded")
	}
}

// O11: the stored file must not carry the trailing echoed prompt line.
func TestBackupSaveTrimsTrailingPrompt(t *testing.T) {
	store := NewBackupStore(t.TempDir())
	content := strings.Repeat("vlan 10\n", 40) + "return\n<H3C>\n\n"
	path, err := store.Save("H3C", content)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.TrimSpace(string(raw))
	if strings.Contains(got, "<H3C>") {
		t.Fatalf("stored backup still carries the prompt line: %q", got[len(got)-20:])
	}
	if !strings.HasSuffix(got, "return") {
		t.Fatalf("stored backup must end with return, got %q", got[len(got)-20:])
	}
}
