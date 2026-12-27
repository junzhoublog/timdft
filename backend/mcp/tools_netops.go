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
		Description: "Send ICMP pings to a host/IP and return loss, min/max/avg RTT and jitter. Read-only probe " +
			"(does not change device state). Use for connectivity / latency troubleshooting.",
	}, s.toolNetopsPing)
	addTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_tracert",
		Description: "Run a traceroute (tracert -d) to a host/IP and return per-hop TTL, IP, RTT samples/avg, " +
			"timeout flags and 归属地 (geo/ISP/AS via ip-api, cached; private hops labelled 局域网). Read-only.",
	}, s.toolNetopsTracert)
	addTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_pingmulti",
		Description: "Batch / subnet ping (批量 Ping、网段 Ping): targets is a comma/space separated host list or a CIDR " +
			"(e.g. 192.168.0.0/24, capped at 256 hosts). Returns per-host sent/received/loss/min/max/avg/jitter/alive. Read-only.",
	}, s.toolNetopsPingMulti)
	addTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_geo",
		Description: "Resolve 归属地 (country/region/city), ISP and AS for one IP. Private/loopback addresses are labelled " +
			"局域网 without network access; public IPs use ip-api.com (zh-CN) and are cached. Read-only.",
	}, s.toolNetopsGeo)
	addTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_ipcheck",
		Description: "Probe an IP with ping + ARP (SendARP) on the local subnet: online? MAC address? " +
			"Use for IP-in-use / possible gateway-spoof checks. Read-only.",
	}, s.toolNetopsIPCheck)
	addTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_sessions",
		Description: "Count current local TCP/UDP sessions (total / established / listen / timewait / UDP / " +
			"distinct PIDs) from netstat. Read-only.",
	}, s.toolNetopsSessions)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_wifi",
		Description: "Show current Wi-Fi interface info (SSID, BSSID, signal, state, radio type) via netsh. Read-only.",
	}, s.toolNetopsWifi)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_speedtest",
		Description: "Measure download throughput from a large HTTP(S) file URL. Read-only network probe.",
	}, s.toolNetopsSpeedtest)
	addTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_hostscan",
		Description: "Host discovery (主机发现): sweep a CIDR with TCP/Ping/mixed probes, return alive hosts with " +
			"MAC/OUI vendor/role/RTT plus progress and gateway. Blocks until done (<=90s). Read-only.",
	}, s.toolNetopsHostScan)
	addTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_run",
		Description: "Run the full network-ops CLI (0-10): scan/ping/trace/loop/conflict/dhcp/speed/session/port/wifi/" +
			"camera/mtu/mac. Required: action. Optional: target, extra (additional switches, e.g. '-Geo' or '-Duration 6'). " +
			"Returns parsed key=value map and raw output.",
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
	Target string `json:"target" jsonschema:"host name or IP address"`
	Count  int    `json:"count,omitempty" jsonschema:"echo count (1-60, default 4)"`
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

func (s *Server) toolNetopsPing(ctx context.Context, req *sdkmcp.CallToolRequest, in netopsPingIn) (*sdkmcp.CallToolResult, netops.PingResult, error) {
	if err := s.gateExec(ctx, req, "", "timdft_netops_ping "+in.Target, RiskRead); err != nil {
		return nil, netops.PingResult{}, err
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
