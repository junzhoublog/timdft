//go:build !windows

package session

import "fmt"

// EmbedIn is Windows-only: other platforms keep the dedicated browser window.
func (s *BrowserSession) EmbedIn(parent uintptr, x, y, w, h int) error {
	return fmt.Errorf("embedded browser view is only supported on Windows")
}

func (s *BrowserSession) Unembed() error { return nil }

func (s *BrowserSession) releaseEmbed() {}