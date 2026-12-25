package localsrv

import (
	"crypto/md5"
	"encoding/binary"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

// SyslogConfig holds the parameters for the UDP syslog collector.
type SyslogConfig struct {
	Port           int    `json:"port"`
	Bind           string `json:"bind"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
}

// DHCPConfig holds the parameters for the lab DHCP server.
type DHCPConfig struct {
	Port           int    `json:"port"`
	Bind           string `json:"bind"`
	PoolStart      string `json:"poolStart"`
	PoolEnd        string `json:"poolEnd"`
	Netmask        string `json:"netmask"`
	Gateway        string `json:"gateway"`
	DNS            string `json:"dns"`
	LeaseSeconds   int    `json:"leaseSeconds"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
}

// RADIUSConfig holds the parameters for the PAP-only RADIUS test server.
type RADIUSConfig struct {
	Port           int    `json:"port"`
	Bind           string `json:"bind"`
	Secret         string `json:"secret"`
	Accounts       string `json:"accounts"` // "user:pass,user2:pass2"
	TimeoutSeconds int    `json:"timeoutSeconds"`
}

// Lease is one DHCP lease handed out.
type Lease struct {
	MAC    string `json:"mac"`
	IP     string `json:"ip"`
	Expire string `json:"expire"`
}

var (
	leaseMu sync.Mutex
	leases  = map[string]Lease{}
)

// DHCPLeases returns the current lease table (newest first).
func DHCPLeases() []Lease {
	leaseMu.Lock()
	defer leaseMu.Unlock()
	out := make([]Lease, 0, len(leases))
	for _, l := range leases {
		out = append(out, l)
	}
	return out
}

func bindAddr(bind string, port int) string {
	if bind == "" {
		bind = "0.0.0.0"
	}
	return fmt.Sprintf("%s:%d", bind, port)
}

// StartSyslogServer collects UDP syslog (RFC3164 / RFC5424) from network devices.
func (m *Manager) StartSyslogServer(cfg SyslogConfig) (string, error) {
	if cfg.Port <= 0 || cfg.Port > 65535 {
		return "", fmt.Errorf("invalid port: %d", cfg.Port)
	}
	id, ctx := m.newServer()
	addr, err := net.ResolveUDPAddr("udp", bindAddr(cfg.Bind, cfg.Port))
	if err != nil {
		m.finish(id)
		return "", err
	}
	c, err := net.ListenUDP("udp", addr)
	if err != nil {
		m.finish(id)
		return "", fmt.Errorf("listen UDP %d: %w", cfg.Port, err)
	}
	m.setStop(id, func() { _ = c.Close() })
	go func() {
		defer m.finish(id)
		m.state(ServiceSyslog, id, true)
		m.log(ServiceSyslog, id, fmt.Sprintf("Syslog 已启动 → %s:%d (UDP)", cfg.Bind, cfg.Port))
		if cfg.Port != 514 {
			m.log(ServiceSyslog, id, "标准 514 需管理员权限；5514 免提权，设备侧请把 syslog 端口改为该值")
		}
		buf := make([]byte, 65536)
		for {
			if ctx.Err() != nil {
				break
			}
			_ = c.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
			n, raddr, err := c.ReadFromUDP(buf)
			if err != nil {
				if ctx.Err() != nil {
					break
				}
				continue
			}
			msg := strings.TrimSpace(string(buf[:n]))
			sev, body := splitSyslog(msg)
			m.log(ServiceSyslog, id, fmt.Sprintf("[%s] %s %s", sev, raddr.IP.String(), body))
		}
		_ = c.Close()
		m.state(ServiceSyslog, id, false)
		m.log(ServiceSyslog, id, "Syslog 已停止")
	}()
	m.startTimeout(id, ServiceSyslog, cfg.TimeoutSeconds)
	return id, nil
}

var sevNames = []string{"emerg", "alert", "crit", "err", "warning", "notice", "info", "debug"}

func splitSyslog(msg string) (string, string) {
	if strings.HasPrefix(msg, "<") {
		if i := strings.Index(msg, ">"); i > 1 && i <= 5 {
			pri := 0
			for _, ch := range msg[1:i] {
				if ch < '0' || ch > '9' {
					return "info", msg
				}
				pri = pri*10 + int(ch-'0')
			}
			sev := pri % 8
			if sev < len(sevNames) {
				return sevNames[sev], strings.TrimSpace(msg[i+1:])
			}
		}
	}
	return "info", msg
}

// StartDHCPServer answers DISCOVER/REQUEST from a configured pool. Intended for
// lab networking and for spotting rogue DHCP behaviour; port 67 needs admin.
func (m *Manager) StartDHCPServer(cfg DHCPConfig) (string, error) {
	if cfg.Port <= 0 || cfg.Port > 65535 {
		return "", fmt.Errorf("invalid port: %d", cfg.Port)
	}
	start := net.ParseIP(cfg.PoolStart).To4()
	end := net.ParseIP(cfg.PoolEnd).To4()
	if start == nil || end == nil {
		return "", fmt.Errorf("池起始/结束必须是 IPv4 地址")
	}
	mask := net.ParseIP(cfg.Netmask).To4()
	if mask == nil {
		mask = net.IPv4(255, 255, 255, 0).To4()
	}
	gw := net.ParseIP(cfg.Gateway).To4()
	dns := net.ParseIP(cfg.DNS).To4()
	if dns == nil {
		dns = net.IPv4(223, 5, 5, 5).To4()
	}
	if cfg.LeaseSeconds <= 0 {
		cfg.LeaseSeconds = 3600
	}
	si := ipToU32(start)
	ei := ipToU32(end)
	if ei < si {
		return "", fmt.Errorf("池结束小于起始")
	}
	serverIP := firstLocalIPv4()

	id, ctx := m.newServer()
	addr, err := net.ResolveUDPAddr("udp", bindAddr(cfg.Bind, cfg.Port))
	if err != nil {
		m.finish(id)
		return "", err
	}
	c, err := net.ListenUDP("udp", addr)
	if err != nil {
		m.finish(id)
		return "", fmt.Errorf("listen UDP %d: %w", cfg.Port, err)
	}
	m.setStop(id, func() { _ = c.Close() })
	go func() {
		defer m.finish(id)
		m.state(ServiceDHCP, id, true)
		m.log(ServiceDHCP, id, fmt.Sprintf("DHCP 已启动 → %s:%d · 池 %s-%s · 租期 %ds", cfg.Bind, cfg.Port, cfg.PoolStart, cfg.PoolEnd, cfg.LeaseSeconds))
		if cfg.Port != 67 {
			m.log(ServiceDHCP, id, "真实组网请用 UDP 67 并以管理员运行；当前端口仅用于自测")
		}
		buf := make([]byte, 1500)
		for {
			if ctx.Err() != nil {
				break
			}
			_ = c.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
			n, raddr, err := c.ReadFromUDP(buf)
			if err != nil {
				if ctx.Err() != nil {
					break
				}
				continue
			}
			if n < 240 {
				continue
			}
			pkt := buf[:n]
			if binary.BigEndian.Uint32(pkt[236:240]) != 0x63825363 {
				continue
			}
			msgType, requested := dhcpOptions(pkt[240:])
			mac := fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", pkt[28], pkt[29], pkt[30], pkt[31], pkt[32], pkt[33])
			var offer uint32
			switch msgType {
			case 1: // DISCOVER
				offer = pickLease(si, ei, mac, serverIP, gw, mask)
				if offer == 0 {
					m.log(ServiceDHCP, id, "地址池已耗尽，无法回应 DISCOVER")
					continue
				}
				m.log(ServiceDHCP, id, fmt.Sprintf("DISCOVER %s → OFFER %s", mac, u32ToIP(offer)))
			case 3: // REQUEST
				offer = requested
				if offer == 0 {
					offer = ipToU32(net.IP(pkt[12:16]))
				}
				if offer == 0 || offer < si || offer > ei {
					offer = pickLease(si, ei, mac, serverIP, gw, mask)
				}
				if offer == 0 {
					continue
				}
				recordLease(mac, u32ToIP(offer).String(), cfg.LeaseSeconds)
				m.log(ServiceDHCP, id, fmt.Sprintf("REQUEST %s → ACK %s (租期 %ds)", mac, u32ToIP(offer), cfg.LeaseSeconds))
			default:
				continue
			}
			reply := buildDHCPReply(pkt, u32ToIP(offer), serverIP, mask, gw, dns, cfg.LeaseSeconds, msgType)
			dst := &net.UDPAddr{IP: raddr.IP, Port: 68}
			if raddr.Port != 67 && raddr.Port != 68 {
				dst.Port = raddr.Port
			}
			if binary.BigEndian.Uint16(pkt[10:12])&0x8000 != 0 || net.IP(pkt[12:16]).Equal(net.IPv4zero) {
				dst.IP = net.IPv4bcast
			}
			if _, err := c.WriteToUDP(reply, dst); err != nil {
				m.log(ServiceDHCP, id, fmt.Sprintf("发送失败: %v", err))
			}
		}
		_ = c.Close()
		m.state(ServiceDHCP, id, false)
		m.log(ServiceDHCP, id, "DHCP 已停止")
	}()
	m.startTimeout(id, ServiceDHCP, cfg.TimeoutSeconds)
	return id, nil
}

func dhcpOptions(b []byte) (byte, uint32) {
	var msgType byte
	var requested uint32
	for i := 0; i < len(b); {
		code := b[i]
		if code == 255 {
			break
		}
		if code == 0 {
			i++
			continue
		}
		if i+1 >= len(b) {
			break
		}
		l := int(b[i+1])
		if i+2+l > len(b) {
			break
		}
		val := b[i+2 : i+2+l]
		switch code {
		case 53:
			if l >= 1 {
				msgType = val[0]
			}
		case 50:
			if l == 4 {
				requested = binary.BigEndian.Uint32(val)
			}
		}
		i += 2 + l
	}
	return msgType, requested
}

func buildDHCPReply(req []byte, yiaddr, serverIP, mask, gw, dns net.IP, lease int, msgType byte) []byte {
	out := make([]byte, 240)
	copy(out, req[:240])
	out[0] = 2 // BOOTREPLY
	copy(out[16:20], yiaddr.To4())
	copy(out[20:24], serverIP.To4())
	out = append(out, 0x63, 0x82, 0x53, 0x63)
	replyType := byte(2)
	if msgType == 3 {
		replyType = 5
	}
	out = append(out, 53, 1, replyType)
	out = append(out, 54, 4)
	out = append(out, serverIP.To4()...)
	out = append(out, 51, 4)
	var lb [4]byte
	binary.BigEndian.PutUint32(lb[:], uint32(lease))
	out = append(out, lb[:]...)
	out = append(out, 1, 4)
	out = append(out, mask.To4()...)
	if gw != nil {
		out = append(out, 3, 4)
		out = append(out, gw.To4()...)
	}
	out = append(out, 6, 4)
	out = append(out, dns.To4()...)
	out = append(out, 255)
	for len(out) < 300 {
		out = append(out, 0)
	}
	return out
}

func pickLease(si, ei uint32, mac string, serverIP, gw, mask net.IP) uint32 {
	leaseMu.Lock()
	defer leaseMu.Unlock()
	if l, ok := leases[mac]; ok {
		v := ipToU32(net.ParseIP(l.IP))
		if v >= si && v <= ei {
			return v
		}
	}
	taken := map[uint32]bool{}
	for _, l := range leases {
		taken[ipToU32(net.ParseIP(l.IP))] = true
	}
	skip := map[uint32]bool{}
	for _, ip := range []net.IP{serverIP, gw} {
		if ip != nil {
			skip[ipToU32(ip)] = true
		}
	}
	network := si & ipToU32(mask)
	broadcast := network | ^ipToU32(mask)
	skip[network] = true
	skip[broadcast] = true
	for v := si; v <= ei; v++ {
		if taken[v] || skip[v] {
			continue
		}
		leases[mac] = Lease{MAC: mac, IP: u32ToIP(v).String(), Expire: time.Now().Add(time.Hour).Format("15:04:05")}
		return v
	}
	return 0
}

func recordLease(mac, ip string, lease int) {
	leaseMu.Lock()
	defer leaseMu.Unlock()
	leases[mac] = Lease{MAC: mac, IP: ip, Expire: time.Now().Add(time.Duration(lease) * time.Second).Format("15:04:05")}
}

func ipToU32(ip net.IP) uint32 {
	v := ip.To4()
	if v == nil {
		return 0
	}
	return binary.BigEndian.Uint32(v)
}

func u32ToIP(v uint32) net.IP {
	return net.IPv4(byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
}

func firstLocalIPv4() net.IP {
	if as, err := net.InterfaceAddrs(); err == nil {
		for _, a := range as {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() {
				return n.IP
			}
		}
	}
	return net.IPv4(127, 0, 0, 1)
}

// StartRADIUSServer answers Access-Request with PAP only. It exists to verify a
// switch/AP's RADIUS server address, port and shared secret — not as a
// production AAA server.
func (m *Manager) StartRADIUSServer(cfg RADIUSConfig) (string, error) {
	if cfg.Port <= 0 || cfg.Port > 65535 {
		return "", fmt.Errorf("invalid port: %d", cfg.Port)
	}
	if cfg.Secret == "" {
		return "", fmt.Errorf("共享密钥不能为空")
	}
	accounts := map[string]string{}
	for _, pair := range strings.Split(cfg.Accounts, ",") {
		pair = strings.TrimSpace(pair)
		if i := strings.Index(pair, ":"); i > 0 {
			accounts[strings.TrimSpace(pair[:i])] = strings.TrimSpace(pair[i+1:])
		}
	}
	if len(accounts) == 0 {
		return "", fmt.Errorf("至少配置一个测试账号 user:pass")
	}
	id, ctx := m.newServer()
	addr, err := net.ResolveUDPAddr("udp", bindAddr(cfg.Bind, cfg.Port))
	if err != nil {
		m.finish(id)
		return "", err
	}
	c, err := net.ListenUDP("udp", addr)
	if err != nil {
		m.finish(id)
		return "", fmt.Errorf("listen UDP %d: %w", cfg.Port, err)
	}
	m.setStop(id, func() { _ = c.Close() })
	go func() {
		defer m.finish(id)
		m.state(ServiceRADIUS, id, true)
		m.log(ServiceRADIUS, id, fmt.Sprintf("RADIUS 已启动 → %s:%d · PAP · 测试账号 %d 个", cfg.Bind, cfg.Port, len(accounts)))
		buf := make([]byte, 4096)
		for {
			if ctx.Err() != nil {
				break
			}
			_ = c.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
			n, raddr, err := c.ReadFromUDP(buf)
			if err != nil {
				if ctx.Err() != nil {
					break
				}
				continue
			}
			if n < 20 || buf[0] != 1 {
				continue
			}
			pkt := buf[:n]
			length := int(binary.BigEndian.Uint16(pkt[2:4]))
			if length > n {
				continue
			}
			authenticator := append([]byte{}, pkt[4:20]...)
			user, pass := radiusPAP(pkt[20:length], authenticator, cfg.Secret)
			ok := false
			if want, exists := accounts[user]; exists && want == pass {
				ok = true
			}
			code := byte(3) // Access-Reject
			if ok {
				code = 2 // Access-Accept
			}
			reply := radiusReply(code, pkt[1], authenticator, cfg.Secret)
			if _, err := c.WriteToUDP(reply, raddr); err != nil {
				m.log(ServiceRADIUS, id, fmt.Sprintf("发送失败: %v", err))
				continue
			}
			verdict := "Reject"
			if ok {
				verdict = "Accept"
			}
			m.log(ServiceRADIUS, id, fmt.Sprintf("%s 用户=%q 结果=%s", raddr.IP.String(), user, verdict))
		}
		_ = c.Close()
		m.state(ServiceRADIUS, id, false)
		m.log(ServiceRADIUS, id, "RADIUS 已停止")
	}()
	m.startTimeout(id, ServiceRADIUS, cfg.TimeoutSeconds)
	return id, nil
}

// radiusPAP extracts User-Name and decrypts the User-Password attribute.
func radiusPAP(attrs, authenticator []byte, secret string) (string, string) {
	var user string
	var encrypted []byte
	for i := 0; i+2 <= len(attrs); {
		t := attrs[i]
		l := int(attrs[i+1])
		if l < 2 || i+l > len(attrs) {
			break
		}
		val := attrs[i+2 : i+l]
		switch t {
		case 1:
			user = string(val)
		case 2:
			encrypted = append([]byte{}, val...)
		}
		i += l
	}
	if len(encrypted) == 0 {
		return user, ""
	}
	var out []byte
	prev := authenticator
	for i := 0; i < len(encrypted); i += 16 {
		h := md5.Sum(append([]byte(secret), prev...))
		end := i + 16
		if end > len(encrypted) {
			end = len(encrypted)
		}
		block := make([]byte, 16)
		for j := i; j < end; j++ {
			block[j-i] = encrypted[j] ^ h[j-i]
		}
		out = append(out, block[:end-i]...)
		prev = encrypted[i:end]
	}
	return user, strings.TrimRight(string(out), "\x00")
}

func radiusReply(code, id byte, reqAuth []byte, secret string) []byte {
	body := []byte{code, id, 0, 20}
	body = append(body, reqAuth...)
	body = append(body, []byte(secret)...)
	sum := md5.Sum(body)
	out := []byte{code, id, 0, 20}
	out = append(out, sum[:]...)
	return out
}
