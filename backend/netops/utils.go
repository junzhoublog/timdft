package netops

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------- 子网计算 ----------

// SubnetDetail is the full breakdown of one CIDR (IPv4 or IPv6).
type SubnetDetail struct {
	Input      string `json:"input"`
	Family     string `json:"family"`
	Network    string `json:"network"`
	Broadcast  string `json:"broadcast,omitempty"`
	Netmask    string `json:"netmask,omitempty"`
	Wildcard   string `json:"wildcard,omitempty"`
	Prefix     int    `json:"prefix"`
	TotalHosts string `json:"totalHosts"`
	Usable     string `json:"usable"`
	First      string `json:"first"`
	Last       string `json:"last"`
	Class      string `json:"class,omitempty"`
	Compressed string `json:"compressed,omitempty"`
	Error      string `json:"error,omitempty"`
}

func u32(b net.IP) uint32 {
	v := b.To4()
	return uint32(v[0])<<24 | uint32(v[1])<<16 | uint32(v[2])<<8 | uint32(v[3])
}
func ip4(v uint32) string {
	return fmt.Sprintf("%d.%d.%d.%d", byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
}

func (s *Service) SubnetDetail(cidr string) SubnetDetail {
	d := SubnetDetail{Input: cidr}
	ip, n, err := net.ParseCIDR(strings.TrimSpace(cidr))
	if err != nil {
		d.Error = err.Error()
		return d
	}
	ones, bits := n.Mask.Size()
	d.Prefix = ones
	if bits == 32 {
		d.Family = "IPv4"
		base := u32(n.IP)
		count := uint64(1) << (32 - ones)
		bcast := uint64(base) + count - 1
		d.Network = ip4(base)
		d.Broadcast = ip4(uint32(bcast))
		d.Netmask = net.IP(n.Mask).String()
		d.Wildcard = ip4(^u32(net.IP(n.Mask)))
		d.TotalHosts = strconv.FormatUint(count, 10)
		if count > 2 {
			d.Usable = strconv.FormatUint(count-2, 10)
			d.First = ip4(base + 1)
			d.Last = ip4(uint32(bcast - 1))
		} else {
			d.Usable = "0"
			d.First, d.Last = d.Network, d.Broadcast
		}
		switch {
		case base>>24 < 128:
			d.Class = "A"
		case base>>24 < 192:
			d.Class = "B"
		case base>>24 < 224:
			d.Class = "C"
		case base>>24 < 240:
			d.Class = "D（组播）"
		default:
			d.Class = "E（保留）"
		}
		return d
	}
	d.Family = "IPv6"
	d.Network = n.IP.String()
	d.Compressed = n.IP.String()
	d.TotalHosts = fmt.Sprintf("2^%d", 128-ones)
	d.Usable = d.TotalHosts
	d.First = n.IP.String()
	last := make(net.IP, 16)
	copy(last, n.IP)
	for i := ones / 8; i < 16; i++ {
		last[i] = 0xff
	}
	if ones%8 != 0 {
		last[ones/8] |= byte(0xff >> (ones % 8))
	}
	d.Last = last.String()
	_ = ip
	return d
}

// SubnetSplit divides a base CIDR into blocks of newPrefix.
func (s *Service) SubnetSplit(base string, newPrefix int) []SubnetDetail {
	_, n, err := net.ParseCIDR(strings.TrimSpace(base))
	if err != nil || n.IP.To4() == nil {
		return nil
	}
	ones, _ := n.Mask.Size()
	if newPrefix <= ones || newPrefix > 32 {
		return nil
	}
	count := 1 << (newPrefix - ones)
	if count > 4096 {
		count = 4096
	}
	step := uint32(1) << (32 - newPrefix)
	start := u32(n.IP)
	out := make([]SubnetDetail, 0, count)
	for i := 0; i < count; i++ {
		out = append(out, s.SubnetDetail(fmt.Sprintf("%s/%d", ip4(start+uint32(i)*step), newPrefix)))
	}
	return out
}

// VLSMReq is one named host requirement.
type VLSMReq struct {
	Name  string `json:"name"`
	Hosts int    `json:"hosts"`
}

// VLSMAlloc allocates variable-length subnets for the given requirements.
func (s *Service) VLSMAlloc(base string, reqs []VLSMReq) []map[string]string {
	_, n, err := net.ParseCIDR(strings.TrimSpace(base))
	if err != nil || n.IP.To4() == nil {
		return nil
	}
	ones, _ := n.Mask.Size()
	space := uint64(1) << (32 - ones)
	cursor := uint64(u32(n.IP))
	end := cursor + space
	sorted := append([]VLSMReq{}, reqs...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Hosts > sorted[j].Hosts })
	out := []map[string]string{}
	for _, r := range sorted {
		need := uint64(r.Hosts + 2)
		p := 32
		for p > 0 && (uint64(1)<<(32-p)) < need {
			p--
		}
		size := uint64(1) << (32 - p)
		if cursor%size != 0 {
			cursor += size - cursor%size
		}
		if cursor+size > end {
			out = append(out, map[string]string{"name": r.Name, "need": strconv.Itoa(r.Hosts), "error": "地址空间不足"})
			continue
		}
		d := s.SubnetDetail(fmt.Sprintf("%s/%d", ip4(uint32(cursor)), p))
		out = append(out, map[string]string{
			"name": r.Name, "need": strconv.Itoa(r.Hosts), "alloc": strconv.FormatUint(size-2, 10),
			"network": d.Network, "broadcast": d.Broadcast, "range": d.First + " - " + d.Last, "prefix": strconv.Itoa(p),
		})
		cursor += size
	}
	return out
}

