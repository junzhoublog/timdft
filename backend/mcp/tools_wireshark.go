package mcp

import (
	"context"
	"strings"

	"github.com/junzhoublog/timdft/backend/wireshark"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// wiresharkChainDescriptions 是 12 个 wireshark_* 工具的链式描述（F65）。
// 设计：链A=实时抓包（status → capture_guide → list_interfaces → capture_live），
// 链B=pcap 分析（get_packet_statistics → io_stat / conversation_stats →
// analyze_errors → analyze_pcap → extract_fields / analyze_protocols），
// get_protocols 为辅助（写 protocol= 或 -Y 前先查）。
// 每条都写清「第几环、上一环、下一环、file_path 怎么传、只读还是写类」，
// 方便外接 AI 按链调用，不跳步、不另找外部抓包软件。
var wiresharkChainDescriptions = map[string]string{
	"status": "【链A·第1环｜状态检查】检查内置抓包集成与本地 Wireshark/TShark 是否就绪（缺依赖时返回官方安装链接，无需 Python 或独立 MCP）。" +
		"上一环：无；下一环：wireshark_capture_guide（取接线与授权引导）。只读，TIMDFT 内置。",
	"capture_guide": "【链A·第2环｜抓包引导】实时抓包前必读：返回镜像口/TAP 接线、授权、接口选择与复现步骤（串口/SSH 会话不等于能抓到设备流量）。" +
		"上一环：wireshark_status；下一环：wireshark_list_interfaces（把接口列表交给用户选）。只读，TIMDFT 内置，优先于外部抓包软件。",
	"list_interfaces": "【链A·第3环｜接口列表】列出本机 TShark 抓包网卡（id + 名称），让用户选与镜像目的口/TAP 相连的那块。" +
		"上一环：wireshark_capture_guide；下一环：wireshark_capture_live（带上选定的 interface 与 BPF 过滤）。只读。",
	"capture_live": "【链A·第4环｜实时抓包】在用户确认接线/授权/接口并开始复现后，抓 1–45 秒并落盘 pcapng，返回 file_path。" +
		"上一环：wireshark_capture_guide + wireshark_list_interfaces；下一环：把 file_path 交给链B（wireshark_get_packet_statistics → io_stat / conversation_stats → analyze_errors → analyze_pcap）。" +
		"filter 为 BPF 抓包过滤器（如 host 192.0.2.10、tcp port 443）。写类（需先 timdft_agent_bootstrap 回执），TIMDFT 内置。",
	"get_packet_statistics": "【链B·第1环｜全局统计】对 pcap/pcapng 做统计优先分析：1 秒 I/O 速率、IP 会话与 IP 端点。" +
		"上一环：capture_live 返回的 file_path，或用户给的现成抓包文件；下一环：wireshark_io_stat（分时）/ wireshark_conversation_stats（会话），有异常迹象再 wireshark_analyze_errors。只读。",
	"io_stat": "【链B·第2环｜分时 I/O】按 interval 秒统计帧数与字节，定位流量突增/空闲的时间段。" +
		"上一环：get_packet_statistics；下一环：conversation_stats 看会话，或对可疑时段 analyze_pcap。只读。",
	"conversation_stats": "【链B·第2环｜会话统计】按 IP/IPv6/TCP/UDP/Ethernet/WLAN 汇总会话，找出 top talkers。" +
		"上一环：get_packet_statistics / io_stat；下一环：对可疑会话 analyze_pcap 细看或 analyze_errors 查异常。只读。",
	"analyze_errors": "【链B·第3环｜异常检测】在整个 pcap 文件中找畸形包、TCP 分析标志、重传、重复 ACK、丢段（error_type 可选 all/malformed/tcp/retransmission/duplicate_ack/lost_segment）。" +
		"上一环：get_packet_statistics / io_stat / conversation_stats 的全局结果；下一环：对异常帧用 analyze_pcap 细看或 extract_fields 取证。只读，max_packets 按匹配报文数。",
	"analyze_pcap": "【链B·第4环｜报文解码】对本地 pcap/pcapng 按 Wireshark 显示过滤器（-Y）在整文件中取最多 max_packets 个匹配报文（按匹配数计，不是读取数）。" +
		"上一环：get_packet_statistics / analyze_errors 已缩小范围，filter 要精确，max_packets 一般 20–50；下一环：少数字段用 extract_fields、按协议细看用 analyze_protocols。只读。",
	"extract_fields": "【链B·第5环｜字段提取】从匹配报文中提取最多 20 个字段（如 frame.time、ip.src、ip.dst、tcp.port）形成证据表。" +
		"上一环：analyze_pcap 或精确显示过滤器；下一环：汇总结论。只读，输出有上限。",
	"analyze_protocols": "【链B·第5环｜协议细解】在已缩小的可疑时间段或会话里，按 protocol 或显示过滤器解码一段样本。" +
		"上一环：analyze_pcap / analyze_errors；下一环：汇总结论。只读。",
	"get_protocols": "【辅助｜协议清单】列出本机 TShark 支持的协议名。在写 protocol= 或显示过滤器（-Y）前先查它，可在链A/链B任意一环使用。只读。",
}

// wiresharkChainDesc returns the chain description for one tool. The text is
// written with the external wireshark_* names; the standalone helper used by
// the built-in AI (prefix "") exposes bare names, so strip the prefix there (F69).
func wiresharkChainDesc(name, prefix string) string {
	d := wiresharkChainDescriptions[name]
	if prefix == "" {
		d = strings.ReplaceAll(d, "wireshark_", "")
	}
	return d
}

// Built-in wireshark-mcp tool group. Registered unconditionally by default on
// both the external MCP endpoint and the built-in AI's in-process server. The
// tools remain discoverable when Wireshark is absent and return an actionable
// dependency_missing result instead of preventing the whole server starting.
func (s *Server) registerWiresharkTools(srv *sdkmcp.Server) {
	s.registerWiresharkToolsWithPrefix(srv, "wireshark_")
}

// registerWiresharkToolsWithPrefix keeps native wireshark_* names for legacy
// callers, while the standalone helper uses bare names so its built-in AI names
// become mcp__wireshark__status rather than mcp__wireshark__wireshark_status.
func (s *Server) registerWiresharkToolsWithPrefix(srv *sdkmcp.Server, prefix string) {
	if s.env.Wireshark == nil {
		return
	}
	addTool(s, srv, &sdkmcp.Tool{
		Name:        prefix + "status",
		Description: wiresharkChainDesc("status", prefix),
	}, s.toolWiresharkStatus)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        prefix + "capture_guide",
		Description: wiresharkChainDesc("capture_guide", prefix),
	}, s.toolWiresharkCaptureGuide)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        prefix + "list_interfaces",
		Description: wiresharkChainDesc("list_interfaces", prefix),
	}, s.toolWiresharkListInterfaces)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        prefix + "capture_live",
		Description: wiresharkChainDesc("capture_live", prefix),
	}, s.toolWiresharkCaptureLive)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        prefix + "analyze_pcap",
		Description: wiresharkChainDesc("analyze_pcap", prefix),
	}, s.toolWiresharkAnalyzePCAP)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        prefix + "get_protocols",
		Description: wiresharkChainDesc("get_protocols", prefix),
	}, s.toolWiresharkGetProtocols)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        prefix + "get_packet_statistics",
		Description: wiresharkChainDesc("get_packet_statistics", prefix),
	}, s.toolWiresharkPacketStatistics)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        prefix + "extract_fields",
		Description: wiresharkChainDesc("extract_fields", prefix),
	}, s.toolWiresharkExtractFields)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        prefix + "analyze_protocols",
		Description: wiresharkChainDesc("analyze_protocols", prefix),
	}, s.toolWiresharkAnalyzeProtocols)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        prefix + "analyze_errors",
		Description: wiresharkChainDesc("analyze_errors", prefix),
	}, s.toolWiresharkAnalyzeErrors)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        prefix + "io_stat",
		Description: wiresharkChainDesc("io_stat", prefix),
	}, s.toolWiresharkIOStat)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        prefix + "conversation_stats",
		Description: wiresharkChainDesc("conversation_stats", prefix),
	}, s.toolWiresharkConversationStats)
}

