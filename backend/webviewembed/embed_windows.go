//go:build windows

// Package webviewembed hosts a real WebView2 child control inside the TIMDFT
// main window. The controller is created and driven on the Wails MAIN UI thread
// (STA) via application.InvokeSync/InvokeAsync — the same threading model Wails
// uses for its own WebView2 — so there is no cross-thread COM deadlock. It is
// the same Chromium engine as standalone Edge/Chrome, rendered in-process as a
// child HWND: smooth AND full-featured (--ignore-certificate-errors +
// --remote-debugging-port for CDP / @playwright/mcp).
package webviewembed

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/gorilla/websocket"
	"github.com/junzhoublog/timdft/backend/wv2/pkg/edge"
	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// RuntimeAvailable reports whether the WebView2 Evergreen Runtime is
// registered (EdgeUpdate Clients key, machine or user hive). The embedded
// child control cannot be created without it; the settings/browser banner
// uses this to offer an install link instead of failing silently.
func RuntimeAvailable() bool {
	// The Evergreen Runtime registers under EdgeUpdate\Clients; per-machine
	// installs land in the 32-bit view (SOFTWARE\WOW6432Node\...), per-user
	// installs in HKCU. WOW6432Node sits UNDER SOFTWARE, not above it.
	const suffix = `Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	paths := []string{
		`SOFTWARE\WOW6432Node\` + suffix,
		`SOFTWARE\` + suffix,
	}
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		for _, p := range paths {
			k, err := registry.OpenKey(root, p, registry.QUERY_VALUE)
			if err == nil {
				k.Close()
				return true
			}
		}
	}
	return false
}

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	pCreateWindowExW = user32.NewProc("CreateWindowExW")
	pDestroyWindow   = user32.NewProc("DestroyWindow")
	pMoveWindow      = user32.NewProc("MoveWindow")
	pShowWindow      = user32.NewProc("ShowWindow")
	pSetWindowPos    = user32.NewProc("SetWindowPos")
	pGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

const (
	wsChild        = 0x40000000
	wsVisible      = 0x10000000
	wsClipChildren = 0x02000000
	wsClipSiblings = 0x04000000
	swHide         = 0
	swShow         = 5
	hwndTop        = 0
	swpNoActivate  = 0x0010
	swpShowWindow  = 0x0040
	swpNoMove      = 0x0002
	swpNoSize      = 0x0001
)

// View is one embedded WebView2 child control (main-thread hosted).
type View struct {
	hwnd     uintptr
	chromium *edge.Chromium
	port     int
	once     sync.Once
}

// Create hosts a WebView2 child control under parent at rect (physical px) on
// the main UI thread. dataPath is a per-connection profile; cdpPort exposes
// DevTools for CDP / Playwright.
func Create(parent uintptr, x, y, w, h int, dataPath string, cdpPort int) (*View, error) {
	if parent == 0 {
		return nil, fmt.Errorf("parent window unavailable")
	}
	var v *View
	var cerr error
	application.InvokeSync(func() {
		hwnd := createChild(parent, x, y, w, h)
		if hwnd == 0 {
			cerr = fmt.Errorf("create child window failed")
			return
		}
		c := edge.NewChromium()
		c.DataPath = dataPath
		c.AdditionalBrowserArgs = []string{
			"--ignore-certificate-errors",
			"--remote-allow-origins=*",
			fmt.Sprintf("--remote-debugging-port=%d", cdpPort),
		}
		if !c.Embed(hwnd) {
			cerr = fmt.Errorf("webview2 embed failed")
			pDestroyWindow.Call(hwnd)
			return
		}
		v = &View{hwnd: hwnd, chromium: c, port: cdpPort}
	})
	if cerr != nil {
		return nil, cerr
	}
	if v == nil {
		return nil, fmt.Errorf("webview2 create returned nil")
	}
	return v, nil
}

// Navigate loads a URL (main thread).
func (v *View) Navigate(url string) {
	application.InvokeAsync(func() { v.chromium.Navigate(url) })
}

// SetRect repositions/resizes the child control (physical px, parent-client rel).
func (v *View) SetRect(x, y, w, h int) {
	application.InvokeAsync(func() {
		pMoveWindow.Call(v.hwnd, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1)
		v.chromium.Resize()
	})
}

// Show / Hide on tab switch and while main-webview overlays are open.
// Toggle the WebView2 controller's IsVisible, not just the HWND: hiding the
// HWND alone leaves the controller's visibility state untouched and the page
// does not repaint after it is shown again (observed as a blank browser area
// after the header menu closed).
func (v *View) Show() {
	application.InvokeAsync(func() {
		if c := v.chromium.GetController(); c != nil {
			_ = c.PutIsVisible(true)
		}
		pShowWindow.Call(v.hwnd, swShow)
		pSetWindowPos.Call(v.hwnd, hwndTop, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate|swpShowWindow)
		v.chromium.Resize()
	})
}
func (v *View) Hide() {
	application.InvokeAsync(func() {
		if c := v.chromium.GetController(); c != nil {
			_ = c.PutIsVisible(false)
		}
		pShowWindow.Call(v.hwnd, swHide)
	})
}

// SnapshotDataURL captures the embedded page via CDP Page.captureScreenshot.
// Unlike the earlier screen BitBlt, this is independent of window foreground /
// occlusion — a screen grab could include other apps' windows in the frame.
// Returns a PNG data URL.
func (v *View) SnapshotDataURL() (string, error) {
	if v.port == 0 {
		return "", fmt.Errorf("no CDP port")
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/json", v.port))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var list []struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		WS   string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return "", err
	}
	wsURL := ""
	for _, t := range list {
		if t.Type == "page" && t.WS != "" {
			wsURL = t.WS
			break
		}
	}
	if wsURL == "" {
		return "", fmt.Errorf("no page target on CDP port %d", v.port)
	}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	if err := conn.WriteJSON(map[string]any{"id": 1, "method": "Page.captureScreenshot", "params": map[string]any{"format": "png"}}); err != nil {
		return "", err
	}
	for {
		var msg struct {
			ID     int `json:"id"`
			Result struct {
				Data string `json:"data"`
			} `json:"result"`
		}
		if err := conn.ReadJSON(&msg); err != nil {
			return "", err
		}
		if msg.ID == 1 {
			if msg.Result.Data == "" {
				return "", fmt.Errorf("empty screenshot")
			}
			return "data:image/png;base64," + msg.Result.Data, nil
		}
	}
}

// Port returns the DevTools port.
func (v *View) Port() int { return v.port }

// Destroy tears down the control and its window (main thread).
func (v *View) Destroy() {
	v.once.Do(func() {
		application.InvokeAsync(func() { pDestroyWindow.Call(v.hwnd) })
	})
}

func createChild(parent uintptr, x, y, w, h int) uintptr {
	cls, _ := syscall.UTF16PtrFromString("STATIC")
	name, _ := syscall.UTF16PtrFromString("")
	hInst, _, _ := pGetModuleHandleW.Call(0)
	hwnd, _, _ := pCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(name)),
		wsChild|wsVisible|wsClipChildren|wsClipSiblings,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		parent, 0, hInst, 0)
	return hwnd
}