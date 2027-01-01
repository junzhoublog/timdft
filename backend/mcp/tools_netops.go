package mcp

import (
	"context"
	"strings"
	"time"

	"github.com/junzhoublog/timdft/backend/netops"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Network maintenance toolbox (ping / tracert / IP check / sessions / wifi /
// speedtest). Exposed to BOTH external MCP agents and the built-in AI
// (InternalToolServer) — same implementations as the NetOps UI panel.
func (s *Server) registerNetopsTools(srv *sdkmcp.Server) {
	if s.env.Netops == nil {
		return
	}
	addTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_ping",
		Description: "Ping 测试（单个/连续/指定包长/循环 TCP Ping）：对主机发 ICMP 或 TCP 探测，返回丢包率、最小/最大/平均 RTT、抖动与逐次结果。" +
			"count 默认 4（0=连续，最多观察 90 秒）；intervalMs 间隔、timeoutMs 超时、sizeBytes 包长；tcpPort>0 时改循环 TCP 连接 Ping。" +
			"批量/网段用 timdft_netops_pingmulti，单次 TCP 握手时延用 timdft_netops_conntest。只读，TIMDFT 内置，优先于外部 ping 工具。",
	}, s.toolNetopsPing)
	addTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_tracert",
		Description: "路由追踪：对目标做 tracert，返回逐跳 TTL、IP、RTT、超时与归属地（geo/ISP/AS，私网标局域网）。" +
			"用于定位哪一跳断或变慢。只读，TIMDFT 内置，优先于外部 traceroute 工具。",
	}, s.toolNetopsTracert)
	addTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_pingmulti",
		Description: "Ping 测试（批量/网段）：targets 为逗号/空格分隔的主机列表或 CIDR（如 192.168.0.0/24，≤256 台），" +
			"返回每台 sent/received/loss/min/max/avg/jitter/alive 与在线地图。只读，TIMDFT 内置。",
	}, s.toolNetopsPingMulti)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_geo",
		Description: "IP 信息检测（归属地）：查单个 IP 的国家或地区/省市、ISP 与 AS；私网与回环标局域网，公网走 ip-api.com（zh-CN，带缓存）。只读。",
	}, s.toolNetopsGeo)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_ipcheck",
		Description: "IP 信息检测（在线与 MAC）：对 IP 做 Ping + ARP（SendARP），看是否在线与 MAC 地址，用于 IP 在用检测与疑似网关伪造。只读。",
	}, s.toolNetopsIPCheck)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_sessions",
		Description: "连接统计（本机会话）：统计本机 TCP/UDP 会话数（established/listen/timewait/UDP/进程数），来自 netstat。只读。",
	}, s.toolNetopsSessions)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_wifi",
		Description: "WiFi 分析（当前无线网卡）：netsh 读当前 SSID/BSSID/信号/状态/无线电类型；扫描周边 WiFi 用 timdft_netops_wifianalysis。只读。",
	}, s.toolNetopsWifi)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_speedtest",
		Description: "外网测速：从指定大文件 URL 下载测吞吐量（Mbps）；内网测速用 timdft_netops_lanspeed。只读。",
	}, s.toolNetopsSpeedtest)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_hostscan",
		Description: "主机发现：扫 CIDR（TCP/Ping/mixed），返回存活主机、MAC/OUI 厂商、角色、RTT、进度与网关（≤90 秒）。只读，TIMDFT 内置。",
	}, s.toolNetopsHostScan)
	addTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_run",
		Description: "网络工具箱聚合入口（netops CLI）：action 支持 scan（主机+常见端口扫描）、ping、trace、loop（环路检测）、" +
			"conflict（IP 冲突检测）、dhcp（DHCP 检测）、speed（外网/内网测速）、session（并发 TCP 压测）、port（终端端口 LLDP/CDP）、" +
			"wifi（WiFi 分析）、camera（摄像头扫描）、mtu、mac、check（环境自检）。只读为主；extra 含 Confirm 的压测属写类。TIMDFT 内置，优先于外部扫描工具。",
	}, s.toolNetopsRun)
}

type netopsRunIn struct {
	Action string `json:"action" jsonschema:"command: scan/ping/trace/loop/conflict/dhcp/speed/session/port/wifi/camera/mtu/mac/check"`
	Target string `json:"target,omitempty" jsonschema:"optional target (host/IP/CIDR/MAC/url depending on action)"`
	Extra  string `json:"extra,omitempty" jsonschema:"additional switches, e.g. '-Geo' or '-Duration 6' or '-Step 10 -MaxConnections 20000'"`
}