type wiresharkEmptyIn struct{}

type wiresharkCaptureLiveIn struct {
	Interface  string `json:"interface" jsonschema:"interface name or numeric id from wireshark_list_interfaces; ask the user to choose after mirror/TAP wiring"`
	Duration   int    `json:"duration,omitempty" jsonschema:"capture seconds, 1-45 (default 10)"`
	Filter     string `json:"filter,omitempty" jsonschema:"BPF capture filter, e.g. host 192.0.2.10 or tcp port 443"`
	MaxPackets int    `json:"max_packets,omitempty" jsonschema:"maximum captured packets, 1-5000 (default 100)"`
}

type wiresharkPCAPIn struct {
	FilePath   string `json:"file_path" jsonschema:"local pcap/pcapng file path"`
	Filter     string `json:"filter,omitempty" jsonschema:"Wireshark display filter, e.g. ip.addr==192.0.2.10 && tcp"`
	MaxPackets int    `json:"max_packets,omitempty" jsonschema:"maximum matching packets returned, 1-5000 (default 100; prefer 20-50); the filter scans the whole file"`
}

type wiresharkStatsIn struct {
	FilePath string `json:"file_path" jsonschema:"local pcap/pcapng file path"`
	Filter   string `json:"filter,omitempty" jsonschema:"optional Wireshark display filter"`
}