// RouteSummary is one aggregated route.
type RouteSummary struct {
	CIDR    string   `json:"cidr"`
	Prefix  int      `json:"prefix"`
	Count   int      `json:"count"`
	Covered []string `json:"covered"`
}

// RouteSummarize aggregates a list of IPv4 CIDRs into supernets.
func (s *Service) RouteSummarize(cidrs []string) []RouteSummary {
	var nets []*net.IPNet
	for _, c := range cidrs {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if _, n, err := net.ParseCIDR(c); err == nil && n.IP.To4() != nil {
			nets = append(nets, n)
		}
	}
	used := make([]bool, len(nets))
	out := []RouteSummary{}
	for i, n := range nets {
		if used[i] {
			continue
		}
		ones, _ := n.Mask.Size()
		best := n
		bestOnes := ones
		for p := ones - 1; p >= 0; p-- {
			cand := &net.IPNet{IP: n.IP.Mask(net.CIDRMask(p, 32)), Mask: net.CIDRMask(p, 32)}
			cnt := 0
			for j, m := range nets {
				if used[j] {
					continue
				}
				if cand.Contains(m.IP) && covers(cand, m) {
					cnt++
				}
			}
			if cnt < 2 {
				break
			}
			best, bestOnes = cand, p
		}
		rs := RouteSummary{CIDR: fmt.Sprintf("%s/%d", best.IP.String(), bestOnes), Prefix: bestOnes}
		for j, m := range nets {
			if used[j] {
				continue
			}
			if best.Contains(m.IP) && covers(best, m) {
				used[j] = true
				rs.Count++
				oj, _ := m.Mask.Size()
				rs.Covered = append(rs.Covered, fmt.Sprintf("%s/%d", m.IP.String(), oj))
			}
		}
		out = append(out, rs)
	}
	return out
}

func covers(outer, inner *net.IPNet) bool {
	oi, _ := outer.Mask.Size()
	ii, _ := inner.Mask.Size()
	return oi <= ii && outer.Contains(inner.IP)
}

