package mcp

import (
	"context"
	"strings"

	"github.com/junzhoublog/timdft/backend/wireshark"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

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
		Name: prefix + "status",
		Description: "Check the built-in wireshark-mcp integration and local Wireshark/TShark dependency. Always available; " +
			"returns official install links when missing. No Python or separate MCP server is required.",
	}, s.toolWiresharkStatus)
	addTool(s, srv, &sdkmcp.Tool{
		Name: prefix + "capture_guide",
		Description: "REQUIRED before live troubleshooting capture: give the user the physical mirror-port/TAP connection, " +
			"authorization, interface-selection and reproduce-the-fault steps. A serial/SSH session alone does not capture device packets.",
	}, s.toolWiresharkCaptureGuide)
	addTool(s, srv, &sdkmcp.Tool{
		Name: prefix + "list_interfaces",
		Description: "List local TShark capture interfaces. Call after wireshark_capture_guide and let the user choose the NIC " +
			"connected to the switch mirror destination or Ethernet TAP.",
	}, s.toolWiresharkListInterfaces)
	addTool(s, srv, &sdkmcp.Tool{
		Name: prefix + "capture_live",
		Description: "Capture live packets for 1–45 seconds after the user confirms wiring, authorization and interface, then starts " +
			"reproducing the fault. filter is a BPF capture filter (host 192.0.2.10, tcp port 443). Requires prior wireshark_capture_guide.",
	}, s.toolWiresharkCaptureLive)
	addTool(s, srv, &sdkmcp.Tool{
		Name: prefix + "analyze_pcap",
		Description: "Return a bounded number of decoded packets from a local pcap/pcapng. filter is a Wireshark display filter (-Y). " +
			"Use only after statistics, with a precise filter and normally max_packets=20–50.",
	}, s.toolWiresharkAnalyzePCAP)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        prefix + "get_protocols",
		Description: "List protocols supported by the installed TShark. Read-only.",
	}, s.toolWiresharkGetProtocols)
	addTool(s, srv, &sdkmcp.Tool{
		Name: prefix + "get_packet_statistics",
		Description: "Statistics-first pcap analysis: 1-second I/O rates, IP conversations and IP endpoints across the file. " +
			"Prefer this before requesting packet details.",
	}, s.toolWiresharkPacketStatistics)
	addTool(s, srv, &sdkmcp.Tool{
		Name: prefix + "extract_fields",
		Description: "Extract up to 20 named fields (for example frame.time, ip.src, ip.dst, tcp.port) from bounded matching packets. " +
			"Use precise display filters; output is capped.",
	}, s.toolWiresharkExtractFields)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        prefix + "analyze_protocols",
		Description: "Decode a bounded sample for one protocol/display filter after narrowing the suspicious time range or conversation.",
	}, s.toolWiresharkAnalyzeProtocols)
	addTool(s, srv, &sdkmcp.Tool{
		Name: prefix + "analyze_errors",
		Description: "Find malformed packets and TCP analysis flags, retransmissions, duplicate ACKs or lost segments. " +
			"Returns a bounded sample; combine with global statistics.",
	}, s.toolWiresharkAnalyzeErrors)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        prefix + "io_stat",
		Description: "Compute I/O statistics over a pcap/pcapng at the requested interval. Statistics-first, read-only analysis.",
	}, s.toolWiresharkIOStat)
	addTool(s, srv, &sdkmcp.Tool{
		Name:        prefix + "conversation_stats",
		Description: "Summarize IP/IPv6/TCP/UDP/Ethernet/WLAN conversations. Use to identify top talkers before packet-level inspection.",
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
	MaxPackets int    `json:"max_packets,omitempty" jsonschema:"maximum decoded packets, 1-5000 (default 100; prefer 20-50)"`
}

type wiresharkStatsIn struct {
	FilePath string `json:"file_path" jsonschema:"local pcap/pcapng file path"`
	Filter   string `json:"filter,omitempty" jsonschema:"optional Wireshark display filter"`
}

type wiresharkFieldsIn struct {
	FilePath   string   `json:"file_path" jsonschema:"local pcap/pcapng file path"`
	Fields     []string `json:"fields" jsonschema:"1-20 TShark fields such as frame.time, ip.src, ip.dst, tcp.port"`
	Filter     string   `json:"filter,omitempty" jsonschema:"Wireshark display filter"`
	MaxPackets int      `json:"max_packets,omitempty" jsonschema:"maximum rows, 1-5000 (default 500)"`
}

type wiresharkProtocolIn struct {
	FilePath   string `json:"file_path" jsonschema:"local pcap/pcapng file path"`
	Protocol   string `json:"protocol,omitempty" jsonschema:"protocol/display filter such as dns, tcp or http"`
	MaxPackets int    `json:"max_packets,omitempty" jsonschema:"maximum decoded packets, 1-5000 (default 100)"`
}

type wiresharkErrorsIn struct {
	FilePath   string `json:"file_path" jsonschema:"local pcap/pcapng file path"`
	ErrorType  string `json:"error_type,omitempty" jsonschema:"all, malformed, tcp, retransmission, duplicate_ack or lost_segment"`
	MaxPackets int    `json:"max_packets,omitempty" jsonschema:"maximum decoded packets, 1-5000 (default 100)"`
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