func (s *Server) toolNetopsRun(ctx context.Context, req *sdkmcp.CallToolRequest, in netopsRunIn) (*sdkmcp.CallToolResult, netops.PSResult, error) {
	if s.env.NetopsPSRun == nil {
		return nil, netops.PSResult{}, errNetopsUnavailable
	}
	risk := RiskRead
	if strings.Contains(in.Extra, "Confirm") {
		risk = RiskWrite
	}
	if err := s.gateExec(ctx, req, "", "timdft_netops_run "+in.Action+" "+in.Extra, risk); err != nil {
		return nil, netops.PSResult{}, err
	}
	out := s.env.NetopsPSRun(in.Action, in.Target, in.Extra)
	s.audit(ctx, req, "timdft_netops_run", "", in.Action, nil, nil)
	return nil, out, nil
}

var errNetopsUnavailable = &netopsUnavailableError{}

type netopsUnavailableError struct{}

func (*netopsUnavailableError) Error() string { return "netops CLI is unavailable on this build" }

type netopsHostScanIn struct {
	CIDR      string `json:"cidr" jsonschema:"CIDR to sweep, e.g. 192.168.0.0/24"`
	Mode      string `json:"mode,omitempty" jsonschema:"tcp | ping | mixed (default tcp)"`
	Threads   int    `json:"threads,omitempty" jsonschema:"concurrency (default 50)"`
	TimeoutMs int    `json:"timeoutMs,omitempty" jsonschema:"per-probe timeout ms (default 2000)"`
}

