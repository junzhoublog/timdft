package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/junzhoublog/timdft/backend/netops"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// 网络工具箱 23 项 UI 功能对应的 MCP 工具（v1.5.78 / F64）。
// 现有 timdft_netops_* 保留，本文件补齐 UI 有页面但此前没有独立工具的功能，
// 并把工具描述统一为「中文功能名 + 子功能 + 只读/写类 + 优先于外部工具」，
// 让外接 AI 能按功能名找到对应工具，而不是去找外部 ping/扫描/抓包软件。

// LocalServiceRequest 是本地服务（HTTP/TFTP/Syslog/DHCP/RADIUS/FTP/SSH/…）启停参数。
// 由 App 层 mcpLocalService 实现，MCP 包只负责校验与风险闸门。
type LocalServiceRequest struct {
	Action         string `json:"action" jsonschema:"start（启动服务）| stop（按 serverId 停止）"`
	Service        string `json:"service,omitempty" jsonschema:"http | tftp | syslog | dhcp | radius | ftp | ssh | telnet | nfs | s3"`
	ServerID       string `json:"serverId,omitempty" jsonschema:"stop 时填启动返回的 id"`
	RootDir        string `json:"rootDir,omitempty" jsonschema:"http/tftp/ftp/ssh/s3 的共享目录"`
	Port           int    `json:"port,omitempty" jsonschema:"监听端口（留空用默认：http 8080 / tftp 69 / syslog 514 / dhcp 67 / radius 1812 / ftp 21 / ssh 22 / telnet 23 / nfs 2049 / s3 9000）"`
	Bind           string `json:"bind,omitempty" jsonschema:"syslog/dhcp/radius 绑定地址（留空表示全部网卡）"`
	PoolStart      string `json:"poolStart,omitempty" jsonschema:"DHCP 地址池起"`
	PoolEnd        string `json:"poolEnd,omitempty" jsonschema:"DHCP 地址池止"`
	Netmask        string `json:"netmask,omitempty" jsonschema:"DHCP 子网掩码"`
	Gateway        string `json:"gateway,omitempty" jsonschema:"DHCP 网关"`
	DNS            string `json:"dns,omitempty" jsonschema:"DHCP 下发 DNS"`
	LeaseSeconds   int    `json:"leaseSeconds,omitempty" jsonschema:"DHCP 租约秒数"`
	Secret         string `json:"secret,omitempty" jsonschema:"RADIUS 共享密钥"`
	Accounts       string `json:"accounts,omitempty" jsonschema:"RADIUS 账号（user:pass 逗号分隔）"`
	Username       string `json:"username,omitempty" jsonschema:"ftp/ssh 用户名"`
	Password       string `json:"password,omitempty" jsonschema:"ftp/ssh/telnet 密码"`
	ListDir        bool   `json:"listDir,omitempty" jsonschema:"http 是否允许目录列表"`
	BlockSize      int    `json:"blockSize,omitempty" jsonschema:"TFTP 块大小"`
	Anonymous      bool   `json:"anonymous,omitempty" jsonschema:"ftp 是否允许匿名（高风险，默认关闭）"`
	AccessKey      string `json:"accessKey,omitempty" jsonschema:"S3 access key"`
	SecretKey      string `json:"secretKey,omitempty" jsonschema:"S3 secret key"`
	TimeoutSeconds int    `json:"timeoutSeconds,omitempty" jsonschema:"到时自动停止秒数（0 表示不自动停止）"`
}

// pollJob 轮询一个后台作业直到 done() 为真或超时；ctx 取消时返回 ctx.Err()。
func pollJob(ctx context.Context, timeout time.Duration, done func() bool) error {
	deadline := time.Now().Add(timeout)
	for {
		if done() {
			return nil
		}
		if time.Now().After(deadline) {
			return context.DeadlineExceeded
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(400 * time.Millisecond):
		}
	}
}

// toolPSFeature 调用内嵌 netops CLI（NetopsPSRun）的某个 action。
// 这些都是只读探测，对应 UI 中走 NetopsPSStart/NetopsPSRun 的功能页。
func (s *Server) toolPSFeature(ctx context.Context, req *sdkmcp.CallToolRequest, tool, action, target, extra string) (*sdkmcp.CallToolResult, netops.PSResult, error) {
	if s.env.NetopsPSRun == nil {
		return nil, netops.PSResult{}, errNetopsUnavailable
	}
	if err := s.gateExec(ctx, req, "", tool+" "+action+" "+target, RiskRead); err != nil {
		return nil, netops.PSResult{}, err
	}
	out := s.env.NetopsPSRun(action, target, extra)
	s.audit(ctx, req, tool, "", action+" "+target, nil, nil)
	return nil, out, nil
}

