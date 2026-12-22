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
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"sync"
	"syscall"
	"unsafe"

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
	pGetWindowRect    = user32.NewProc("GetWindowRect")
	pGetDC            = user32.NewProc("GetDC")
	pReleaseDC        = user32.NewProc("ReleaseDC")
	gdi32             = windows.NewLazySystemDLL("gdi32.dll")
	pCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject           = gdi32.NewProc("SelectObject")
	pBitBlt                 = gdi32.NewProc("BitBlt")
	pGetDIBits              = gdi32.NewProc("GetDIBits")
	pDeleteObject           = gdi32.NewProc("DeleteObject")
	pDeleteDC               = gdi32.NewProc("DeleteDC")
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

// winRect mirrors the Win32 RECT (screen coordinates).
type winRect struct{ left, top, right, bottom int32 }

// bitmapInfoHeader mirrors BITMAPINFOHEADER for GetDIBits (32bpp top-down).
type bitmapInfoHeader struct {
	Size          uint32
	Width, Height int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPels, YPels  int32
	ClrUsed       uint32
	ClrImportant  uint32
}

const (
	srccopy      = 0x00CC0020
	dibRGBColors = 0
)

// SnapshotPNG captures the child's current on-screen content as a PNG data
// URL. Used as a freeze-frame shown in the browser area while main-webview
// overlays (menus/dialogs) are open, so the page stays visible under them.
func (v *View) SnapshotPNG() (string, error) {
	var out string
	var serr error
	application.InvokeSync(func() {
		var r winRect
		if rc, _, _ := pGetWindowRect.Call(v.hwnd, uintptr(unsafe.Pointer(&r))); rc == 0 {
			serr = fmt.Errorf("get window rect failed")
			return
		}
		w := int(r.right - r.left)
		h := int(r.bottom - r.top)
		if w <= 0 || h <= 0 {
			serr = fmt.Errorf("empty child rect")
			return
		}
		screenDC, _, _ := pGetDC.Call(0)
		if screenDC == 0 {
			serr = fmt.Errorf("get screen dc failed")
			return
		}
		defer pReleaseDC.Call(0, screenDC)
		memDC, _, _ := pCreateCompatibleDC.Call(screenDC)
		if memDC == 0 {
			serr = fmt.Errorf("create compatible dc failed")
			return
		}
		defer pDeleteDC.Call(memDC)
		bmp, _, _ := pCreateCompatibleBitmap.Call(screenDC, uintptr(w), uintptr(h))
		if bmp == 0 {
			serr = fmt.Errorf("create compatible bitmap failed")
			return
		}
		defer pDeleteObject.Call(bmp)
		old, _, _ := pSelectObject.Call(memDC, bmp)
		if bb, _, _ := pBitBlt.Call(memDC, 0, 0, uintptr(w), uintptr(h), screenDC, uintptr(r.left), uintptr(r.top), srccopy); bb == 0 {
			serr = fmt.Errorf("bitblt failed")
			return
		}
		pSelectObject.Call(memDC, old)
		var bi bitmapInfoHeader
		bi.Size = uint32(unsafe.Sizeof(bi))
		bi.Width = int32(w)
		bi.Height = -int32(h) // top-down
		bi.Planes = 1
		bi.BitCount = 32
		bi.Compression = 0 // BI_RGB
		pixels := make([]byte, w*h*4)
		if gd, _, _ := pGetDIBits.Call(memDC, bmp, 0, uintptr(h), uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&bi)), dibRGBColors); gd == 0 {
			serr = fmt.Errorf("getdibits failed")
			return
		}
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for i := 0; i < w*h; i++ {
			// DIB is BGRA; NRGBA wants RGBA.
			img.Pix[i*4+0] = pixels[i*4+2]
			img.Pix[i*4+1] = pixels[i*4+1]
			img.Pix[i*4+2] = pixels[i*4+0]
			img.Pix[i*4+3] = 255
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			serr = err
			return
		}
		out = "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	})
	return out, serr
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