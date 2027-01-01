package discipline

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// BackupStore manages first-login configuration backups: one raw
// display current-configuration capture per device, stored under a
// backups directory as <device>_<timestamp>.cfg. A device with any
// existing backup is never re-backed-up automatically.
type BackupStore struct {
	Dir string
}

// NewBackupStore returns a store rooted at dir (created lazily).
func NewBackupStore(dir string) *BackupStore {
	return &BackupStore{Dir: dir}
}

// sanitizeDevice keeps a device name usable as a file name.
func sanitizeDevice(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "device"
	}
	r := strings.NewReplacer(
		"/", "_", "\\", "_", ":", "_", "*", "_", "?", "_",
		"\"", "_", "<", "_", ">", "_", "|", "_", " ", "_",
	)
	return r.Replace(name)
}

// BackupPath returns the file path a backup of device would take now.
func (b *BackupStore) BackupPath(device string) string {
	return filepath.Join(b.Dir, fmt.Sprintf("%s_%s.cfg",
		sanitizeDevice(device), time.Now().Format("20060102-150405")))
}

// HasBackup reports whether device already has at least one backup.
func (b *BackupStore) HasBackup(device string) bool {
	entries, err := os.ReadDir(b.Dir)
	if err != nil {
		return false
	}
	prefix := sanitizeDevice(device) + "_"
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".cfg") {
			return true
		}
	}
	return false
}

// minBackupBytes is the sanity floor below which a capture cannot be a
// running configuration. The 156-byte malformed capture that became O7 was
// the error output of a botched command.
const minBackupBytes = 200

// isBackupPromptLine reports whether a line is a bare CLI prompt echoed at the
// tail of a read-back ("<H3C>", "[H3C]", "Switch#", "R1(config)#").
func isBackupPromptLine(line string) bool {
	s := strings.TrimSpace(line)
	if s == "" {
		return false
	}
	if strings.HasPrefix(s, "<") && strings.HasSuffix(s, ">") {
		return true
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		return true
	}
	if strings.HasSuffix(s, "#") && !strings.ContainsAny(s, " \t") {
		return true
	}
	return false
}

// ValidateBackup refuses a capture that cannot be a complete running
// configuration (O7): a 156-byte capture of a botched command once got stored
// as a baseline — it ended in a CLI error and carried no return/end line.
// Such a file as baseline turns every later diff into noise and a rollback
// reference into a trap. Save runs this check for every backup, automatic or
// explicit.
func ValidateBackup(content string) error {
	trimmed := strings.TrimSpace(strings.ReplaceAll(content, "\r\n", "\n"))
	if trimmed == "" {
		return fmt.Errorf("backup is empty")
	}
	if len(trimmed) < minBackupBytes {
		return fmt.Errorf("backup is unexpectedly small (%d bytes); refusing to store a partial capture", len(trimmed))
	}
	lines := strings.Split(trimmed, "\n")
	end := len(lines) - 1
	for end >= 0 && (isBackupPromptLine(lines[end]) || strings.TrimSpace(lines[end]) == "") {
		end--
	}
	if end < 0 {
		return fmt.Errorf("backup carries no configuration text")
	}
	last := strings.TrimSpace(lines[end])
	if low := strings.ToLower(last); low != "return" && low != "end" {
		return fmt.Errorf("backup does not end with return/end (last line %q); refusing to store a partial capture", last)
	}
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "%") {
			msg := t
			if len(msg) > 80 {
				msg = msg[:80] + "…"
			}
			return fmt.Errorf("backup contains a CLI error line (%q); refusing to store", msg)
		}
	}
	return nil
}

// trimBackupTail removes trailing blank lines and echoed prompt lines
// ("<H3C>", "[H3C]", "Switch#") a read-back leaves after return/end (O11).
func trimBackupTail(content string) string {
	norm := strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(norm, "\n")
	end := len(lines) - 1
	for end >= 0 {
		s := strings.TrimSpace(lines[end])
		if s == "" || isBackupPromptLine(s) {
			end--
			continue
		}
		break
	}
	if end < 0 {
		return ""
	}
	return strings.Join(lines[:end+1], "\n")
}

// Save stores a raw configuration capture for device.
func (b *BackupStore) Save(device, content string) (string, error) {
	if err := ValidateBackup(content); err != nil {
		return "", err
	}
	content = trimBackupTail(content)
	if err := os.MkdirAll(b.Dir, 0o755); err != nil {
		return "", err
	}
	path := b.BackupPath(device)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// FirstLoginBackup stores content only when device has no backup yet.
// Returns the stored path and whether it was a first backup.
func (b *BackupStore) FirstLoginBackup(device, content string) (string, bool, error) {
	if b.HasBackup(device) {
		return "", false, nil
	}
	path, err := b.Save(device, content)
	if err != nil {
		return "", false, err
	}
	return path, true, nil
}

// Entry is one backup listing row.
type Entry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime string `json:"modTime"`
}

// List returns backups for device, newest first.
func (b *BackupStore) List(device string) []Entry {
	entries, err := os.ReadDir(b.Dir)
	if err != nil {
		return nil
	}
	prefix := sanitizeDevice(device) + "_"
	var out []Entry
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), prefix) || !strings.HasSuffix(e.Name(), ".cfg") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, Entry{
			Name:    e.Name(),
			Path:    filepath.Join(b.Dir, e.Name()),
			Size:    info.Size(),
			ModTime: info.ModTime().Format("2006-01-02 15:04:05"),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ModTime > out[j].ModTime })
	return out
}