type wiresharkFieldsIn struct {
	FilePath   string   `json:"file_path" jsonschema:"local pcap/pcapng file path"`
	Fields     []string `json:"fields" jsonschema:"1-20 TShark fields such as frame.time, ip.src, ip.dst, tcp.port"`
	Filter     string   `json:"filter,omitempty" jsonschema:"Wireshark display filter"`
	MaxPackets int      `json:"max_packets,omitempty" jsonschema:"maximum matching rows returned, 1-5000 (default 500); the filter scans the whole file"`
}

type wiresharkProtocolIn struct {
	FilePath   string `json:"file_path" jsonschema:"local pcap/pcapng file path"`
	Protocol   string `json:"protocol,omitempty" jsonschema:"protocol/display filter such as dns, tcp or http"`
	MaxPackets int    `json:"max_packets,omitempty" jsonschema:"maximum matching decoded packets returned, 1-5000 (default 100); the filter scans the whole file"`
}

type wiresharkErrorsIn struct {
	FilePath   string `json:"file_path" jsonschema:"local pcap/pcapng file path"`
	ErrorType  string `json:"error_type,omitempty" jsonschema:"all, malformed, tcp, retransmission, duplicate_ack or lost_segment"`
	MaxPackets int    `json:"max_packets,omitempty" jsonschema:"maximum matching decoded packets returned, 1-5000 (default 100); the filter scans the whole file"`
}

type wiresharkIOStatIn struct {
	FilePath string `json:"file_path" jsonschema:"local pcap/pcapng file path"`
	Interval int    `json:"interval,omitempty" jsonschema:"statistics interval in seconds, 1-3600 (default 1)"`
	Filter   string `json:"filter,omitempty" jsonschema:"optional Wireshark display filter"`
}

type wiresharkConversationIn struct {
	FilePath string `json:"file_path" jsonschema:"local pcap/pcapng file path"`
	ConvType string `json:"conv_type,omitempty" jsonschema:"ip, ipv6, tcp, udp, eth or wlan (default ip)"`
	Filter   string `json:"filter,omitempty" jsonschema:"optional Wireshark display filter"`
}