type netopsPSFeatureIn struct {
	Target string `json:"target,omitempty" jsonschema:"目标（按功能需要：CIDR / IP / MAC，可留空）"`
	Extra  string `json:"extra,omitempty" jsonschema:"附加 CLI 参数，例如 '-Duration 6' 或 '-TimeoutMs 2000'"`
}

func (s *Server) registerNetopsFeatureTools(srv *sdkmcp.Server) {
	if s.env.Netops == nil {
		return
	}
	svc := s.env.Netops

	// ── 诊断检测：终端端口（LLDP/CDP 接入定位）────────────────────────────
	addAuditedTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_lldpport",
		Description: "终端端口定位（LLDP/CDP）：按 MAC/IP/厂商查终端接在交换机哪个端口、哪个 VLAN，含 LLDP/CDP 邻居信息。" +
			"只读，TIMDFT 内置（netops CLI port），优先于外部扫描工具。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in netopsPSFeatureIn) (*sdkmcp.CallToolResult, netops.PSResult, error) {
		return s.toolPSFeature(ctx, req, "timdft_netops_lldpport", "port", in.Target, in.Extra)
	})

	// ── 故障检测：环路检测 / DHCP 检测 / IP 冲突检测 ──────────────────────
	addAuditedTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_loopdetect",
		Description: "二层环路检测：通过广播/MAC 漂移/生成树与流控帧（pause 帧）等启发式判断网内是否存在环路。" +
			"只读，TIMDFT 内置（netops CLI loop），优先于外部环路排查工具。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in netopsPSFeatureIn) (*sdkmcp.CallToolResult, netops.PSResult, error) {
		return s.toolPSFeature(ctx, req, "timdft_netops_loopdetect", "loop", in.Target, in.Extra)
	})
	addAuditedTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_dhcpdetect",
		Description: "DHCP 检测：发现网内 DHCP 服务器（合法/私接小路由）、 Offer 来源与分配参数，用于非法 DHCP 与拿不到地址的排查。" +
			"只读，TIMDFT 内置（netops CLI dhcp），优先于外部 DHCP 扫描工具。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in netopsPSFeatureIn) (*sdkmcp.CallToolResult, netops.PSResult, error) {
		return s.toolPSFeature(ctx, req, "timdft_netops_dhcpdetect", "dhcp", in.Target, in.Extra)
	})
	addAuditedTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_ipconflict",
		Description: "IP 冲突检测：对网段做 SendARP+Ping 交叉探测，发现同一 IP 多个 MAC、免费 ARP 与冒充网关。" +
			"target 填 CIDR 或 IP 列表（≤300 个）。只读，TIMDFT 内置（netops CLI conflict），优先于外部冲突扫描工具。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in netopsPSFeatureIn) (*sdkmcp.CallToolResult, netops.PSResult, error) {
		if strings.TrimSpace(in.Target) == "" {
			return nil, netops.PSResult{}, fmt.Errorf("target 必填：CIDR（如 192.168.99.0/24）或 IP 列表")
		}
		return s.toolPSFeature(ctx, req, "timdft_netops_ipconflict", "conflict", in.Target, in.Extra)
	})

	// ── 无线和监控：WiFi 分析 ────────────────────────────────────────────
	addAuditedTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_wifianalysis",
		Description: "WiFi 分析：扫描周边 SSID/BSSID、信道、信号强度、加密方式与干扰，辅助信道拥塞与弱信号排查。" +
			"只读，TIMDFT 内置（netops CLI wifi）；只看当前网卡用 timdft_netops_wifi。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in netopsPSFeatureIn) (*sdkmcp.CallToolResult, netops.PSResult, error) {
		return s.toolPSFeature(ctx, req, "timdft_netops_wifianalysis", "wifi", in.Target, in.Extra)
	})

	// ── 诊断检测：端口扫描 ──────────────────────────────────────────────
	type portscanIn struct {
		Target    string `json:"target" jsonschema:"目标主机或 IP"`
		RangeSpec string `json:"rangeSpec,omitempty" jsonschema:"端口范围：quick 关键端口 / common 1-1000（默认）/ normal 1-1024 / full 1-65535（全端口，危险动作需确认）/ 端口列表如 22,80,443"`
		Threads   int    `json:"threads,omitempty" jsonschema:"并发（默认 64，上限 512）"`
		TimeoutMs int    `json:"timeoutMs,omitempty" jsonschema:"单口超时 ms（默认 1200）"`
	}
	addAuditedTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_portscan",
		Description: "端口扫描：对目标主机扫端口，返回开放端口、服务名、分类、风险等级、时延与 Banner。" +
			"rangeSpec 支持 quick/common/normal/full 或端口列表；全端口扫描耗时很长且属危险动作，须先经用户确认。" +
			"只读探测（不改目标配置），TIMDFT 内置，优先于外部端口扫描工具。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in portscanIn) (*sdkmcp.CallToolResult, netops.PortScanState, error) {
		risk := RiskRead
		spec := strings.ToLower(strings.TrimSpace(in.RangeSpec))
		if spec == "full" || spec == "全端口" {
			risk = RiskDangerous
		}
		if err := s.gateExec(ctx, req, "", "timdft_netops_portscan "+in.Target+" "+in.RangeSpec, risk); err != nil {
			return nil, netops.PortScanState{}, err
		}
		id := svc.PortScanStart(in.Target, in.RangeSpec, in.Threads, in.TimeoutMs)
		err := pollJob(ctx, 150*time.Second, func() bool { return !svc.PortScanStatus(id).Running })
		st := svc.PortScanStatus(id)
		if err != nil {
			svc.PortScanStop(id)
		}
		s.audit(ctx, req, "timdft_netops_portscan", "", in.Target+" "+in.RangeSpec, nil, nil)
		return nil, st, nil
	})

	// ── 速度测试：内网测速 / 会话压测 ─────────────────────────────────────
	type lanspeedIn struct {
		Target    string `json:"target" jsonschema:"对端主机或 IP（需先启动打流服务端）"`
		Port      int    `json:"port,omitempty" jsonschema:"服务端端口（默认 9527）"`
		DurationS int    `json:"durationS,omitempty" jsonschema:"测速秒数（默认 8，上限 60）"`
		Streams   int    `json:"streams,omitempty" jsonschema:"并发流（默认 4，上限 8）"`
		Mode      string `json:"mode,omitempty" jsonschema:"down | up | both"`
		Engine    string `json:"engine,omitempty" jsonschema:"打流引擎（留空自动选择内置引擎或 iperf3）"`
	}
	addAuditedTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_lanspeed",
		Description: "内网测速（LAN speed test）：用内置打流引擎或 iperf3 测到对端的下行/上行/双向带宽，" +
			"支持时长与并发流。只读测速（不改对端配置）；对端服务端需在 UI「内网测速」页或 netops CLI 启动。" +
			"TIMDFT 内置，优先于外部测速工具。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in lanspeedIn) (*sdkmcp.CallToolResult, netops.LanState, error) {
		if err := s.gateExec(ctx, req, "", "timdft_netops_lanspeed "+in.Target, RiskRead); err != nil {
			return nil, netops.LanState{}, err
		}
		id := svc.LanSpeedStart(in.Target, in.Port, in.DurationS, in.Streams, in.Mode, in.Engine)
		wait := time.Duration(in.DurationS+30) * time.Second
		if wait > 120*time.Second {
			wait = 120 * time.Second
		}
		err := pollJob(ctx, wait, func() bool { return !svc.LanSpeedStatus(id).Running })
		st := svc.LanSpeedStatus(id)
		if err != nil {
			svc.LanSpeedStop(id)
		}
		s.audit(ctx, req, "timdft_netops_lanspeed", "", in.Target, nil, nil)
		return nil, st, nil
	})

	type sessionTestIn struct {
		Target    string `json:"target,omitempty" jsonschema:"目标 host:port（默认 127.0.0.1:80）"`
		Server    string `json:"server,omitempty" jsonschema:"主/备服务器标签"`
		DelayMs   int    `json:"delayMs,omitempty" jsonschema:"爬坡间隔 ms"`
		Threads   int    `json:"threads,omitempty" jsonschema:"并发（默认 10，上限 64）"`
		MaxConn   int    `json:"maxConn,omitempty" jsonschema:"最大连接数（默认/上限 10000）"`
		FailLimit int    `json:"failLimit,omitempty" jsonschema:"失败多少次后停止"`
	}
	addAuditedTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_sessiontest",
		Description: "会话测试（并发 TCP 压测）：对目标 host:port 逐步增加并发连接，观察成功/失败/峰值与连接释放，" +
			"用于验证前端或出口设备的会话数上限。属压测（危险动作），须先经用户明确同意并控制目标与规模。" +
			"TIMDFT 内置，优先于外部压测工具。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in sessionTestIn) (*sdkmcp.CallToolResult, netops.SessionState, error) {
		if err := s.gateExec(ctx, req, "", "timdft_netops_sessiontest "+in.Target, RiskDangerous); err != nil {
			return nil, netops.SessionState{}, err
		}
		id := svc.SessionStart(in.Target, in.Server, in.DelayMs, in.Threads, in.MaxConn, in.FailLimit)
		err := pollJob(ctx, 120*time.Second, func() bool { return !svc.SessionStatus(id).Running })
		st := svc.SessionStatus(id)
		if err != nil {
			svc.SessionStop(id)
		}
		s.audit(ctx, req, "timdft_netops_sessiontest", "", in.Target, nil, nil)
		return nil, st, nil
	})

	// ── 无线和监控：摄像头扫描 / 快照 ────────────────────────────────────
	type cameraIn struct {
		Action string `json:"action" jsonschema:"scan（摄像头发现/指纹）| snapshot（RTSP 单帧快照）"`
		Target string `json:"target,omitempty" jsonschema:"scan 用网段或 IP；snapshot 用摄像头 IP"`
		Rtsp   string `json:"rtsp,omitempty" jsonschema:"snapshot 用 RTSP 地址（含凭证时返回内容脱敏）"`
		Extra  string `json:"extra,omitempty" jsonschema:"scan 的附加参数"`
	}
	addAuditedTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_camera",
		Description: "摄像头扫描与快照：scan=发现网内摄像头（组播/指纹/厂商），snapshot=按 RTSP 抓一帧 JPEG 预览。" +
			"厂商操控（改密码）与批量升级属高风险写操作，只在 UI 开放、不经过本工具。" +
			"只读，TIMDFT 内置，优先于外部摄像头扫描工具。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in cameraIn) (*sdkmcp.CallToolResult, any, error) {
		switch strings.ToLower(strings.TrimSpace(in.Action)) {
		case "", "scan":
			res, out, err := s.toolPSFeature(ctx, req, "timdft_netops_camera", "camera", in.Target, in.Extra)
			return res, out, err
		case "snapshot":
			if s.env.NetopsCameraSnapshot == nil {
				return nil, nil, errNetopsUnavailable
			}
			if err := s.gateExec(ctx, req, "", "timdft_netops_camera snapshot "+in.Target, RiskRead); err != nil {
				return nil, nil, err
			}
			out := s.env.NetopsCameraSnapshot(in.Target, in.Rtsp)
			s.audit(ctx, req, "timdft_netops_camera", "", "snapshot "+in.Target, nil, nil)
			return nil, out, nil
		default:
			return nil, nil, fmt.Errorf("action 仅支持 scan | snapshot")
		}
	})

	// ── 实用工具：WiFi 密码 ──────────────────────────────────────────────
	type wifiPasswordIn struct {
		Action string `json:"action,omitempty" jsonschema:"list（只列已保存 SSID，默认）| show（显示指定 WiFi 的密码）"`
		Name   string `json:"name,omitempty" jsonschema:"show 时的 WiFi 名（SSID）"`
	}
	addAuditedTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_wifipassword",
		Description: "WiFi 密码查询（本机已保存的 WiFi 配置）：action=list 只列 SSID；action=show + name 显示该 WiFi 的密码与加密方式。" +
			"密码属敏感信息，show 为危险动作，须用户明确同意后才可读取。TIMDFT 内置（本机 netsh）。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in wifiPasswordIn) (*sdkmcp.CallToolResult, any, error) {
		switch strings.ToLower(strings.TrimSpace(in.Action)) {
		case "", "list":
			if err := s.gateExec(ctx, req, "", "timdft_netops_wifipassword list", RiskRead); err != nil {
				return nil, nil, err
			}
			names := svc.WifiProfiles()
			s.audit(ctx, req, "timdft_netops_wifipassword", "", "list", nil, nil)
			return nil, map[string]any{"profiles": names}, nil
		case "show":
			if strings.TrimSpace(in.Name) == "" {
				return nil, nil, fmt.Errorf("action=show 需要 name（SSID）")
			}
			if err := s.gateExec(ctx, req, "", "timdft_netops_wifipassword show "+in.Name, RiskDangerous); err != nil {
				return nil, nil, err
			}
			out := svc.WifiPassword(in.Name)
			s.audit(ctx, req, "timdft_netops_wifipassword", "", "show "+in.Name, nil, nil)
			return nil, out, nil
		default:
			return nil, nil, fmt.Errorf("action 仅支持 list | show")
		}
	})

	// ── 实用工具：本机设置 ───────────────────────────────────────────────
	type localSettingsIn struct {
		Action string `json:"action,omitempty" jsonschema:"show（查看网卡/IP/DNS，默认）| flush_dns | dhcp_renew | clear_proxy"`
	}
	addAuditedTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_localsettings",
		Description: "本机设置：show 查看网卡/IP/DNS 配置；flush_dns 清 DNS 缓存、dhcp_renew 重新 DHCP 续租、clear_proxy 关闭系统代理。" +
			"后三项会改本机状态，属写类动作须用户确认。TIMDFT 内置。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in localSettingsIn) (*sdkmcp.CallToolResult, any, error) {
		action := strings.TrimSpace(in.Action)
		if action == "" || action == "show" {
			if err := s.gateExec(ctx, req, "", "timdft_netops_localsettings show", RiskRead); err != nil {
				return nil, nil, err
			}
			s.audit(ctx, req, "timdft_netops_localsettings", "", "show", nil, nil)
			return nil, svc.LocalSettings(), nil
		}
		if err := s.gateExec(ctx, req, "", "timdft_netops_localsettings "+action, RiskWrite); err != nil {
			return nil, nil, err
		}
		out := svc.NetAction(action)
		s.audit(ctx, req, "timdft_netops_localsettings", "", action, nil, nil)
		return nil, out, nil
	})

	// ── 实用工具：运维百宝箱（打开本机管理控制台）─────────────────────────
	type toolboxIn struct {
		Name string `json:"name" jsonschema:"cmd | ps | ncpa | devmgmt | services | firewall | firewallcpl | taskmgr | calc | eventvwr | compmgmt | resmon | perfmon | diskmgmt | control | cmd_admin | ps_admin"`
	}
	addAuditedTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_toolbox",
		Description: "运维百宝箱：按白名单打开本机 Windows 管理控制台（cmd/powershell/网卡连接/设备管理器/服务/防火墙/任务管理器/计算器等）。" +
			"会启动本机进程，属写类动作须用户确认；只打开控制台，不代替你执行配置。TIMDFT 内置。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in toolboxIn) (*sdkmcp.CallToolResult, any, error) {
		if err := s.gateExec(ctx, req, "", "timdft_netops_toolbox "+in.Name, RiskWrite); err != nil {
			return nil, nil, err
		}
		err := svc.OpenSystemTool(in.Name)
		s.audit(ctx, req, "timdft_netops_toolbox", "", in.Name, nil, err)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]string{"opened": in.Name}, nil
	})

	// ── 网络服务：本地服务启停 ───────────────────────────────────────────
	addAuditedTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_localservice",
		Description: "本地服务（HTTP/TFTP/Syslog/DHCP/RADIUS/FTP/SSH/Telnet/NFS/S3）启停：start 启动内置服务，stop 按 serverId 停止。" +
			"用于临时文件共享、日志接收、地址下发、认证测试等。启动监听与停止服务都是危险动作，须用户明确同意；" +
			"需要账号密码的服务由用户提供，不在返回里回显密码。TIMDFT 内置。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in LocalServiceRequest) (*sdkmcp.CallToolResult, any, error) {
		if s.env.NetopsLocalService == nil {
			return nil, nil, errNetopsUnavailable
		}
		if err := s.gateExec(ctx, req, "", "timdft_netops_localservice "+in.Action+" "+in.Service, RiskDangerous); err != nil {
			return nil, nil, err
		}
		id, err := s.env.NetopsLocalService(in)
		s.audit(ctx, req, "timdft_netops_localservice", "", in.Action+" "+in.Service, nil, err)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]string{"action": in.Action, "service": in.Service, "id": id}, nil
	})

	// ── 网络服务：防火墙配置（远端主机 firewalld/ufw）─────────────────────
	type firewallIn struct {
		Action string `json:"action" jsonschema:"probe（探测防火墙类型与状态）| list_rules（查看端口规则）| enable | disable | autostart_on | autostart_off | apply"`
		ConnID string `json:"connId" jsonschema:"已保存连接 id（不在此传密码，用连接里保存的凭据）"`
	}
	addAuditedTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_netops_firewall",
		Description: "防火墙配置（远端 Linux 主机的 firewalld/ufw）：probe 探测防火墙类型与是否启用，list_rules 查看端口规则；" +
			"enable/disable/autostart_on/autostart_off/apply 会改远端防火墙状态，属危险动作须用户明确同意。" +
			"connId 用已保存连接（凭据走连接配置，不在此传密码）。TIMDFT 内置。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in firewallIn) (*sdkmcp.CallToolResult, any, error) {
		if s.env.NetopsFirewall == nil {
			return nil, nil, errNetopsUnavailable
		}
		risk := RiskRead
		switch in.Action {
		case "probe", "list_rules":
		default:
			risk = RiskDangerous
		}
		if err := s.gateExec(ctx, req, "", "timdft_netops_firewall "+in.Action+" "+in.ConnID, risk); err != nil {
			return nil, nil, err
		}
		out, err := s.env.NetopsFirewall(in.Action, in.ConnID)
		s.audit(ctx, req, "timdft_netops_firewall", "", in.Action+" "+in.ConnID, nil, err)
		if err != nil {
			return nil, nil, err
		}
		return nil, out, nil
	})

	// ── 能力目录：23 项 UI 功能 → MCP 工具 ───────────────────────────────
	addAuditedTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_toolbox_catalog",
		Description: "网络工具箱能力目录：23 项 UI 功能各自对应哪个 timdft_netops_* 工具或 netops_run action、" +
			"覆盖程度（full/partial/ui_only）、只读还是写类、注意事项。需要本机网络诊断时先查它再选工具。",
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest, _ struct{}) (*sdkmcp.CallToolResult, any, error) {
		s.audit(ctx, req, "timdft_toolbox_catalog", "", "", nil, nil)
		return nil, map[string]any{"features": toolboxCatalog()}, nil
	})
}

