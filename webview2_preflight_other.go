//go:build !windows

package main

// preflightWebView2 is a no-op on non-Windows platforms (WebView2 is a
// Windows-only dependency; other OSes use their native webview engines).
func preflightWebView2() bool { return true }