// MaskConvert converts between prefix / mask / wildcard.
func (s *Service) MaskConvert(input string) KV {
	in := strings.TrimSpace(input)
	m := KV{"input": in}
	var ones int
	if strings.Contains(in, ".") {
		ip := net.ParseIP(in)
		if ip == nil || ip.To4() == nil {
			m["error"] = "无法识别的掩码"
			return m
		}
		v := u32(ip)
		// mask must be contiguous ones
		inv := ^v
		if inv&(inv+1) != 0 {
			m["error"] = "非连续掩码"
			return m
		}
		ones = 32 - bitsLen(inv)
	} else {
		p, err := strconv.Atoi(strings.TrimPrefix(in, "/"))
		if err != nil || p < 0 || p > 32 {
			m["error"] = "前缀需为 0-32"
			return m
		}
		ones = p
	}
	mask := net.CIDRMask(ones, 32)
	m["prefix"] = strconv.Itoa(ones)
	m["mask"] = net.IP(mask).String()
	m["wild"] = ip4(^u32(net.IP(mask)))
	return m
}

func bitsLen(v uint32) int {
	n := 0
	for v != 0 {
		v >>= 1
		n++
	}
	return n
}

// ---------- IP 信息 ----------

// AddrRow is one local address.
type AddrRow struct {
	Iface string `json:"iface"`
	IP    string `json:"ip"`
	Type  string `json:"type"`
	Scope string `json:"scope"`
}

// IPInfoDetail returns hostname, primary IP, local addresses and public egress.
func (s *Service) IPInfoDetail() map[string]any {
	host, _ := hostname()
	addrs := []AddrRow{}
	primary := ""
	if ifaces, err := net.Interfaces(); err == nil {
		for _, ifc := range ifaces {
			if ifc.Flags&net.FlagUp == 0 {
				continue
			}
			as, _ := ifc.Addrs()
			for _, a := range as {
				ipn, ok := a.(*net.IPNet)
				if !ok {
					continue
				}
				ip := ipn.IP
				typ := "IPv6"
				if ip.To4() != nil {
					typ = "IPv4"
				}
				scope := "公网"
				if isLocalIP(ip.String()) {
					scope = "私有"
				} else if ip.IsLinkLocalUnicast() {
					scope = "链路本地"
				}
				addrs = append(addrs, AddrRow{Iface: ifc.Name, IP: ip.String(), Type: typ, Scope: scope})
				if primary == "" && typ == "IPv4" && scope == "私有" && !ip.IsLoopback() {
					primary = ip.String()
				}
			}
		}
	}
	pub := ""
	for _, u := range []string{"https://myip.ipip.net", "https://api.ip.sb/ip", "https://ifconfig.me/ip"} {
		if b := httpGetTimeout(u, 4*time.Second); b != "" {
			if m := ipRe.FindString(b); m != "" {
				pub = m
				break
			}
		}
	}
	res := map[string]any{"hostname": host, "primaryIp": primary, "addresses": addrs, "publicIp": pub}
	if pub != "" {
		res["publicGeo"] = s.Geo(pub)
	}
	return res
}

// IPQuery resolves 归属地 for an arbitrary IP.
func (s *Service) IPQuery(ip string) map[string]any {
	g := s.Geo(ip)
	return map[string]any{"ip": ip, "isPrivate": isLocalIP(ip), "geo": g}
}

// ---------- MAC ----------

// MacQuery returns vendor + the four common MAC formats.
func (s *Service) MacQuery(mac string) KV {
	raw := strings.TrimSpace(mac)
	hex := strings.Map(func(r rune) rune {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') {
			return r
		}
		return -1
	}, raw)
	m := KV{"input": raw}
	if len(hex) < 6 {
		m["error"] = "MAC 至少需要 6 个十六进制字符"
		return m
	}
	hex = strings.ToUpper(hex[:12])
	if len(hex) < 12 {
		hex = hex + strings.Repeat("0", 12-len(hex))
	}
	var parts []string
	for i := 0; i < 12; i += 2 {
		parts = append(parts, hex[i:i+2])
	}
	colon := strings.Join(parts, ":")
	m["mac"] = colon
	m["oui"] = strings.Join(parts[:3], ":")
	m["colon"] = colon
	m["hyphen"] = strings.Join(parts, "-")
	m["dot"] = strings.Join([]string{hex[0:4], hex[4:8], hex[8:12]}, ".")
	m["plain"] = hex
	vendor := ""
	if oui := loadOUI(); oui != nil {
		vendor = oui[hex[:6]]
	}
	if vendor != "" {
		m["vendor"] = vendor
		m["source"] = "本地 OUI"
	} else {
		m["vendor"] = "未识别"
		m["source"] = "内置库"
	}
	return m
}

