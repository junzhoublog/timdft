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

// Save stores a raw configuration capture for device.
func (b *BackupStore) Save(device, content string) (string, error) {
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
