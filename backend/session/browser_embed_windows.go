//go:build windows

package session

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ── Embedded browser view (Windows, owner-overlay) ─────────────────
//
// The device browser is a real top-level Edge/Chrome window. To show it inside
// the TIMDFT tab we do NOT re-parent it (SetParent across processes causes a
// SendMessage deadlock: our thread waits on Chrome while Chrome waits on its
// new parent = our thread, freezing the whole app). Instead we set the app
// window as the browser's OWNER (GWLP_HWNDPARENT) and position it over the tab
// rectangle. Ownership only affects z-order / minimize-with-owner, not
// parent-child message routing, so there is no cross-process deadlock.
//
// The browser keeps its own title/address bar (visible inside the tab), so the
// user types the device address there. All window ops run on one locked thread.

var (
	user32                 = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows        = user32.NewProc("EnumWindows")
	procGetWindowThreadPID = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible    = user32.NewProc("IsWindowVisible")
	procGetClassNameW      = user32.NewProc("GetClassNameW")
	procGetWindowTextW     = user32.NewProc("GetWindowTextW")
	procSetWindowLongPtrW  = user32.NewProc("SetWindowLongPtrW")
	procGetWindowLongPtrW  = user32.NewProc("GetWindowLongPtrW")
	procSetWindowPos       = user32.NewProc("SetWindowPos")
	procShowWindow         = user32.NewProc("ShowWindow")
	procGetWindowRect      = user32.NewProc("GetWindowRect")
	procClientToScreen     = user32.NewProc("ClientToScreen")
	procPeekMessageW       = user32.NewProc("PeekMessageW")
	procTranslateMessage   = user32.NewProc("TranslateMessage")
	procDispatchMessageW   = user32.NewProc("DispatchMessageW")
)

const (
	gwlStyleIndex   = ^uintptr(15) // -16
	gwlExStyleIndex = ^uintptr(20) // -20
	gwlpHwndParent  = ^uintptr(8)  // -8 (owner)
	wsExToolWindow  = 0x00000080
	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoActivate   = 0x0010
	swpShowWindow   = 0x0040
	swpNoZOrder     = 0x0004
	hwndTop         = 0
	swHide          = 0
	swShow          = 5
	pmRemove        = 0x0001
	browserWinClass = "Chrome_WidgetWin_1"
)

type winRect struct{ Left, Top, Right, Bottom int32 }

type winPoint struct{ X, Y int32 }

// clientOriginScreen returns the screen coords of the parent window's client
// (0,0), so a client-relative tab rect can be placed as a top-level window.
func clientOriginScreen(parent uintptr) (int, int) {
	var pt winPoint
	procClientToScreen.Call(parent, uintptr(unsafe.Pointer(&pt)))
	return int(pt.X), int(pt.Y)
}

type winMsg struct {
	Hwnd    uintptr
	Message uint32
	_       uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	X, Y    int32
	_       uint32
}

var (
	embedActorOnce sync.Once
	embedActorCh   chan func()
)

func embedRun(fn func()) {
	embedActorOnce.Do(func() {
		embedActorCh = make(chan func(), 16)
		go func() {
			runtime.LockOSThread()
			var msg winMsg
			for f := range embedActorCh {
				f()
				for {
					r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, pmRemove)
					if r == 0 {
						break
					}
					procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
					procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
				}
			}
		}()
	})
	done := make(chan struct{})
	embedActorCh <- func() { defer close(done); fn() }
	<-done
}

func winIsVisible(hwnd uintptr) bool { r, _, _ := procIsWindowVisible.Call(hwnd); return r != 0 }

func winClassName(hwnd uintptr) string {
	buf := make([]uint16, 128)
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func winTitle(hwnd uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func winRectOf(hwnd uintptr) winRect {
	var rc winRect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	return rc
}

type findArgs struct {
	pids      map[uint32]bool
	best      uintptr
	bestArea  int64
	bestTitle bool
}

var (
	findMu  sync.Mutex
	findCur *findArgs
)

var enumCB = syscall.NewCallback(func(hwnd uintptr, l uintptr) uintptr {
	st := findCur
	if st == nil || !winIsVisible(hwnd) {
		return 1
	}
	var pid uint32
	procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if !st.pids[pid] || winClassName(hwnd) != browserWinClass {
		return 1
	}
	rc := winRectOf(hwnd)
	area := int64(rc.Right-rc.Left) * int64(rc.Bottom-rc.Top)
	if area <= 0 {
		return 1
	}
	hasTitle := winTitle(hwnd) != ""
	if (hasTitle && !st.bestTitle) || (hasTitle == st.bestTitle && area > st.bestArea) || st.best == 0 {
		st.best, st.bestArea, st.bestTitle = hwnd, area, hasTitle
	}
	return 1
})

func processTreePIDs(root uint32) map[uint32]bool {
	out := map[uint32]bool{root: true}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return out
	}
	defer windows.CloseHandle(snap)
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	if windows.Process32First(snap, &e) != nil {
		return out
	}
	type pp struct{ pid, parent uint32 }
	var all []pp
	for {
		all = append(all, pp{e.ProcessID, e.ParentProcessID})
		if windows.Process32Next(snap, &e) != nil {
			break
		}
	}
	for changed := true; changed; {
		changed = false
		for _, p := range all {
			if !out[p.pid] && out[p.parent] {
				out[p.pid] = true
				changed = true
			}
		}
	}
	return out
}

func findBrowserWindow(root uint32) uintptr {
	findMu.Lock()
	defer findMu.Unlock()
	findCur = &findArgs{pids: processTreePIDs(root)}
	procEnumWindows.Call(enumCB, 0)
	b := findCur.best
	findCur = nil
	return b
}

// ── Public API ─────────────────────────────────────────────────────

func (s *BrowserSession) processPID() uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd != nil && s.cmd.Process != nil {
		return uint32(s.cmd.Process.Pid)
	}
	return 0
}

