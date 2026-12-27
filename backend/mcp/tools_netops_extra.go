package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/junzhoublog/timdft/backend/netops"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// ④ netops 只读工具补齐：把 Go 实现的实用计算/查询能力开放给内置 AI 与外接
// 智能体（此前只有 PS 子集可用）。全部为只读操作、对象形输出。
func (s *Server) registerNetopsExtraTools(srv *sdkmcp.Server) {
	if s.env.Netops == nil {
		return
	}
	svc := s.env.Netops
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_subnet",
		Description: "IPv4/IPv6 子网计算：网络/广播/掩码/反掩码/前缀/可用主机/类别与地址构成。只读。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in struct {
		CIDR string `json:"cidr" jsonschema:"CIDR like 192.168.1.0/24 or 2001:db8::/64"`
	}) (*sdkmcp.CallToolResult, netops.SubnetDetail, error) {
		if err := s.gateExec(ctx, req, "", "timdft_netops_subnet "+in.CIDR, RiskRead); err != nil {
			return nil, netops.SubnetDetail{}, err
		}
		return nil, svc.SubnetDetail(in.CIDR), nil
	})
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_ipinfo",
		Description: "本机主机名/主 IP/公网出口与全部地址（含类型/范围）。只读。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in struct{}) (*sdkmcp.CallToolResult, map[string]any, error) {
		if err := s.gateExec(ctx, req, "", "timdft_netops_ipinfo", RiskRead); err != nil {
			return nil, nil, err
		}
		return nil, svc.IPInfoDetail(), nil
	})
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_ipquery",
		Description: "任意公网 IP 的归属地/运营商/AS 查询（缓存）。只读。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in struct {
		IP string `json:"ip" jsonschema:"IP address to query"`
	}) (*sdkmcp.CallToolResult, map[string]any, error) {
		if strings.TrimSpace(in.IP) == "" {
			return nil, nil, fmt.Errorf("ip is required")
		}
		if err := s.gateExec(ctx, req, "", "timdft_netops_ipquery "+in.IP, RiskRead); err != nil {
			return nil, nil, err
		}
		return nil, svc.IPQuery(in.IP), nil
	})
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_mac",
		Description: "MAC OUI 厂商查询与四种格式转换（colon/hyphen/dot/plain）。只读。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in struct {
		MAC string `json:"mac" jsonschema:"MAC address like 68:dd:b7:00:11:22"`
	}) (*sdkmcp.CallToolResult, netops.KV, error) {
		if err := s.gateExec(ctx, req, "", "timdft_netops_mac "+in.MAC, RiskRead); err != nil {
			return nil, nil, err
		}
		return nil, svc.MacQuery(in.MAC), nil
	})
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_arp",
		Description: "本机 ARP 表（IP/MAC/类型/厂商/网卡）。只读。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in struct{}) (*sdkmcp.CallToolResult, map[string]any, error) {
		if err := s.gateExec(ctx, req, "", "timdft_netops_arp", RiskRead); err != nil {
			return nil, nil, err
		}
		rows := svc.MacArp()
		return nil, map[string]any{"total": len(rows), "items": rows}, nil
	})
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_routes",
		Description: "IPv4+IPv6 路由表（默认路由/接口/跃点分布）。只读。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in struct{}) (*sdkmcp.CallToolResult, map[string]any, error) {
		if err := s.gateExec(ctx, req, "", "timdft_netops_routes", RiskRead); err != nil {
			return nil, nil, err
		}
		return nil, svc.RouteTableFull(), nil
	})
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_dns",
		Description: "DNS 查询（系统解析器，A/AAAA 记录与耗时；空域名直接提示）。只读。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in struct {
		Domain string `json:"domain" jsonschema:"domain to resolve, e.g. www.baidu.com"`
	}) (*sdkmcp.CallToolResult, map[string]any, error) {
		if err := s.gateExec(ctx, req, "", "timdft_netops_dns "+in.Domain, RiskRead); err != nil {
			return nil, nil, err
		}
		return nil, svc.DnsLookup(in.Domain), nil
	})
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_ssl",
		Description: "SSL/TLS 证书检查（主题/颁发者/有效期/协议/套件/DNS 名与健康度）。只读。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in struct {
		Host string `json:"host" jsonschema:"host:port like www.baidu.com:443 or www.baidu.com"`
	}) (*sdkmcp.CallToolResult, map[string]any, error) {
		if err := s.gateExec(ctx, req, "", "timdft_netops_ssl "+in.Host, RiskRead); err != nil {
			return nil, nil, err
		}
		return nil, svc.SslCheck(in.Host), nil
	})
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_mtu",
		Description: "MTU 探测（Ping DF 逐档，含建议与可达性）。只读。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in struct {
		Host string `json:"host" jsonschema:"target host/IP"`
	}) (*sdkmcp.CallToolResult, map[string]any, error) {
		if err := s.gateExec(ctx, req, "", "timdft_netops_mtu "+in.Host, RiskRead); err != nil {
			return nil, nil, err
		}
		return nil, svc.MtuProbe(in.Host), nil
	})
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_sites",
		Description: "站点连通测试（固定站点 + 可选自定义 host:port，含成功/失败/延迟）。只读。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in struct {
		Custom string `json:"custom,omitempty" jsonschema:"optional custom host:port"`
	}) (*sdkmcp.CallToolResult, map[string]any, error) {
		if err := s.gateExec(ctx, req, "", "timdft_netops_sites "+in.Custom, RiskRead); err != nil {
			return nil, nil, err
		}
		rows := svc.SiteTest(in.Custom)
		return nil, map[string]any{"total": len(rows), "items": rows}, nil
	})
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_connstats",
		Description: "连接统计（状态分布/Top 远程/服务命中）。只读。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in struct{}) (*sdkmcp.CallToolResult, map[string]any, error) {
		if err := s.gateExec(ctx, req, "", "timdft_netops_connstats", RiskRead); err != nil {
			return nil, nil, err
		}
		return nil, svc.ConnStats(), nil
	})
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_portproc",
		Description: "端口·服务·分类·进程·风险映射（监听端口与进程）。只读。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in struct{}) (*sdkmcp.CallToolResult, map[string]any, error) {
		if err := s.gateExec(ctx, req, "", "timdft_netops_portproc", RiskRead); err != nil {
			return nil, nil, err
		}
		rows := svc.PortProcess()
		return nil, map[string]any{"total": len(rows), "items": rows}, nil
	})
	addTool(s, srv, &sdkmcp.Tool{
		Name:        "timdft_netops_conntest",
		Description: "TCP 连接测试（host:port 可达性与握手时延）。只读。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in struct {
		Host      string `json:"host" jsonschema:"target host/IP"`
		Port      int    `json:"port" jsonschema:"target port (1-65535)"`
		TimeoutMs int    `json:"timeoutMs,omitempty" jsonschema:"dial timeout ms (default 2000)"`
	}) (*sdkmcp.CallToolResult, netops.KV, error) {
		if err := s.gateExec(ctx, req, "", "timdft_netops_conntest", RiskRead); err != nil {
			return nil, nil, err
		}
		return nil, svc.ConnTest(in.Host, in.Port, in.TimeoutMs), nil
	})
}
