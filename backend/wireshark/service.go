// Package wireshark provides the built-in wireshark-mcp compatible tool
// implementation used by the separate wireshark-mcp stdio helper. It invokes the
// locally installed TShark executable directly (never through a shell), so no
// Python process is required. Tool coverage and statistics-first workflow follow
// https://github.com/jayimu/wireshark_mcp (MIT).
package wireshark

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	InstallURL       = "https://www.wireshark.org/download.html"
	NpcapURL         = "https://npcap.com/#download"
	maxResultBytes   = 256 * 1024
	maxErrorBytes    = 64 * 1024
	maxPacketCount   = 5000
	maxCaptureSecond = 45
)

// Result is the common structured result returned by every built-in tool.
// Output deliberately remains text: packet JSON and tshark statistics can then
// be inspected by the model without imposing a lossy, protocol-specific schema.
type Result struct {
	Status     string      `json:"status"`
	Operation  string      `json:"operation"`
	Message    string      `json:"message,omitempty"`
	FilePath   string      `json:"file_path,omitempty"`
	TSharkPath string      `json:"tshark_path,omitempty"`
	Version    string      `json:"version,omitempty"`
	InstallURL string      `json:"install_url,omitempty"`
	NpcapURL   string      `json:"npcap_url,omitempty"`
	Output     string      `json:"output,omitempty"`
	Truncated  bool        `json:"truncated,omitempty"`
	Interfaces []Interface `json:"interfaces,omitempty"`
	Protocols  []string    `json:"protocols,omitempty"`
	Steps      []string    `json:"steps,omitempty"`
}

