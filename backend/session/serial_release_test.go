package session

import (
	"errors"
	"sync"
	"testing"
	"time"

	"go.bug.st/serial"
)

// fakeSerialPort records the release sequence so the ordering guarantees can be
// asserted without hardware. Read blocks until release is closed, which is how
// a real NoTimeout/long-timeout ReadFile behaves while the device is silent.
type fakeSerialPort struct {
	mu      sync.Mutex
	events  []string
	release chan struct{}
	entered chan struct{}
	once    sync.Once
	readErr error
	timeout time.Duration
}

func (p *fakeSerialPort) record(e string) {
	p.mu.Lock()
	p.events = append(p.events, e)
	p.mu.Unlock()
}

func (p *fakeSerialPort) snapshot() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.events...)
}

func (p *fakeSerialPort) has(e string) bool {
	for _, v := range p.snapshot() {
		if v == e {
			return true
		}
	}
	return false
}

func (p *fakeSerialPort) SetMode(*serial.Mode) error { return nil }

func (p *fakeSerialPort) Read([]byte) (int, error) {
	if p.entered != nil {
		p.once.Do(func() { close(p.entered) })
	}
	if p.readErr != nil {
		return 0, p.readErr
	}
	if p.release != nil {
		<-p.release
	}
	return 0, nil
}

func (p *fakeSerialPort) Write(b []byte) (int, error)          { return len(b), nil }
func (p *fakeSerialPort) Drain() error                         { return nil }
func (p *fakeSerialPort) ResetInputBuffer() error              { p.record("purge-rx"); return nil }
func (p *fakeSerialPort) ResetOutputBuffer() error             { p.record("purge-tx"); return nil }
func (p *fakeSerialPort) SetDTR(bool) error                    { return nil }
func (p *fakeSerialPort) SetRTS(bool) error                    { return nil }
func (p *fakeSerialPort) SetReadTimeout(t time.Duration) error { p.timeout = t; return nil }
func (p *fakeSerialPort) Break(time.Duration) error            { return nil }

func (p *fakeSerialPort) GetModemStatusBits() (*serial.ModemStatusBits, error) {
	return &serial.ModemStatusBits{}, nil
}

func (p *fakeSerialPort) Close() error { p.record("close"); return nil }

// TestSerialDisconnectDrainsThenPurgesThenCloses is the regression for the
// CH340 wedge: Disconnect used to call CloseHandle while readLoop was still
// blocked inside port.Read, leaving an overlapped IRP pending on a freed
// handle. The adapter then reported ERROR_GEN_FAILURE ("A device attached to
// the system is not functioning") until physically re-plugged. The release must
// be: reader leaves Read -> purge pending I/O -> close handle.
func TestSerialDisconnectDrainsThenPurgesThenCloses(t *testing.T) {
	p := &fakeSerialPort{release: make(chan struct{}), entered: make(chan struct{})}
	s := NewSerialSession("drain")
	s.port = p
	s.readDone = make(chan struct{})
	go s.readLoop()

	// Make sure the reader really is inside Read before disconnecting,
	// otherwise the quit check could win the race and hide the bug.
	select {
	case <-p.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("readLoop never entered port.Read")
	}

	done := make(chan struct{})
	go func() { _ = s.Disconnect(); close(done) }()

	select {
	case <-done:
		t.Fatal("Disconnect finished while the reader was still inside port.Read")
	case <-time.After(150 * time.Millisecond):
	}
	if p.has("close") {
		t.Fatal("CloseHandle ran before the reader drained")
	}

	close(p.release) // Read returns; readLoop observes quit and exits
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Disconnect did not finish after the reader drained")
	}

	got := p.snapshot()
	want := []string{"purge-rx", "purge-tx", "close"}
	if len(got) != len(want) {
		t.Fatalf("release sequence = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("release sequence = %v, want %v", got, want)
		}
	}
}

