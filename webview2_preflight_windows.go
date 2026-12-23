//go:build windows

package main

import (
	"unsafe"

	"github.com/junzhoublog/timdft/backend/log"
	"github.com/junzhoublog/timdft/backend/session"
	"github.com/junzhoublog/timdft/backend/webviewembed"
	"golang.org/x/sys/windows"
)

// preflightWebView2 reports whether the GUI can run. Without the WebView2
// Evergreen Runtime the Wails main window never presents and the process
// looks like a silent hang ("copied to another PC, no response"). Detect it
// before application.New and show a clear Win32 prompt instead.
func preflightWebView2() bool {
	if webviewembed.RuntimeAvailable() {
		return true
	}
	// Registry-only detection can false-negative on fixed/per-user WebView2
	// installs. A Chromium browser (Edge/Chrome) implies a usable engine — don't
	// hard-block startup in that case (would reintroduce "won't open").
	if _, err := session.BrowserExecutablePath(); err == nil {
		return true
	}
	log.Writef("WebView2 Evergreen Runtime missing; aborting startup with user prompt")
	msg := "TIMDFT 需要 Microsoft WebView2 Runtime 才能显示界面。\n当前系统未安装，程序无法启动。\n\n请安装 WebView2 Runtime（或 Microsoft Edge）后重试：\nhttps://developer.microsoft.com/microsoft-edge/webview2/"
	title := "TIMDFT 缺少运行依赖"
	mb := windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW")
	// MB_OK | MB_ICONERROR | MB_TOPMOST so the dialog is visible even when
	// launched from a context with no foreground window.
	mb.Call(0,
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(msg))),
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(title))),
		0x00000000|0x00000010|0x00040000)
	return false
}