package netops

import (
	"fmt"
	"net"
	"strings"
)

// WakeOnLan sends a magic packet to the given MAC (broadcast UDP 9).
func (s *Service) WakeOnLan(mac, broadcast string) error {
	mac = strings.TrimSpace(mac)
	clean := strings.NewReplacer(":", "", "-", "", ".", "", " ", "").Replace(mac)
	if len(clean) != 12 {
		return fmt.Errorf("invalid MAC: %s", mac)
	}
	var hw [6]byte
	for i := 0; i < 6; i++ {
		var b byte
		if _, err := fmt.Sscanf(clean[i*2:i*2+2], "%02x", &b); err != nil {
			return fmt.Errorf("invalid MAC: %s", mac)
		}
		hw[i] = b
	}
	pkt := make([]byte, 6+16*6)
	for i := 0; i < 6; i++ {
		pkt[i] = 0xFF
	}
	for i := 0; i < 16; i++ {
		copy(pkt[6+i*6:], hw[:])
	}
	if broadcast == "" {
		broadcast = "255.255.255.255"
	}
	addr, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(broadcast, "9"))
	if err != nil {
		return err
	}
	c, err := net.DialUDP("udp4", nil, addr)
	if err != nil {
		return err
	}
	defer c.Close()
	_, err = c.Write(pkt)
	return err
}