// EmbedIn positions the (top-level, owned) browser window over the tab rect.
// Zero/negative size hides it. No SetParent → no cross-process deadlock.
func (s *BrowserSession) EmbedIn(parent uintptr, x, y, w, h int) error {
	if parent == 0 {
		return fmt.Errorf("app window handle unavailable")
	}
	s.embed.mu.Lock()
	s.embed.parent = parent
	if w <= 0 || h <= 0 {
		s.embed.rectSet = false
		chrome := s.embed.chrome
		s.embed.mu.Unlock()
		if chrome != 0 {
			embedRun(func() { procShowWindow.Call(chrome, swHide) })
		}
		return nil
	}
	s.embed.rect = embedRect{x, y, w, h}
	s.embed.rectSet = true
	s.embed.standalone = false
	chrome := s.embed.chrome
	ox, oy := clientOriginScreen(parent)
	same := s.embed.applied && s.embed.appliedRect == s.embed.rect && s.embed.appliedOX == ox && s.embed.appliedOY == oy
	if chrome != 0 && !same {
		s.embed.applied = true
		s.embed.appliedRect = s.embed.rect
		s.embed.appliedOX, s.embed.appliedOY = ox, oy
	}
	needAttach := chrome == 0 && !s.embed.attaching
	if needAttach {
		s.embed.attaching = true
	}
	rect := s.embed.rect
	s.embed.mu.Unlock()

	if chrome != 0 {
		if !same {
			embedRun(func() { placeOwned(chrome, parent, rect) })
		}
		return nil
	}
	if needAttach {
		go s.attachEmbed()
	}
	return nil
}

// placeOwned positions the owned top-level browser over the tab rect (screen
// coords = parent client origin + client-relative rect).
func placeOwned(chrome, parent uintptr, r embedRect) {
	ox, oy := clientOriginScreen(parent)
	procSetWindowPos.Call(chrome, hwndTop, uintptr(ox+r.X), uintptr(oy+r.Y), uintptr(r.W), uintptr(r.H), swpNoActivate|swpShowWindow)
}

func (s *BrowserSession) attachEmbed() {
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if s.Status() != StatusConnected {
			break
		}
		if pid := s.processPID(); pid != 0 {
			if chrome := findBrowserWindow(pid); chrome != 0 {
				s.finishAttach(chrome)
				return
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	s.embed.mu.Lock()
	s.embed.attaching = false
	s.embed.mu.Unlock()
}

func (s *BrowserSession) finishAttach(chrome uintptr) {
	s.embed.mu.Lock()
	parent := s.embed.parent
	if s.Status() != StatusConnected || parent == 0 || s.embed.standalone {
		s.embed.attaching = false
		s.embed.mu.Unlock()
		return
	}
	rect, rectSet := s.embed.rect, s.embed.rectSet
	s.embed.chrome = chrome
	s.embed.attaching = false
	s.embed.mu.Unlock()

	embedRun(func() {
		// owner = app main window
		procSetWindowLongPtrW.Call(chrome, gwlpHwndParent, parent)
		// hide from taskbar / alt-tab
		ex, _, _ := procGetWindowLongPtrW.Call(chrome, gwlExStyleIndex)
		procSetWindowLongPtrW.Call(chrome, gwlExStyleIndex, ex|wsExToolWindow)
		if rectSet {
			placeOwned(chrome, parent, rect)
		} else {
			procShowWindow.Call(chrome, swHide)
		}
	})
	s.embed.mu.Lock()
	if rectSet {
		ox, oy := clientOriginScreen(parent)
		s.embed.applied = true
		s.embed.appliedRect = rect
		s.embed.appliedOX, s.embed.appliedOY = ox, oy
	}
	s.embed.mu.Unlock()
}

// Unembed restores a normal top-level window (clears owner / tool-window).
func (s *BrowserSession) Unembed() error {
	s.embed.mu.Lock()
	chrome := s.embed.chrome
	s.embed.chrome = 0
	s.embed.attaching = false
	s.embed.rectSet = false
	s.embed.applied = false
	s.embed.standalone = true
	s.embed.mu.Unlock()
	if chrome == 0 {
		return nil
	}
	embedRun(func() {
		procSetWindowLongPtrW.Call(chrome, gwlpHwndParent, 0)
		ex, _, _ := procGetWindowLongPtrW.Call(chrome, gwlExStyleIndex)
		procSetWindowLongPtrW.Call(chrome, gwlExStyleIndex, ex &^ wsExToolWindow)
		procShowWindow.Call(chrome, swShow)
	})
	return nil
}

// releaseEmbed hides the owned window on disconnect (process is killed anyway).
func (s *BrowserSession) releaseEmbed() {
	s.embed.mu.Lock()
	chrome := s.embed.chrome
	s.embed.chrome = 0
	s.embed.attaching = false
	s.embed.rectSet = false
	s.embed.applied = false
	s.embed.mu.Unlock()
	if chrome != 0 {
		embedRun(func() {
			procSetWindowLongPtrW.Call(chrome, gwlpHwndParent, 0)
			procShowWindow.Call(chrome, swHide)
		})
	}
}