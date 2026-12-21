package session

import "sync"

// embedRect is the target rectangle (physical pixels, relative to the app
// window's client area) where the embedded device-browser view is shown.
type embedRect struct {
	X, Y, W, H int
}

// browserEmbedState is the platform-neutral bookkeeping for embedding the
// browser window inside the TIMDFT app window. The platform-specific Win32
// work lives in browser_embed_windows.go.
type browserEmbedState struct {
	mu         sync.Mutex
	parent     uintptr // app main window HWND
	chrome     uintptr // browser top-level window HWND
	host       uintptr // our clipping host child window HWND
	origStyle  uintptr // Chrome's original GWL_STYLE before embedding
	rect       embedRect
	rectSet    bool // false = view hidden (inactive tab / zero rect)
	cropTop    int  // Chrome browser UI height to crop (title bar / address bar / infobars)
	cropSide   int  // Chrome side frame to crop
	attaching  bool // a find-window goroutine is running
	standalone bool // user asked for a standalone window
	// Last geometry pushed to the child windows (lets repeated rect reports
	// only re-raise the host z-order without re-moving Chrome).
	applied         bool
	appliedRect     embedRect
	appliedCropTop  int
	appliedCropSide int
	appliedOX       int
	appliedOY       int
}