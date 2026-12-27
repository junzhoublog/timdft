package session

import (
	"net"
	"net/http"
	"net/url"
	"strconv"
)

// SystemProxyFor resolves the OS system proxy for reaching host:port through
// the injected resolver (the App passes its cached llmProxy: registry/system
// config, PAC scripts, HTTP(S)_PROXY env fallback). direct=true means the
// system resolved this target to a direct connection (no proxy / PAC DIRECT).
// Moved out of the App layer; the resolver is injected to keep this package
// free of App-level caching/settings dependencies.
func SystemProxyFor(host string, port int, resolve func(*http.Request) (*url.URL, error)) (*SocksProxy, bool, error) {
	req := &http.Request{URL: &url.URL{Scheme: "https", Host: net.JoinHostPort(host, strconv.Itoa(port))}}
	u, err := resolve(req)
	if err != nil {
		return nil, false, err
	}
	if u == nil || u.Host == "" {
		return nil, true, nil
	}
	switch u.Scheme {
	case "socks", "socks5":
		return &SocksProxy{Kind: "socks5", Host: u.Hostname(), Port: proxyPortDefault(u, 1080)}, false, nil
	default: // "http", "https"
		return &SocksProxy{Kind: "http", Host: u.Hostname(), Port: proxyPortDefault(u, 80)}, false, nil
	}
}

// proxyPortDefault extracts the port from a resolved proxy URL, falling back to
// the scheme's conventional default when the system config omitted it.
func proxyPortDefault(u *url.URL, fallback int) int {
	if n, err := strconv.Atoi(u.Port()); err == nil && n > 0 {
		return n
	}
	return fallback
}
