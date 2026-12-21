// Package cdpbridge provides a fixed-port local TCP proxy that forwards to the
// active browser session's (random) CDP port, so external CDP clients such as
// @playwright/mcp can use a stable --cdp-endpoint regardless of which port the
// browser happened to bind.
package cdpbridge

import (
	"errors"
	"io"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// Proxy listens on a fixed loopback port and forwards every connection to the
// current target CDP port.
type Proxy struct {
	ln     net.Listener
	port   int
	target atomic.Int64
	once   sync.Once
	done   chan struct{}
}

// Start binds the fixed loopback port. Returns the proxy (nil on failure).
func Start(fixedPort int) *Proxy {
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(fixedPort)))
	if err != nil {
		return nil
	}
	p := &Proxy{ln: ln, port: fixedPort, done: make(chan struct{})}
	go p.acceptLoop()
	return p
}

// Port returns the fixed listening port.
func (p *Proxy) Port() int { return p.port }

// SetTarget updates the backend CDP port new connections are forwarded to.
func (p *Proxy) SetTarget(port int) { p.target.Store(int64(port)) }

func (p *Proxy) acceptLoop() {
	for {
		c, err := p.ln.Accept()
		if err != nil {
			// Only stop when the listener is closed; transient accept errors
			// must not permanently kill the proxy.
			select {
			case <-p.done:
				return
			default:
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		go p.handle(c)
	}
}

func (p *Proxy) handle(c net.Conn) {
	defer c.Close()
	t := int(p.target.Load())
	if t <= 0 {
		return
	}
	up, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(t)), 2*time.Second)
	if err != nil {
		return
	}
	defer up.Close()
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(up, c); done <- struct{}{} }()
	go func() { _, _ = io.Copy(c, up); done <- struct{}{} }()
	<-done
}

// Stop closes the listener.
func (p *Proxy) Stop() {
	p.once.Do(func() {
		close(p.done)
		_ = p.ln.Close()
	})
}