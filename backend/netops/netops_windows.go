//go:build windows

package netops

import (
	"bytes"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi         = windows.NewLazySystemDLL("iphlpapi.dll")
	pIcmpCreateFile  = iphlpapi.NewProc("IcmpCreateFile")
	pIcmpSendEcho    = iphlpapi.NewProc("IcmpSendEcho")
	pIcmpCloseHandle = iphlpapi.NewProc("IcmpCloseHandle")
	pSendARP         = iphlpapi.NewProc("SendARP")
)

type ipOptionInfo struct {
	Ttl, Tos, Flags, OptionsSize uint8
	OptionsData                  uintptr
}

type icmpEchoReply struct {
	Address       uint32
	Status        uint32
	RoundTripTime uint32
	DataSize      uint16
	Reserved      uint16
	Data          uintptr
	Options       ipOptionInfo
}

func ipv4ToU32(v net.IP) uint32 {
	return uint32(v[0]) | uint32(v[1])<<8 | uint32(v[2])<<16 | uint32(v[3])<<24
}

func resolve4(target string) net.IP {
	if ip := net.ParseIP(target); ip != nil {
		return ip.To4()
	}
	ips, err := net.LookupIP(target)
	if err != nil {
		return nil
	}
	for _, ip := range ips {
		if v := ip.To4(); v != nil {
			return v
		}
	}
	return nil
}

// pingOnce sends one ICMP echo with IcmpSendEcho (no admin required).
func pingOnce(target string, timeout time.Duration) (int64, bool) {
	return pingOnceSize(target, timeout, 32)
}

func pingOnceSize(target string, timeout time.Duration, size int) (int64, bool) {
	if size <= 0 {
		size = 32
	}
	if size > 65500 {
		size = 65500
	}
	v4 := resolve4(target)
	if v4 == nil {
		return 0, false
	}
	h, _, _ := pIcmpCreateFile.Call()
	if h == 0 {
		return 0, false
	}
	defer pIcmpCloseHandle.Call(h)
	payload := make([]byte, size)
	for i := range payload {
		payload[i] = byte('a' + i%26)
	}
	// IcmpSendEcho needs room for the reply struct, the echoed payload and
	// padding. A fixed 256-byte buffer made the 1/4/8 KB UI presets fail.
	reply := make([]byte, int(unsafe.Sizeof(icmpEchoReply{}))+len(payload)+8)
	ms := uint32(timeout / time.Millisecond)
	n, _, _ := pIcmpSendEcho.Call(h,
		uintptr(ipv4ToU32(v4)),
		uintptr(unsafe.Pointer(&payload[0])),
		uintptr(len(payload)),
		0,
		uintptr(unsafe.Pointer(&reply[0])),
		uintptr(len(reply)),
		uintptr(ms))
	if n == 0 {
		return 0, false
	}
	rep := (*icmpEchoReply)(unsafe.Pointer(&reply[0]))
	if rep.Status != 0 {
		return 0, false
	}
	return int64(rep.RoundTripTime), true
}

// sendARP resolves ip -> MAC on the local subnet via SendARP.
func sendARP(ip string) (string, error) {
	v4 := resolve4(ip)
	if v4 == nil {
		return "", errNoARP
	}
	mac := make([]byte, 6)
	macLen := uint32(6)
	r, _, _ := pSendARP.Call(uintptr(ipv4ToU32(v4)), 0,
		uintptr(unsafe.Pointer(&mac[0])), uintptr(unsafe.Pointer(&macLen)))
	if r != 0 || macLen == 0 {
		return "", errNoARP
	}
	var b strings.Builder
	for i := uint32(0); i < macLen; i++ {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(strconv.FormatUint(uint64(mac[i])>>4, 16))
		b.WriteString(strconv.FormatUint(uint64(mac[i])&0xf, 16))
	}
	return b.String(), nil
}

var errNoARP = &arpError{}

type arpError struct{}

func (*arpError) Error() string { return "no ARP reply" }

func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

// Keep bytes import used only if needed in future; reference to avoid lint.
var _ = bytes.MinRead