// TestSerialReadErrorDisconnectDoesNotDeadlock guards the re-entrant path:
// readLoop calls Disconnect itself on a read error, and Disconnect waits on
// readDone. Signalling must happen before that call, not via the defer.
func TestSerialReadErrorDisconnectDoesNotDeadlock(t *testing.T) {
	p := &fakeSerialPort{readErr: errors.New("device gone")}
	s := NewSerialSession("readerr")
	s.port = p
	s.readDone = make(chan struct{})
	go s.readLoop()

	deadline := time.After(2 * time.Second)
	for !p.has("close") {
		select {
		case <-deadline:
			t.Fatal("readLoop -> Disconnect deadlocked; handle never closed")
		case <-time.After(5 * time.Millisecond):
		}
	}
	if s.Status() != StatusDisconnected {
		t.Fatalf("status = %q, want disconnected", s.Status())
	}
}

// TestSerialReconnectAfterDisconnect is the regression for the sync.Once bug:
// a second Connect after Disconnect used to inherit a closed quit channel
// (the old reader's Once had fired), so the new readLoop exited instantly and
// the session sat silently dead with a leaked handle. Each generation must get
// fresh channels and disconnect exactly once.
func TestSerialReconnectAfterDisconnect(t *testing.T) {
	p1 := &fakeSerialPort{release: make(chan struct{}), entered: make(chan struct{})}
	s := NewSerialSession("reconnect")
	s.port = p1
	s.readDone = make(chan struct{})
	go s.readLoop()

	select {
	case <-p1.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first readLoop never entered port.Read")
	}
	if err := s.Disconnect(); err != nil {
		t.Fatalf("first Disconnect: %v", err)
	}
	if !p1.has("close") {
		t.Fatal("first port handle was not closed")
	}
	if s.Status() != StatusDisconnected {
		t.Fatalf("status = %q, want disconnected", s.Status())
	}
	if got := p1.snapshot(); len(got) != 3 { // purge-rx, purge-tx, close
		t.Fatalf("first release sequence = %v, want exactly one close", got)
	}

	// Emulate Connect's state for the second generation: fresh quit/readDone,
	// bumped generation. A stale closed quit would kill this reader instantly.
	s.mu.Lock()
	s.gen++
	s.quit = make(chan struct{})
	s.readDone = make(chan struct{})
	s.mu.Unlock()
	s.setStatus(StatusConnected)

	p2 := &fakeSerialPort{release: make(chan struct{}), entered: make(chan struct{})}
	s.port = p2
	go s.readLoop()

	select {
	case <-p2.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("second readLoop died instantly (stale quit from the first generation)")
	}
	close(p2.release) // let the second reader leave Read

	if err := s.Disconnect(); err != nil {
		t.Fatalf("second Disconnect: %v", err)
	}
	if !p2.has("close") {
		t.Fatal("second port handle was not closed")
	}
	if s.Status() != StatusDisconnected {
		t.Fatalf("status = %q, want disconnected", s.Status())
	}

	// A third Disconnect must be a no-op, not a double close of the newer port.
	if err := s.Disconnect(); err != nil {
		t.Fatalf("third Disconnect: %v", err)
	}
	if got := p2.snapshot(); len(got) != 3 {
		t.Fatalf("second release sequence = %v, want exactly one close", got)
	}
}

// TestSerialDisconnectWithoutReaderIsPrompt covers a port assigned before the
// reader started: there is nothing to drain, so shutdown must not pay the
// bounded wait.
func TestSerialDisconnectWithoutReaderIsPrompt(t *testing.T) {
	p := &fakeSerialPort{}
	s := NewSerialSession("noreader")
	s.port = p
	// readDone deliberately nil: readLoop never started.
	start := time.Now()
	if err := s.Disconnect(); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if el := time.Since(start); el > serialDrainTimeout/2 {
		t.Fatalf("Disconnect waited %v with no reader to drain", el)
	}
	if !p.has("close") {
		t.Fatal("handle was not closed")
	}
}