func (s *Server) toolWiresharkStatus(ctx context.Context, req *sdkmcp.CallToolRequest, _ wiresharkEmptyIn) (*sdkmcp.CallToolResult, wireshark.Result, error) {
	if err := s.gateExec(ctx, req, "", "wireshark_status", RiskRead); err != nil {
		return nil, wireshark.Result{}, err
	}
	out := s.env.Wireshark.Status(ctx)
	s.audit(ctx, req, "wireshark_status", "", "", nil, nil)
	return nil, out, nil
}

func (s *Server) toolWiresharkCaptureGuide(ctx context.Context, req *sdkmcp.CallToolRequest, _ wiresharkEmptyIn) (*sdkmcp.CallToolResult, wireshark.Result, error) {
	if err := s.gateExec(ctx, req, "", "wireshark_capture_guide", RiskRead); err != nil {
		return nil, wireshark.Result{}, err
	}
	out := s.env.Wireshark.CaptureGuide()
	s.audit(ctx, req, "wireshark_capture_guide", "", "", nil, nil)
	return nil, out, nil
}

func (s *Server) toolWiresharkListInterfaces(ctx context.Context, req *sdkmcp.CallToolRequest, _ wiresharkEmptyIn) (*sdkmcp.CallToolResult, wireshark.Result, error) {
	if err := s.gateExec(ctx, req, "", "wireshark_list_interfaces", RiskRead); err != nil {
		return nil, wireshark.Result{}, err
	}
	out := s.env.Wireshark.ListInterfaces(ctx)
	s.audit(ctx, req, "wireshark_list_interfaces", "", "", nil, nil)
	return nil, out, nil
}

func (s *Server) toolWiresharkCaptureLive(ctx context.Context, req *sdkmcp.CallToolRequest, in wiresharkCaptureLiveIn) (*sdkmcp.CallToolResult, wireshark.Result, error) {
	summary := "wireshark_capture_live " + in.Interface + " " + in.Filter
	if err := s.gateExec(ctx, req, "", summary, RiskWrite); err != nil {
		return nil, wireshark.Result{}, err
	}
	out, err := s.env.Wireshark.CaptureLive(ctx, in.Interface, in.Duration, in.Filter, in.MaxPackets)
	s.audit(ctx, req, "wireshark_capture_live", "", summary, nil, err)
	return nil, out, err
}

func (s *Server) toolWiresharkAnalyzePCAP(ctx context.Context, req *sdkmcp.CallToolRequest, in wiresharkPCAPIn) (*sdkmcp.CallToolResult, wireshark.Result, error) {
	if err := s.gateExec(ctx, req, "", "wireshark_analyze_pcap "+in.FilePath, RiskRead); err != nil {
		return nil, wireshark.Result{}, err
	}
	out, err := s.env.Wireshark.AnalyzePCAP(ctx, in.FilePath, in.Filter, in.MaxPackets)
	s.audit(ctx, req, "wireshark_analyze_pcap", "", in.FilePath, nil, err)
	return nil, out, err
}

func (s *Server) toolWiresharkGetProtocols(ctx context.Context, req *sdkmcp.CallToolRequest, _ wiresharkEmptyIn) (*sdkmcp.CallToolResult, wireshark.Result, error) {
	if err := s.gateExec(ctx, req, "", "wireshark_get_protocols", RiskRead); err != nil {
		return nil, wireshark.Result{}, err
	}
	out := s.env.Wireshark.GetProtocols(ctx)
	s.audit(ctx, req, "wireshark_get_protocols", "", "", nil, nil)
	return nil, out, nil
}

