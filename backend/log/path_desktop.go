//go:build !android

package log

import (
	"os"
	"path/filepath"
)

// logPath returns the desktop log location (~/.uniterm/uniterm.log).
func logPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "timdft.log"
	}
	return filepath.Join(home, ".timdft", "timdft.log")
}