// MacArp returns the local ARP table with vendor lookup.
func (s *Service) MacArp() []map[string]string {
	out := runPS("Get-NetNeighbor -AddressFamily IPv4 | Where-Object {$_.LinkLayerAddress -and $_.LinkLayerAddress -ne ''} | Select-Object IPAddress,LinkLayerAddress,State,InterfaceAlias | ConvertTo-Json -Compress")
	rows := parseJSONRows(out)
	oui := loadOUI()
	res := []map[string]string{}
	for _, r := range rows {
		mac := strings.ToUpper(strings.ReplaceAll(str(r["LinkLayerAddress"]), "-", ":"))
		vendor := ""
		plain := strings.ReplaceAll(mac, ":", "")
		if len(plain) >= 6 {
			vendor = oui[plain[:6]]
		}
		res = append(res, map[string]string{
			"ip": str(r["IPAddress"]), "mac": mac, "state": str(r["State"]),
			"iface": str(r["InterfaceAlias"]), "vendor": vendor,
		})
	}
	return res
}

// ---------- WiFi 密码 ----------

// WifiProfileRow is one saved profile with its key.
type WifiProfileRow struct {
	SSID     string `json:"ssid"`
	Auth     string `json:"auth"`
	Password string `json:"password"`
}

// WifiAllProfiles reads every saved profile and its key. The per-profile netsh
// path is the proven one; run it with a small worker pool so 40+ profiles take
// a few seconds instead of ~20. Local machine only.
func (s *Service) WifiAllProfiles() []WifiProfileRow {
	names := s.WifiProfiles()
	out := make([]WifiProfileRow, len(names))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, n := range names {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, n string) {
			defer wg.Done()
			defer func() { <-sem }()
			kv := s.WifiPassword(n)
			out[i] = WifiProfileRow{SSID: n, Auth: kv["auth"], Password: kv["password"]}
		}(i, n)
	}
	wg.Wait()
	return out
}

// ---------- 路由表 ----------

// RouteTableFull returns IPv4 and IPv6 routes.
func (s *Service) RouteTableFull() map[string]any {
	v4 := parseJSONRows(runPS("Get-NetRoute -AddressFamily IPv4 | Select-Object DestinationPrefix,NextHop,RouteMetric,InterfaceAlias,ifIndex | ConvertTo-Json -Compress"))
	v6 := parseJSONRows(runPS("Get-NetRoute -AddressFamily IPv6 | Select-Object DestinationPrefix,NextHop,RouteMetric,InterfaceAlias,ifIndex | ConvertTo-Json -Compress"))
	return map[string]any{"ipv4": v4, "ipv6": v6}
}

// ---------- 连接测试套件 ----------

// DnsLookup resolves a domain with the system resolver.
func (s *Service) DnsLookup(domain string) map[string]any {
	t0 := time.Now()
	domain = strings.TrimSpace(domain)
	if domain == "" {
		return map[string]any{"domain": domain, "elapsedMs": 0, "records": []map[string]string{}, "message": "请输入要解析的域名", "ok": false}
	}
	// 带超时的解析：空域名或解析异常不得让前端按钮永久停在「查询中」（F24）。
	r := net.Resolver{}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	ips, err := r.LookupIP(ctx, "ip", domain)
	ms := float64(time.Since(t0).Microseconds()) / 1000
	rows := []map[string]string{}
	for _, ip := range ips {
		typ := "AAAA"
		if ip.To4() != nil {
			typ = "A"
		}
		rows = append(rows, map[string]string{"type": typ, "value": ip.String()})
	}
	msg := "解析成功"
	if err != nil {
		msg = err.Error()
	}
	return map[string]any{"domain": domain, "elapsedMs": ms, "records": rows, "message": msg, "ok": err == nil}
}