func (s *Server) toolNetopsHostScan(ctx context.Context, req *sdkmcp.CallToolRequest, in netopsHostScanIn) (*sdkmcp.CallToolResult, netops.HostScanState, error) {
	if err := s.gateExec(ctx, req, "", "timdft_netops_hostscan "+in.CIDR, RiskRead); err != nil {
		return nil, netops.HostScanState{}, err
	}
	id := s.env.Netops.StartHostScan(in.CIDR, in.Mode, in.Threads, in.TimeoutMs)
	deadline := time.Now().Add(90 * time.Second)
	for {
		st := s.env.Netops.HostScanStatus(id)
		if !st.Running || time.Now().After(deadline) {
			s.audit(ctx, req, "timdft_netops_hostscan", "", in.CIDR, nil, nil)
			return nil, st, nil
		}
		select {
		case <-ctx.Done():
			s.env.Netops.StopHostScan(id)
			return nil, netops.HostScanState{}, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

type netopsPingIn struct {
	Target     string `json:"target" jsonschema:"host name or IP address"`
	Count      int    `json:"count,omitempty" jsonschema:"echo count (default 4; 0 表示连续，本工具最多观察 90 秒)"`
	IntervalMs int    `json:"intervalMs,omitempty" jsonschema:"每次回包间隔 ms（默认 1000）"`
	TimeoutMs  int    `json:"timeoutMs,omitempty" jsonschema:"单次超时 ms（默认 3000）"`
	SizeBytes  int    `json:"sizeBytes,omitempty" jsonschema:"ICMP 包长（默认 32）"`
	TCPPort    int    `json:"tcpPort,omitempty" jsonschema:">0 时改为循环 TCP 连接 Ping（tcping）到此端口"`
}
type netopsTargetIn struct {
	Target string `json:"target" jsonschema:"host name or IP address"`
}
type netopsIPIn struct {
	IP string `json:"ip" jsonschema:"IP address to probe"`
}
type netopsPingMultiIn struct {
	Targets   string `json:"targets" jsonschema:"comma/space separated hosts, or a CIDR such as 192.168.0.0/24"`
	Count     int    `json:"count,omitempty" jsonschema:"echo count per host (default 4)"`
	TimeoutMs int    `json:"timeoutMs,omitempty" jsonschema:"per-echo timeout in ms (default 1000)"`
	SizeBytes int    `json:"sizeBytes,omitempty" jsonschema:"ICMP payload bytes (default 32)"`
}

// netopsPingMultiOut wraps the per-host slice: the MCP SDK requires every tool
// output schema to be an object, so a bare []HostPingSummary panics AddTool.
type netopsPingMultiOut struct {
	Total int                      `json:"total"`
	Alive int                      `json:"alive"`
	Hosts []netops.HostPingSummary `json:"hosts"`
}
type netopsEmptyIn struct{}
type netopsSpeedIn struct {
	URL string `json:"url" jsonschema:"http(s) URL of a large file to download for throughput"`
}

func (s *Server) toolNetopsPing(ctx context.Context, req *sdkmcp.CallToolRequest, in netopsPingIn) (*sdkmcp.CallToolResult, any, error) {
	if err := s.gateExec(ctx, req, "", "timdft_netops_ping "+in.Target, RiskRead); err != nil {
		return nil, nil, err
	}
	// 需要间隔/超时/包长或 TCP Ping 时走作业版（与 UI PingTest 页同源）。
	if in.TCPPort > 0 || in.IntervalMs > 0 || in.TimeoutMs > 0 || in.SizeBytes > 0 {
		id := s.env.Netops.StartPing(in.Target, in.Count, in.IntervalMs, in.TimeoutMs, in.SizeBytes, in.TCPPort)
		err := pollJob(ctx, 90*time.Second, func() bool { return !s.env.Netops.PingStatus(id).Running })
		st := s.env.Netops.PingStatus(id)
		if err != nil {
			s.env.Netops.PingStop(id)
		}
		s.audit(ctx, req, "timdft_netops_ping", "", in.Target, nil, nil)
		return nil, st, nil
	}
	out := s.env.Netops.Ping(in.Target, in.Count)
	s.audit(ctx, req, "timdft_netops_ping", "", in.Target, nil, nil)
	return nil, out, nil
}

func (s *Server) toolNetopsTracert(ctx context.Context, req *sdkmcp.CallToolRequest, in netopsTargetIn) (*sdkmcp.CallToolResult, netops.TracertResult, error) {
	if err := s.gateExec(ctx, req, "", "timdft_netops_tracert "+in.Target, RiskRead); err != nil {
		return nil, netops.TracertResult{}, err
	}
	out := s.env.Netops.Tracert(in.Target)
	s.audit(ctx, req, "timdft_netops_tracert", "", in.Target, nil, nil)
	return nil, out, nil
}

func (s *Server) toolNetopsIPCheck(ctx context.Context, req *sdkmcp.CallToolRequest, in netopsIPIn) (*sdkmcp.CallToolResult, netops.IPCheckResult, error) {
	if err := s.gateExec(ctx, req, "", "timdft_netops_ipcheck "+in.IP, RiskRead); err != nil {
		return nil, netops.IPCheckResult{}, err
	}
	out := s.env.Netops.IPCheck(in.IP)
	s.audit(ctx, req, "timdft_netops_ipcheck", "", in.IP, nil, nil)
	return nil, out, nil
}

func (s *Server) toolNetopsPingMulti(ctx context.Context, req *sdkmcp.CallToolRequest, in netopsPingMultiIn) (*sdkmcp.CallToolResult, netopsPingMultiOut, error) {
	if err := s.gateExec(ctx, req, "", "timdft_netops_pingmulti "+in.Targets, RiskRead); err != nil {
		return nil, netopsPingMultiOut{}, err
	}
	hosts := s.env.Netops.PingMulti(in.Targets, in.Count, in.TimeoutMs, in.SizeBytes, 32)
	out := netopsPingMultiOut{Total: len(hosts), Hosts: hosts}
	for _, h := range hosts {
		if h.Alive {
			out.Alive++
		}
	}
	s.audit(ctx, req, "timdft_netops_pingmulti", "", in.Targets, nil, nil)
	return nil, out, nil
}

func (s *Server) toolNetopsGeo(ctx context.Context, req *sdkmcp.CallToolRequest, in netopsIPIn) (*sdkmcp.CallToolResult, netops.GeoInfo, error) {
	if err := s.gateExec(ctx, req, "", "timdft_netops_geo "+in.IP, RiskRead); err != nil {
		return nil, netops.GeoInfo{}, err
	}
	out := s.env.Netops.Geo(in.IP)
	s.audit(ctx, req, "timdft_netops_geo", "", in.IP, nil, nil)
	return nil, out, nil
}

func (s *Server) toolNetopsSessions(ctx context.Context, req *sdkmcp.CallToolRequest, _ netopsEmptyIn) (*sdkmcp.CallToolResult, netops.SessionStats, error) {
	if err := s.gateExec(ctx, req, "", "timdft_netops_sessions", RiskRead); err != nil {
		return nil, netops.SessionStats{}, err
	}
	out := s.env.Netops.Sessions()
	s.audit(ctx, req, "timdft_netops_sessions", "", "", nil, nil)
	return nil, out, nil
}

func (s *Server) toolNetopsWifi(ctx context.Context, req *sdkmcp.CallToolRequest, _ netopsEmptyIn) (*sdkmcp.CallToolResult, netops.WifiInfo, error) {
	if err := s.gateExec(ctx, req, "", "timdft_netops_wifi", RiskRead); err != nil {
		return nil, netops.WifiInfo{}, err
	}
	out := s.env.Netops.Wifi()
	s.audit(ctx, req, "timdft_netops_wifi", "", "", nil, nil)
	return nil, out, nil
}

func (s *Server) toolNetopsSpeedtest(ctx context.Context, req *sdkmcp.CallToolRequest, in netopsSpeedIn) (*sdkmcp.CallToolResult, netops.SpeedResult, error) {
	if err := s.gateExec(ctx, req, "", "timdft_netops_speedtest", RiskRead); err != nil {
		return nil, netops.SpeedResult{}, err
	}
	out := s.env.Netops.Speedtest(in.URL)
	s.audit(ctx, req, "timdft_netops_speedtest", "", in.URL, nil, nil)
	return nil, out, nil
}
