//go:build !windows

package webviewembed

import "fmt"

// View is a stub on non-Windows platforms (embedded WebView2 is Windows-only).
type View struct{ port int }

func Create(parent uintptr, x, y, w, h int, dataPath string, cdpPort int) (*View, error) {
	return nil, fmt.Errorf("embedded WebView2 is only supported on Windows")
}

// RuntimeAvailable is false on non-Windows platforms (no WebView2 runtime).
func RuntimeAvailable() bool { return false }

func (v *View) Navigate(url string)      {}
func (v *View) SetRect(x, y, w, h int)   {}
func (v *View) Show()                    {}
func (v *View) Hide()                    {}
func (v *View) Port() int                { return v.port }
func (v *View) Destroy()                 {}