// SiteTest TCP-probes a fixed set of well-known sites.
func (s *Service) SiteTest(custom string) []map[string]any {
	type target struct {
		name string
		host string
		port int
	}
	list := []target{
		{"百度 80", "www.baidu.com", 80},
		{"百度 443", "www.baidu.com", 443},
		{"阿里 DNS 53", "223.5.5.5", 53},
		{"腾讯 DNS 53", "119.29.29.29", 53},
		{"本机 22", "127.0.0.1", 22},
		{"本机 3389", "127.0.0.1", 3389},
	}
	if strings.TrimSpace(custom) != "" {
		h, p := splitHostPort(custom)
		list = append([]target{{"自定义", h, p}}, list...)
	}
	out := []map[string]any{}
	for _, t := range list {
		t0 := time.Now()
		c, err := net.DialTimeout("tcp", net.JoinHostPort(t.host, strconv.Itoa(t.port)), 2500*time.Millisecond)
		ms := float64(time.Since(t0).Microseconds()) / 1000
		ok := err == nil
		if ok {
			c.Close()
		}
		detail := "连通"
		if err != nil {
			detail = err.Error()
		}
		out = append(out, map[string]any{"name": t.name, "host": t.host, "port": t.port, "ok": ok, "latencyMs": ms, "detail": detail})
	}
	return out
}

func splitHostPort(s string) (string, int) {
	s = strings.TrimSpace(s)
	if h, p, err := net.SplitHostPort(s); err == nil {
		n, _ := strconv.Atoi(p)
		return h, n
	}
	f := strings.Fields(s)
	if len(f) == 2 {
		n, _ := strconv.Atoi(f[1])
		return f[0], n
	}
	return s, 80
}

// MtuProbe finds the largest non-fragmenting payload toward host.
func (s *Service) MtuProbe(host string) map[string]any {
	steps := []int{1472, 1464, 1400, 1300, 1200, 1000, 576, 512, 256}
	rows := []map[string]any{}
	maxOK := 0
	for _, p := range steps {
		ok := pingDF(host, p)
		rows = append(rows, map[string]any{"mtu": p + 28, "payload": p, "ok": ok})
		if ok && p+28 > maxOK {
			maxOK = p + 28
		}
	}
	sug := "路径 MTU 正常"
	if maxOK == 0 {
		sug = "目标不可达或全部被丢弃"
	} else if maxOK < 1500 {
		sug = fmt.Sprintf("路径 MTU 受限（%d），可能存在 PPPoE/隧道，建议按此值调整", maxOK)
	}
	return map[string]any{"host": host, "maxMtu": maxOK, "rows": rows, "suggestion": sug}
}

// SslCheck inspects the TLS certificate of host:443.
func (s *Service) SslCheck(host string) map[string]any {
	h := strings.TrimSpace(host)
	h = strings.TrimPrefix(strings.TrimPrefix(h, "https://"), "http://")
	if i := strings.IndexAny(h, "/:"); i > 0 {
		h = h[:i]
	}
	d := &net.Dialer{Timeout: 6 * time.Second}
	c, err := tls.DialWithDialer(d, "tcp", net.JoinHostPort(h, "443"), &tls.Config{ServerName: h})
	if err != nil {
		return map[string]any{"host": h, "error": err.Error()}
	}
	defer c.Close()
	st := c.ConnectionState()
	if len(st.PeerCertificates) == 0 {
		return map[string]any{"host": h, "error": "未取到证书"}
	}
	cert := st.PeerCertificates[0]
	days := int(time.Until(cert.NotAfter).Hours() / 24)
	health := "健康"
	if days < 0 {
		health = "已过期"
	} else if days < 30 {
		health = "即将过期"
	}
	return map[string]any{
		"host": h, "subject": cert.Subject.CommonName, "issuer": cert.Issuer.CommonName,
		"notBefore": cert.NotBefore.Format("2006-01-02"), "notAfter": cert.NotAfter.Format("2006-01-02"),
		"daysLeft": days, "health": health, "protocol": tlsVersionName(st.Version),
		"cipher": tls.CipherSuiteName(st.CipherSuite), "serial": cert.SerialNumber.String(),
		"dnsNames": cert.DNSNames,
	}
}

