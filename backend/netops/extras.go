package netops

import (
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// KV is a generic string map result for utility tools.
type KV map[string]string

func runPS(args ...string) string {
	out, _ := runPSE(args...)
	return out
}

func runPSE(args ...string) (string, error) {
	cmd := exec.Command("powershell", append([]string{"-NoProfile", "-Command"}, args...)...)
	hideConsole(cmd)
	out, err := cmd.CombinedOutput()
	return decodeBytes(out), err
}

// IPInfo returns local adapter config + public IP/geo.
func (s *Service) IPInfo() KV {
	m := KV{}
	m["local"] = runPS("Get-NetAdapterConfiguration | Where-Object {$_.IPEnabled} | Select-Object Description,MACAddress,IPAddress,IPSubnet,DefaultIPGateway,DNSServerSearchOrder,DHCPEnabled | ConvertTo-Json -Compress")
	pub := ""
	for _, u := range []string{"https://myip.ipip.net", "https://api.ip.sb/ip"} {
		if b := httpGetTimeout(u, 4*time.Second); b != "" {
			pub = strings.TrimSpace(b)
			break
		}
	}
	m["public"] = pub
	return m
}

func httpGetTimeout(url string, to time.Duration) string {
	c := proxyClient(to)
	resp, err := c.Get(url)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	buf := make([]byte, 512)
	n, _ := resp.Body.Read(buf)
	return string(buf[:n])
}

// MacInfo returns OUI vendor for a MAC plus local adapter MACs.
func (s *Service) MacInfo(mac string) KV {
	m := KV{}
	if strings.TrimSpace(mac) != "" {
		r := s.RunPS("", "mac", mac, "")
		for k, v := range r.KV {
			m[k] = v
		}
	}
	m["local_macs"] = runPS("Get-NetAdapter | Select-Object Name,MacAddress,Status | ConvertTo-Json -Compress")
	return m
}

// WifiProfiles lists saved WiFi profile names.
func (s *Service) WifiProfiles() []string {
	out := runPS("netsh wlan show profiles")
	var names []string
	for _, line := range strings.Split(out, "\n") {
		if i := strings.Index(line, ":"); i > 0 {
			k := strings.TrimSpace(line[:i])
			if strings.Contains(k, "配置文件") || strings.Contains(strings.ToLower(k), "profile") {
				v := strings.TrimSpace(line[i+1:])
				if v != "" && !strings.Contains(v, "<") {
					names = append(names, v)
				}
			}
		}
	}
	return names
}

// WifiPassword reveals the saved key for a profile (local machine only).
func (s *Service) WifiPassword(name string) KV {
	out := runPS(fmt.Sprintf("netsh wlan show profile name=\"%s\" key=clear", strings.ReplaceAll(name, "\"", "")))
	m := KV{"raw": out}
	for _, line := range strings.Split(out, "\n") {
		if i := strings.Index(line, ":"); i > 0 {
			k := strings.TrimSpace(line[:i])
			v := strings.TrimSpace(line[i+1:])
			if strings.Contains(k, "关键内容") || strings.Contains(strings.ToLower(k), "key content") {
				m["password"] = v
			}
			if strings.Contains(k, "SSID 名称") || strings.Contains(strings.ToLower(k), "ssid name") {
				m["ssid"] = v
			}
			if strings.Contains(k, "身份验证") || strings.Contains(strings.ToLower(k), "authentication") {
				m["auth"] = v
			}
		}
	}
	return m
}

// RouteTable returns the IPv4 routing table as JSON rows.
func (s *Service) RouteTable() string {
	return runPS("Get-NetRoute -AddressFamily IPv4 | Select-Object DestinationPrefix,NextHop,RouteMetric,InterfaceAlias | ConvertTo-Json -Compress")
}

// ConnTest TCP-connects host:port and reports reachability + RTT.
func (s *Service) ConnTest(host string, port, timeoutMs int) KV {
	if timeoutMs <= 0 {
		timeoutMs = 2000
	}
	t0 := time.Now()
	c, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), time.Duration(timeoutMs)*time.Millisecond)
	m := KV{"target": fmt.Sprintf("%s:%d", host, port)}
	if err != nil {
		m["state"] = "closed"
		m["error"] = err.Error()
		return m
	}
	c.Close()
	m["state"] = "open"
	m["rttMs"] = strconv.FormatInt(time.Since(t0).Milliseconds(), 10)
	return m
}