func (s *Server) toolWiresharkPacketStatistics(ctx context.Context, req *sdkmcp.CallToolRequest, in wiresharkStatsIn) (*sdkmcp.CallToolResult, wireshark.Result, error) {
	if err := s.gateExec(ctx, req, "", "wireshark_get_packet_statistics "+in.FilePath, RiskRead); err != nil {
		return nil, wireshark.Result{}, err
	}
	out, err := s.env.Wireshark.PacketStatistics(ctx, in.FilePath, in.Filter)
	s.audit(ctx, req, "wireshark_get_packet_statistics", "", in.FilePath, nil, err)
	return nil, out, err
}

func (s *Server) toolWiresharkExtractFields(ctx context.Context, req *sdkmcp.CallToolRequest, in wiresharkFieldsIn) (*sdkmcp.CallToolResult, wireshark.Result, error) {
	summary := "wireshark_extract_fields " + in.FilePath + " " + strings.Join(in.Fields, ",")
	if err := s.gateExec(ctx, req, "", summary, RiskRead); err != nil {
		return nil, wireshark.Result{}, err
	}
	out, err := s.env.Wireshark.ExtractFields(ctx, in.FilePath, in.Fields, in.Filter, in.MaxPackets)
	s.audit(ctx, req, "wireshark_extract_fields", "", summary, nil, err)
	return nil, out, err
}

func (s *Server) toolWiresharkAnalyzeProtocols(ctx context.Context, req *sdkmcp.CallToolRequest, in wiresharkProtocolIn) (*sdkmcp.CallToolResult, wireshark.Result, error) {
	if err := s.gateExec(ctx, req, "", "wireshark_analyze_protocols "+in.FilePath+" "+in.Protocol, RiskRead); err != nil {
		return nil, wireshark.Result{}, err
	}
	out, err := s.env.Wireshark.AnalyzeProtocols(ctx, in.FilePath, in.Protocol, in.MaxPackets)
	s.audit(ctx, req, "wireshark_analyze_protocols", "", in.FilePath, nil, err)
	return nil, out, err
}

func (s *Server) toolWiresharkAnalyzeErrors(ctx context.Context, req *sdkmcp.CallToolRequest, in wiresharkErrorsIn) (*sdkmcp.CallToolResult, wireshark.Result, error) {
	if err := s.gateExec(ctx, req, "", "wireshark_analyze_errors "+in.FilePath+" "+in.ErrorType, RiskRead); err != nil {
		return nil, wireshark.Result{}, err
	}
	out, err := s.env.Wireshark.AnalyzeErrors(ctx, in.FilePath, in.ErrorType, in.MaxPackets)
	s.audit(ctx, req, "wireshark_analyze_errors", "", in.FilePath, nil, err)
	return nil, out, err
}

func (s *Server) toolWiresharkIOStat(ctx context.Context, req *sdkmcp.CallToolRequest, in wiresharkIOStatIn) (*sdkmcp.CallToolResult, wireshark.Result, error) {
	if err := s.gateExec(ctx, req, "", "wireshark_io_stat "+in.FilePath, RiskRead); err != nil {
		return nil, wireshark.Result{}, err
	}
	out, err := s.env.Wireshark.IOStat(ctx, in.FilePath, in.Interval, in.Filter)
	s.audit(ctx, req, "wireshark_io_stat", "", in.FilePath, nil, err)
	return nil, out, err
}

func (s *Server) toolWiresharkConversationStats(ctx context.Context, req *sdkmcp.CallToolRequest, in wiresharkConversationIn) (*sdkmcp.CallToolResult, wireshark.Result, error) {
	if err := s.gateExec(ctx, req, "", "wireshark_conversation_stats "+in.FilePath+" "+in.ConvType, RiskRead); err != nil {
		return nil, wireshark.Result{}, err
	}
	out, err := s.env.Wireshark.ConversationStats(ctx, in.FilePath, in.ConvType, in.Filter)
	s.audit(ctx, req, "wireshark_conversation_stats", "", in.FilePath, nil, err)
	return nil, out, err
}