func tlsVersionName(v uint16) string {
	switch v {
	case tls.VersionTLS13:
		return "TLS 1.3"
	case tls.VersionTLS12:
		return "TLS 1.2"
	case tls.VersionTLS11:
		return "TLS 1.1"
	default:
		return "TLS 1.0"
	}
}

// ConnStats summarises current connections by state / remote / service.
func (s *Service) ConnStats() map[string]any {
	rows := parseJSONRows(runPS("Get-NetTCPConnection | Select-Object State,LocalAddress,LocalPort,RemoteAddress,RemotePort,OwningProcess | ConvertTo-Json -Compress"))
	byState := map[string]int{}
	byRemote := map[string]int{}
	byService := map[string]int{}
	detail := []map[string]any{}
	for _, r := range rows {
		st := str(r["State"])
		byState[st]++
		ra := str(r["RemoteAddress"])
		if ra != "" && ra != "0.0.0.0" && ra != "::" {
			byRemote[ra]++
		}
		rp := int(numOf(r["RemotePort"]))
		if svc := portDefs[rp]; svc.service != "" {
			byService[svc.service]++
		}
		detail = append(detail, map[string]any{"remote": ra, "remotePort": rp, "localPort": int(numOf(r["LocalPort"])), "state": st, "pid": int(numOf(r["OwningProcess"]))})
	}
	return map[string]any{
		"total": len(rows), "byState": byState, "byRemote": topN(byRemote, 10),
		"byService": topN(byService, 10), "uniqueRemote": len(byRemote), "detail": detail,
	}
}

// PortProcess lists listening/established ports with owning process names.
func (s *Service) PortProcess() []map[string]any {
	rows := parseJSONRows(runPS("Get-NetTCPConnection | Select-Object State,LocalAddress,LocalPort,RemoteAddress,RemotePort,OwningProcess | ConvertTo-Json -Compress"))
	procs := map[int]string{}
	if pl := parseJSONRows(runPS("Get-Process | Select-Object Id,ProcessName | ConvertTo-Json -Compress")); len(pl) > 0 {
		for _, p := range pl {
			procs[int(numOf(p["Id"]))] = str(p["ProcessName"])
		}
	}
	out := []map[string]any{}
	for _, r := range rows {
		pid := int(numOf(r["OwningProcess"]))
		lp := int(numOf(r["LocalPort"]))
		svc := portDefs[lp]
		name := svc.service
		if name == "" {
			name = "未识别"
		}
		cat := svc.category
		if cat == "" {
			cat = "其他"
		}
		risk := svc.risk
		if risk == "" {
			risk = "信息"
		}
		out = append(out, map[string]any{
			"state": str(r["State"]), "local": str(r["LocalAddress"]), "localPort": lp,
			"remote": str(r["RemoteAddress"]), "remotePort": int(numOf(r["RemotePort"])),
			"pid": pid, "process": procs[pid], "service": name, "category": cat, "risk": risk,
		})
	}
	return out
}

// ---------- helpers ----------

func str(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprintf("%v", t)
	}
}

func numOf(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case string:
		f, _ := strconv.ParseFloat(t, 64)
		return f
	}
	return 0
}

func topN(m map[string]int, n int) []map[string]any {
	type kv struct {
		k string
		v int
	}
	list := make([]kv, 0, len(m))
	for k, v := range m {
		list = append(list, kv{k, v})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].v > list[j].v })
	if len(list) > n {
		list = list[:n]
	}
	out := make([]map[string]any, 0, len(list))
	for _, x := range list {
		out = append(out, map[string]any{"name": x.k, "count": x.v})
	}
	return out
}