// LocalSettings returns adapter/IP/DNS/MTU configuration.
func (s *Service) LocalSettings() KV {
	return KV{
		"adapters": runPS("Get-NetAdapter | Select-Object Name,InterfaceDescription,Status,LinkSpeed,MacAddress | ConvertTo-Json -Compress"),
		"ip":       runPS("Get-NetIPAddress -AddressFamily IPv4 | Select-Object InterfaceAlias,IPAddress,PrefixLength | ConvertTo-Json -Compress"),
		"dns":      runPS("Get-DnsClientServerAddress -AddressFamily IPv4 | Select-Object InterfaceAlias,ServerAddresses | ConvertTo-Json -Compress"),
	}
}

// NetAction performs a whitelisted local network maintenance action.
func (s *Service) NetAction(action string) KV {
	var out string
	var err error
	var success string
	switch action {
	case "flush_dns":
		out, err = runPSE("ipconfig /flushdns")
		success = "DNS 缓存已刷新"
	case "dhcp_renew":
		out, err = runPSE("ipconfig /renew")
		success = "DHCP 续租已执行"
	case "clear_proxy":
		out, err = runPSE("Set-ItemProperty -Path 'HKCU:\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings' -Name ProxyEnable -Value 0")
		success = "代理已关闭"
	default:
		return KV{"error": "unsupported action: " + action}
	}
	if err != nil {
		detail := strings.TrimSpace(out)
		if len(detail) > 300 {
			detail = detail[:300] + "..."
		}
		if detail != "" {
			return KV{"error": fmt.Sprintf("%v：%s", err, detail)}
		}
		return KV{"error": err.Error()}
	}
	return KV{"result": success}
}

// OpenSystemTool opens a whitelisted Windows management console.
func (s *Service) OpenSystemTool(name string) error {
	// 管理员变体：经 UAC 以管理员身份启动（只打开控制台，不执行配置写操作）
	switch name {
	case "cmd_admin":
		return exec.Command("powershell", "-NoProfile", "-Command", "Start-Process cmd.exe -Verb RunAs").Start()
	case "ps_admin":
		return exec.Command("powershell", "-NoProfile", "-Command", "Start-Process powershell.exe -Verb RunAs").Start()
	}
	allowed := map[string]string{
		"ncpa":        "ncpa.cpl",
		"cmd":         "cmd.exe",
		"ps":          "powershell.exe",
		"devmgmt":     "devmgmt.msc",
		"services":    "services.msc",
		"firewall":    "wf.msc",
		"firewallcpl": "firewall.cpl",
		"taskmgr":     "taskmgr.exe",
		"calc":        "calc.exe",
		"eventvwr":    "eventvwr.msc",
		"compmgmt":    "compmgmt.msc",
		"resmon":      "resmon.exe",
		"perfmon":     "perfmon.exe",
		"diskmgmt":    "diskmgmt.msc",
		"control":     "control.exe",
	}
	exe, ok := allowed[name]
	if !ok {
		return fmt.Errorf("unsupported tool: %s", name)
	}
	return exec.Command("cmd", "/c", "start", "", exe).Start()
}

// SubnetCalc computes subnet details from CIDR (pure, no IO).
func (s *Service) SubnetCalc(cidr string) KV {
	ip, n, err := net.ParseCIDR(cidr)
	if err != nil {
		return KV{"error": err.Error()}
	}
	ones, bits := n.Mask.Size()
	m := KV{"cidr": cidr, "network": n.IP.String(), "mask": net.IP(n.Mask).String()}
	if bits == 32 {
		count := 1 << (32 - ones)
		base := n.IP.To4()
		start := uint32(base[0])<<24 | uint32(base[1])<<16 | uint32(base[2])<<8 | uint32(base[3])
		bcast := start + uint32(count) - 1
		m["broadcast"] = fmt.Sprintf("%d.%d.%d.%d", byte(bcast>>24), byte(bcast>>16), byte(bcast>>8), byte(bcast))
		m["hosts"] = strconv.Itoa(count - 2)
		m["first"] = fmt.Sprintf("%d.%d.%d.%d", byte((start+1)>>24), byte((start+1)>>16), byte((start+1)>>8), byte(start+1))
		m["last"] = fmt.Sprintf("%d.%d.%d.%d", byte((bcast-1)>>24), byte((bcast-1)>>16), byte((bcast-1)>>8), byte(bcast-1))
		m["wildcard"] = fmt.Sprintf("%d.%d.%d.%d", ^n.Mask[0], ^n.Mask[1], ^n.Mask[2], ^n.Mask[3])
	}
	_ = ip
	return m
}