// Interface is one row parsed from tshark -D.
type Interface struct {
	ID          string `json:"id,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type commandResult struct {
	stdout    string
	stderr    string
	truncated bool
}

// Service is stateless. Detection runs on every call so installing Wireshark
// and clicking re-check takes effect without restarting TIMDFT.
type Service struct {
	lookPath   func(string) (string, error)
	runCommand func(context.Context, string, ...string) (commandResult, error)
	// runStream 用于按「匹配报文数」截断的分析类工具（O14）；nil 时用真实进程。
	runStream func(context.Context, string, int, packetStreamMode, ...string) (commandResult, error)
}

func NewService() *Service {
	return &Service{lookPath: exec.LookPath, runCommand: runProcess, runStream: runProcessLimited}
}

func missing(operation string, err error) Result {
	return Result{
		Status:     "dependency_missing",
		Operation:  operation,
		Message:    "未找到可用的 Wireshark/TShark。请安装完整 Wireshark（包含 TShark；Windows 抓包还需 Npcap），安装后点击“重新检测”。无需单独安装 wireshark-mcp 或 Python。若已安装到自定义目录，可设置 TIMDFT_TSHARK_PATH 指向 tshark 可执行文件。检测详情: " + err.Error(),
		InstallURL: InstallURL,
		NpcapURL:   NpcapURL,
	}
}

// Status reports whether the Wireshark/TShark dependency is usable.
func (s *Service) Status(ctx context.Context) Result {
	path, err := s.findTShark()
	if err != nil {
		return missing("status", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := s.runCommand(ctx, path, "-v")
	if err != nil {
		r := missing("status", fmt.Errorf("%s: %w", path, err))
		r.TSharkPath = path
		r.Output = strings.TrimSpace(out.stderr)
		return r
	}
	version := strings.TrimSpace(firstLine(out.stdout))
	if version == "" {
		version = strings.TrimSpace(firstLine(out.stderr))
	}
	return Result{Status: "ready", Operation: "status", TSharkPath: path, Version: version}
}

// CaptureGuide returns the physical-connection workflow an agent must present
// before starting a live capture. A serial/SSH console alone does not make the
// device's packets visible on the TIMDFT computer.
func (s *Service) CaptureGuide() Result {
	return Result{
		Status:    "user_connection_required",
		Operation: "capture_guide",
		Message:   "实时抓包前，先让用户确认已授权抓包并完成接线；不要只在串口/SSH 会话里执行抓包命令后声称已抓到设备流量。TIMDFT 已内置本机抓包（wireshark_* 工具，本机 tshark + Wireshark GUI，无需另装抓包 MCP）；需要抓包排查时优先走本流程，不要另找外部抓包软件。",
		Steps: []string{
			"确认故障点和要观察的双向流量：终端本机、设备物理端口、上联链路，或某条 VLAN。",
			"优先让现场人员把电脑接到交换机的镜像目的端口（源端口/源 VLAN 镜像到该口），或在设备与上联之间串入以太网 TAP；普通直连网卡只能看到本机及广播/组播流量，看不到其他端口的单播流量。",
			"如需配置交换机镜像，把源端口、目的端口和方向列给用户确认，再走正常设备变更审批；不要为抓包擅自修改生产配置。",
			"确认已安装 Wireshark/TShark（Windows 同时需要 Npcap），再调用 wireshark_list_interfaces，让用户选择与镜像口/TAP 相连的网卡。",
			"让用户开始复现故障，然后调用 wireshark_capture_live；尽量用 BPF 抓包过滤器缩小范围，例如 host 192.0.2.10、tcp port 443 或 udp port 67。",
			"对实时抓包结果先归纳协议、端点和异常；分析已有 pcap/pcapng 文件时，先用 wireshark_get_packet_statistics / wireshark_io_stat / wireshark_conversation_stats 看全局，再对可疑会话用精确显示过滤器提取 20–50 个样本。",
			"抓包可能包含个人数据、会话标识或业务载荷，只按授权范围采集和分析；完成后停止抓包，并按用户要求恢复临时镜像配置。",
		},
	}
}

func (s *Service) findTShark() (string, error) {
	if override := strings.TrimSpace(os.Getenv("TIMDFT_TSHARK_PATH")); override != "" {
		if info, err := os.Stat(override); err == nil && !info.IsDir() {
			return override, nil
		}
		return "", fmt.Errorf("TIMDFT_TSHARK_PATH 不存在或不是文件: %s", override)
	}
	if s.lookPath != nil {
		if path, err := s.lookPath("tshark"); err == nil {
			return path, nil
		}
	}
	for _, path := range candidatePaths() {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}
	return "", fmt.Errorf("PATH 和常见安装目录中均未找到 tshark")
}

func candidatePaths() []string {
	switch runtime.GOOS {
	case "windows":
		var out []string
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
			if root := os.Getenv(env); root != "" {
				out = append(out, filepath.Join(root, "Wireshark", "tshark.exe"))
			}
		}
		return append(out, `C:\Program Files\Wireshark\tshark.exe`)
	case "darwin":
		return []string{"/Applications/Wireshark.app/Contents/MacOS/tshark", "/opt/homebrew/bin/tshark", "/usr/local/bin/tshark"}
	default:
		return []string{"/usr/bin/tshark", "/usr/local/bin/tshark"}
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func (s *Service) run(ctx context.Context, operation string, timeout time.Duration, args ...string) Result {
	path, err := s.findTShark()
	if err != nil {
		return missing(operation, err)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := s.runCommand(ctx, path, args...)
	return finishRun(ctx, operation, path, out, err)
}

// runLimited 与 run 相同，区别在于 limit 限制的是「匹配报文数」而不是 tshark
// -c 的读取报文数（O14）：-c 先只读 N 个报文、显示过滤器只在其中生效，带过滤
// 器时会漏掉后面的匹配帧；这里由 stream 在读到第 limit+1 个匹配报文时结束进程。
func (s *Service) runLimited(ctx context.Context, operation string, timeout time.Duration, limit int, mode packetStreamMode, args ...string) Result {
	path, err := s.findTShark()
	if err != nil {
		return missing(operation, err)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	stream := s.runStream
	if stream == nil {
		stream = runProcessLimited
	}
	out, err := stream(ctx, path, limit, mode, args...)
	return finishRun(ctx, operation, path, out, err)
}

func finishRun(ctx context.Context, operation, path string, out commandResult, err error) Result {
	r := Result{Status: "success", Operation: operation, TSharkPath: path, Output: strings.TrimSpace(out.stdout), Truncated: out.truncated}
	if err != nil {
		r.Status = "error"
		r.Message = strings.TrimSpace(out.stderr)
		if r.Message == "" {
			r.Message = err.Error()
		} else {
			r.Message += "\n" + err.Error()
		}
		if ctx.Err() == context.DeadlineExceeded {
			r.Message = "tshark 执行超时，已终止。请缩小过滤器、减少数据包或分段分析。\n" + r.Message
		}
		return r
	}
	if r.Output == "" {
		r.Message = "tshark 没有返回匹配数据；请检查过滤器、抓包时间点或文件内容。"
	}
	return r
}

func (s *Service) ListInterfaces(ctx context.Context) Result {
	r := s.run(ctx, "list_interfaces", 15*time.Second, "-D")
	if r.Status != "success" {
		return r
	}
	for _, line := range strings.Split(r.Output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		id := ""
		rest := line
		if dot := strings.Index(line, ". "); dot >= 0 {
			id = strings.TrimSpace(line[:dot])
			rest = strings.TrimSpace(line[dot+2:])
		}
		name, desc := rest, ""
		if open := strings.LastIndex(rest, " ["); open >= 0 && strings.HasSuffix(rest, "]") {
			name = strings.TrimSpace(rest[:open])
			desc = strings.TrimSuffix(rest[open+2:], "]")
		}
		r.Interfaces = append(r.Interfaces, Interface{ID: id, Name: name, Description: desc})
	}
	r.Message = "把接口列表交给用户选择；实时抓包前必须先确认镜像口/TAP 接线。"
	return r
}

func (s *Service) CaptureLive(ctx context.Context, iface string, duration int, filter string, maxPackets int) (Result, error) {
	iface = strings.TrimSpace(iface)
	if iface == "" {
		return Result{}, fmt.Errorf("interface 不能为空；请先调用 wireshark_list_interfaces 并让用户选择与镜像口/TAP 相连的接口")
	}
	if duration == 0 {
		duration = 10
	}
	if duration < 1 || duration > maxCaptureSecond {
		return Result{}, fmt.Errorf("duration 必须为 1–%d 秒；长故障请分段抓包", maxCaptureSecond)
	}
	limit, err := packetLimit(maxPackets, 100)
	if err != nil {
		return Result{}, err
	}
	args := []string{"-i", iface, "-a", "duration:" + strconv.Itoa(duration)}
	// 同时落盘 pcapng（与 -T json 解码输出并存），便于 wireshark_analyze_pcap
	// 直接复读同一份抓包（F23）。
	dir := filepath.Join(os.TempDir(), "timdft-captures")
	_ = os.MkdirAll(dir, 0o755)
	pcap := filepath.Join(dir, fmt.Sprintf("capture-%d.pcapng", time.Now().UnixMilli()))
	args = append(args, "-w", pcap, "-T", "json", "-c", strconv.Itoa(limit))
	// R1（v1.5.74 纠正）：本机装有 Wireshark GUI 时自动开一个实时抓包窗口——
	// 同网卡、同 duration/filter，界面能看到包在进入（未运行才启动，避免重复开窗；
	// 停止后窗口保留供回看，pcap 路径同时返回供 analyze 复读）。
	// 旧写法 "Wireshark -k -r <pcapng>" 在 Wireshark 4.4.7 直接 exit 1，窗口打不开。
	launchWiresharkGui(iface, duration, filter)
	if filter = strings.TrimSpace(filter); filter != "" {
		args = append(args, "-f", filter)
	}
	r := s.run(ctx, "capture_live", time.Duration(duration+8)*time.Second, args...)
	if r.Status == "success" {
		r.FilePath = pcap
		r.Message = "抓包已结束并保存到 " + pcap + "，可用 wireshark_analyze_pcap 复读该文件；如需再次抓包，先让用户继续复现故障。"
	}
	return r, nil
}

func validatePCAP(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("file_path 不能为空")
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("无法访问抓包文件: %w", err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("file_path 指向目录，不是 pcap/pcapng 文件")
	}
	return path, nil
}

// wiresharkGuiPath / wiresharkGuiIsActive / launchGuiProcess are variables so
// tests can stub the desktop side effects.
var (
	wiresharkGuiPath     = `C:\Program Files\Wireshark\Wireshark.exe`
	wiresharkGuiIsActive = wiresharkGuiRunning
	launchGuiProcess     = func(gui string, args []string) { _ = exec.Command(gui, args...).Start() }
)

// launchWiresharkGui opens Wireshark in live-capture mode on the same
// interface / duration / filter as the tshark capture, so the user sees the
// packets live in the Wireshark window. Only starts when the GUI is installed
// and not already running (so repeated captures don't open duplicate windows);
// the window stays open for review after the capture stops. Missing GUI simply
// means tshark-only output.
//
// 之前这里用 "Wireshark -k -r <pcapng>" 想“尾随读文件”，但实测该组合在
// Wireshark 4.4.7 直接退出（exit 1），窗口根本打不开；改为抓包模式。
func launchWiresharkGui(iface string, duration int, filter string) {
	if runtime.GOOS != "windows" {
		return
	}
	if _, err := os.Stat(wiresharkGuiPath); err != nil {
		return
	}
	if wiresharkGuiIsActive() {
		return
	}
	args := []string{"-k", "-i", iface, "-a", "duration:" + strconv.Itoa(duration)}
	if filter = strings.TrimSpace(filter); filter != "" {
		args = append(args, "-f", filter)
	}
	launchGuiProcess(wiresharkGuiPath, args)
}

// wiresharkGuiRunning reports whether a Wireshark.exe GUI process exists.
func wiresharkGuiRunning() bool {
	out, err := exec.Command("tasklist", "/FI", "IMAGENAME eq Wireshark.exe", "/NH").Output()
	return err == nil && strings.Contains(string(out), "Wireshark.exe")
}

func packetLimit(value, fallback int) (int, error) {
	if value == 0 {
		return fallback, nil
	}
	if value < 1 || value > maxPacketCount {
		return 0, fmt.Errorf("max_packets 必须为 1–%d；请用过滤器缩小范围而不是请求全量报文", maxPacketCount)
	}
	return value, nil
}

func (s *Service) AnalyzePCAP(ctx context.Context, path, filter string, maxPackets int) (Result, error) {
	path, err := validatePCAP(path)
	if err != nil {
		return Result{}, err
	}
	limit, err := packetLimit(maxPackets, 100)
	if err != nil {
		return Result{}, err
	}
	args := []string{"-r", path, "-T", "json"}
	if filter = strings.TrimSpace(filter); filter != "" {
		args = append(args, "-Y", filter)
	}
	return s.runLimited(ctx, "analyze_pcap", 50*time.Second, limit, streamJSON, args...), nil
}

func (s *Service) GetProtocols(ctx context.Context) Result {
	r := s.run(ctx, "get_protocols", 30*time.Second, "-G", "protocols")
	if r.Status != "success" {
		return r
	}
	for _, line := range strings.Split(r.Output, "\n") {
		fields := strings.Split(line, "\t")
		if name := strings.TrimSpace(fields[0]); name != "" {
			r.Protocols = append(r.Protocols, name)
		}
	}
	r.Output = "" // avoid returning the same large protocol list twice
	return r
}

func (s *Service) PacketStatistics(ctx context.Context, path, filter string) (Result, error) {
	path, err := validatePCAP(path)
	if err != nil {
		return Result{}, err
	}
	args := []string{"-r", path, "-q", "-z", "io,stat,1", "-z", "conv,ip", "-z", "endpoints,ip"}
	if filter = strings.TrimSpace(filter); filter != "" {
		args = append(args, "-Y", filter)
	}
	return s.run(ctx, "get_packet_statistics", 50*time.Second, args...), nil
}

func (s *Service) IOStat(ctx context.Context, path string, interval int, filter string) (Result, error) {
	path, err := validatePCAP(path)
	if err != nil {
		return Result{}, err
	}
	if interval == 0 {
		interval = 1
	}
	if interval < 1 || interval > 3600 {
		return Result{}, fmt.Errorf("interval 必须为 1–3600 秒")
	}
	args := []string{"-r", path, "-q", "-z", "io,stat," + strconv.Itoa(interval)}
	if filter = strings.TrimSpace(filter); filter != "" {
		args = append(args, "-Y", filter)
	}
	return s.run(ctx, "io_stat", 50*time.Second, args...), nil
}

func (s *Service) ConversationStats(ctx context.Context, path, kind, filter string) (Result, error) {
	path, err := validatePCAP(path)
	if err != nil {
		return Result{}, err
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = "ip"
	}
	switch kind {
	case "ip", "ipv6", "tcp", "udp", "eth", "wlan":
	default:
		return Result{}, fmt.Errorf("conv_type 仅支持 ip/ipv6/tcp/udp/eth/wlan")
	}
	args := []string{"-r", path, "-q", "-z", "conv," + kind}
	if filter = strings.TrimSpace(filter); filter != "" {
		args = append(args, "-Y", filter)
	}
	return s.run(ctx, "conversation_stats", 50*time.Second, args...), nil
}

func (s *Service) ExtractFields(ctx context.Context, path string, fields []string, filter string, maxPackets int) (Result, error) {
	path, err := validatePCAP(path)
	if err != nil {
		return Result{}, err
	}
	if len(fields) == 0 || len(fields) > 20 {
		return Result{}, fmt.Errorf("fields 必须包含 1–20 个 tshark 字段名")
	}
	for _, field := range fields {
		if !validFieldName(field) {
			return Result{}, fmt.Errorf("非法字段名 %q；示例: frame.time, ip.src, ip.dst, tcp.port", field)
		}
	}
	limit, err := packetLimit(maxPackets, 500)
	if err != nil {
		return Result{}, err
	}
	args := []string{"-r", path, "-T", "fields"}
	for _, field := range fields {
		args = append(args, "-e", field)
	}
	if filter = strings.TrimSpace(filter); filter != "" {
		args = append(args, "-Y", filter)
	}
	return s.runLimited(ctx, "extract_fields", 50*time.Second, limit, streamFields, args...), nil
}

func validFieldName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '.' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func (s *Service) AnalyzeProtocols(ctx context.Context, path, protocol string, maxPackets int) (Result, error) {
	path, err := validatePCAP(path)
	if err != nil {
		return Result{}, err
	}
	limit, err := packetLimit(maxPackets, 100)
	if err != nil {
		return Result{}, err
	}
	args := []string{"-r", path, "-T", "json"}
	if protocol = strings.ToLower(strings.TrimSpace(protocol)); protocol != "" {
		args = append(args, "-Y", protocol)
	}
	return s.runLimited(ctx, "analyze_protocols", 50*time.Second, limit, streamJSON, args...), nil
}

func (s *Service) AnalyzeErrors(ctx context.Context, path, kind string, maxPackets int) (Result, error) {
	path, err := validatePCAP(path)
	if err != nil {
		return Result{}, err
	}
	limit, err := packetLimit(maxPackets, 100)
	if err != nil {
		return Result{}, err
	}
	filters := map[string]string{
		"all":            "(_ws.malformed) or (tcp.analysis.flags) or (tcp.analysis.retransmission) or (tcp.analysis.duplicate_ack) or (tcp.analysis.lost_segment)",
		"malformed":      "_ws.malformed",
		"tcp":            "tcp.analysis.flags",
		"retransmission": "tcp.analysis.retransmission",
		"duplicate_ack":  "tcp.analysis.duplicate_ack",
		"lost_segment":   "tcp.analysis.lost_segment",
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = "all"
	}
	filter, ok := filters[kind]
	if !ok {
		return Result{}, fmt.Errorf("error_type 仅支持 all/malformed/tcp/retransmission/duplicate_ack/lost_segment")
	}
	return s.runLimited(ctx, "analyze_errors", 50*time.Second, limit, streamJSON, "-r", path, "-Y", filter, "-T", "json"), nil
}

// cappedBuffer discards excess output while continuing to drain the child
// process pipe, preventing a large capture from exhausting application memory.
type cappedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	remaining := b.limit - b.buf.Len()
	if remaining > 0 {
		if len(p) > remaining {
			b.buf.Write(p[:remaining])
		} else {
			b.buf.Write(p)
		}
	}
	if n > remaining {
		b.truncated = true
	}
	return n, nil
}

func runProcess(ctx context.Context, path string, args ...string) (commandResult, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	hideConsole(cmd)
	stdout := &cappedBuffer{limit: maxResultBytes}
	stderr := &cappedBuffer{limit: maxErrorBytes}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	return commandResult{stdout: stdout.buf.String(), stderr: stderr.buf.String(), truncated: stdout.truncated || stderr.truncated}, err
}