// toolboxFeature 是 23 项 UI 功能到 MCP 工具的映射条目。
type toolboxFeature struct {
	Group    string   `json:"group"`
	Feature  string   `json:"feature"`
	Tools    []string `json:"tools"`
	Coverage string   `json:"coverage"` // full | partial | ui_only
	Risk     string   `json:"risk"`     // read | write | dangerous | mixed
	Note     string   `json:"note,omitempty"`
}

func toolboxCatalog() []toolboxFeature {
	return []toolboxFeature{
		{Group: "诊断检测", Feature: "Ping 测试（单个/持续/批量/网段/TCP）", Tools: []string{"timdft_netops_ping", "timdft_netops_pingmulti", "timdft_netops_conntest"}, Coverage: "full", Risk: "read", Note: "ping=单个/连续/包长/tcpPort 循环 TCP Ping；pingmulti=批量与网段；conntest=单次 TCP 握手时延"},
		{Group: "诊断检测", Feature: "路由追踪", Tools: []string{"timdft_netops_tracert"}, Coverage: "full", Risk: "read"},
		{Group: "诊断检测", Feature: "端口扫描", Tools: []string{"timdft_netops_portscan"}, Coverage: "full", Risk: "mixed", Note: "full（全端口）为 dangerous，须用户确认"},
		{Group: "诊断检测", Feature: "主机发现", Tools: []string{"timdft_netops_hostscan"}, Coverage: "full", Risk: "read"},
		{Group: "诊断检测", Feature: "终端端口（LLDP/CDP 接入定位）", Tools: []string{"timdft_netops_lldpport"}, Coverage: "full", Risk: "read", Note: "等价 netops_run 的 port action"},
		{Group: "故障检测", Feature: "单独环路检测", Tools: []string{"timdft_netops_loopdetect"}, Coverage: "full", Risk: "read", Note: "等价 netops_run 的 loop action"},
		{Group: "故障检测", Feature: "DHCP 检测", Tools: []string{"timdft_netops_dhcpdetect"}, Coverage: "full", Risk: "read", Note: "等价 netops_run 的 dhcp action"},
		{Group: "故障检测", Feature: "IP 冲突检测", Tools: []string{"timdft_netops_ipconflict"}, Coverage: "full", Risk: "read", Note: "等价 netops_run 的 conflict action"},
		{Group: "速度测试", Feature: "外网测速", Tools: []string{"timdft_netops_speedtest", "timdft_netops_run"}, Coverage: "full", Risk: "read", Note: "speedtest=大文件下载测速；netops_run speed=Cloudflare 节点测速"},
		{Group: "速度测试", Feature: "内网测速（内置引擎 + iPerf3）", Tools: []string{"timdft_netops_lanspeed"}, Coverage: "full", Risk: "read", Note: "服务端在 UI 或 netops CLI 启动"},
		{Group: "速度测试", Feature: "会话测试（并发 TCP 压测）", Tools: []string{"timdft_netops_sessiontest"}, Coverage: "full", Risk: "dangerous", Note: "压测需用户同意"},
		{Group: "无线和监控", Feature: "WiFi 分析", Tools: []string{"timdft_netops_wifianalysis", "timdft_netops_wifi"}, Coverage: "full", Risk: "read"},
		{Group: "无线和监控", Feature: "摄像头扫描（发现 / 厂商操控 / 在线预览 / 批量升级）", Tools: []string{"timdft_netops_camera"}, Coverage: "partial", Risk: "read", Note: "只开放发现与 RTSP 快照；厂商操控（改密码）与批量升级只在 UI"},
		{Group: "实用工具", Feature: "子网计算", Tools: []string{"timdft_netops_subnet"}, Coverage: "full", Risk: "read"},
		{Group: "实用工具", Feature: "IP 信息检测", Tools: []string{"timdft_netops_ipinfo", "timdft_netops_ipquery", "timdft_netops_geo", "timdft_netops_ipcheck"}, Coverage: "full", Risk: "read"},
		{Group: "实用工具", Feature: "MAC 地址", Tools: []string{"timdft_netops_mac", "timdft_netops_arp"}, Coverage: "full", Risk: "read"},
		{Group: "实用工具", Feature: "WiFi 密码", Tools: []string{"timdft_netops_wifipassword"}, Coverage: "full", Risk: "mixed", Note: "list 只读；show 明文密码为 dangerous"},
		{Group: "实用工具", Feature: "路由表", Tools: []string{"timdft_netops_routes"}, Coverage: "full", Risk: "read"},
		{Group: "实用工具", Feature: "连接测试", Tools: []string{"timdft_netops_conntest", "timdft_netops_sites", "timdft_netops_dns", "timdft_netops_ssl", "timdft_netops_mtu", "timdft_netops_connstats", "timdft_netops_portproc", "timdft_netops_sessions"}, Coverage: "full", Risk: "read"},
		{Group: "实用工具", Feature: "本机设置", Tools: []string{"timdft_netops_localsettings"}, Coverage: "full", Risk: "mixed", Note: "show 只读；flush_dns/dhcp_renew/clear_proxy 为 write"},
		{Group: "实用工具", Feature: "运维百宝箱", Tools: []string{"timdft_netops_toolbox"}, Coverage: "partial", Risk: "write", Note: "打开本机管理控制台；唤醒 WOL 走 HostDiscovery 页面，未单独开放"},
		{Group: "网络服务", Feature: "本地服务（HTTP/FTP/TFTP/Syslog/DHCP/RADIUS 等）", Tools: []string{"timdft_netops_localservice"}, Coverage: "full", Risk: "dangerous", Note: "start/stop 启停监听，需用户同意"},
		{Group: "网络服务", Feature: "防火墙配置", Tools: []string{"timdft_netops_firewall"}, Coverage: "partial", Risk: "mixed", Note: "probe/list_rules 只读；enable/disable/autostart/apply 为 dangerous；规则编辑在 UI"},
	}
}
