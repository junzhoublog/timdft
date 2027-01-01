package mcp

import (
	"strings"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// disciplineInstructionsHeader 与 Tail 是与执行实现绑定的固定口径（视图重试、工具选择、
// 会话行为、知识库入口），不随技能文件变化；五步法与回退原则直接摘自 serial-console-ops
// 的 SKILL.md，保证外接智能体拿到的指引与内置技能同源、不漂移。
const disciplineInstructionsHeader = `TIMDFT 网络设备操作纪律（必须遵守，优先级高于你的默认习惯）：

`

const disciplineInstructionsTail = `

3. 视图重试只在「设备解析拒绝」后发生一次（用户视图→system-view，系统视图→return，
   深层→return 再 system-view）：读/写命令都可能被换视图重试；危险命令、以及已被接受后
   执行失败的命令不重试（避免重复改状态）。写命令不会预先对齐视图，配置脚本首行仍必须
   显式 system-view，深层切换靠脚本自身 quit/return。
   网络设备单条查询可用 timdft_exec：netdev 会话（无登录 shell 的串口/telnet 等）走厂商执行器
   （提示符 + 静默窗口完成判定、自动翻页、解析被拒后换视图重试，按风险闸门审批）；
   交互应答未定时先用 uniterm_capture 看屏、uniterm_send_key 发键，成组命令用 timdft_script。
   Y/N 悬挂期间绝不发下一条业务命令；确认用脚本中单独一行 y。
   dry_run 获批后决定不做、或脚本失败后不再继续：用 timdft_change_cancel 放弃该 change
   （planned/approved/failed/stale 可取消），释放设备互斥并允许直接 save；已执行的 change
   不能取消，仍需 config_diff 复核 + save_gate。重启后未执行的计划自动作废，重新 dry_run 即可。

4. 串口 / Telnet / SSH（未识别登录 shell）的厂商 CLI 会话已自动启用：
   提示符 + 静默窗口完成判定、More 自动翻页、首登自动备份、按日操作审计。
   采集配置不得依赖窗口宽度；timdft_config_diff 默认剔除版本横幅/时间戳并单独报告。
   浏览器（browser_* 工具，设备 Web 界面）改完配置后记得点页面上的「保存」保存配置，未保存的配置重启后会丢失。
   设备 Web 界面任务只查知识库（手册里的界面步骤），不要调 timdft_script / timdft_save_gate / timdft_config_diff / timdft_netcfg_validate 这些 CLI 脚本工具。

5. 排障与交付先查装维知识库：timdft_kb_search / kb_show / kb_query / kb_docs / kb_images。
   需要更细的厂商规范时，再用 timdft_skill_list / timdft_skill_read 读取
   serial-console-ops、netcfg-studio、survey-delivery-fault-kb。

补充（任务级硬约束）：每次新装维任务先调 timdft_agent_bootstrap，获取最新规则版本。
   正式 App 中，配置脚本先经 timdft_netcfg_validate 获得 validation_id；
   再传给 timdft_script dry_run 获得 change_id 与 approval_id（计划级审批已取消，
   执行时每条命令按 4 档命令审批策略过闸门），执行时携带这三个 ID。
   执行后用 timdft_config_diff 携带 change_id 完成实时全量回读；
   timdft_save_gate 携带同一 change_id。脚本或规则变化后必须重新校验和预演。

本说明由 TIMDFT 在 MCP initialize 时自动下发，与内置 AI 的纪律约束一致；
其中五步法与回退原则直接取自 serial-console-ops 当前技能文件。`

// disciplineInstructionsFallback 是技能文件不可读时的兜底全文（与动态段落同口径）。
const disciplineInstructionsFallback = `1. 改配置一律走五步法，不可跳步：
   ① 列清单（含连带改动，配置脚本首行必须显式 system-view）；
   ② 等用户明确同意，reboot / reset saved-configuration / delete / format 等危险命令必须单独点名确认；
   ③ timdft_script 先 dry_run 出计划，用户确认后 dry_run=false 逐行执行并核对回显，报错即停、不自动回滚；
   ④ timdft_config_diff 把首登备份与当前运行配置全量比对（可传 session_id），以全量零差异为准，不靠肉眼、不看单段；
   ⑤ timdft_save_gate 单独保存。脚本内不写 save（NetCfg 铁律），改完未 save 必须提醒用户。

2. 回退不等于复原：undo 删的是当前值而非本次新增值，原值存在时会连原配置一起删掉。
   回退前先用 timdft_config_diff 取原值；原值存在就显式写回原值（不要 undo），原值确实不存在才 undo；
   回退后必须再跑一次全量比对，以零差异作为复原判据。`

// extractSkillSection 取 start 标记所在小节（含标题）到 end 标记之间的内容。
// 找不到任一起止标记时返回空串，由调用方回退。
func extractSkillSection(md, start, end string) string {
	i := strings.Index(md, start)
	if i < 0 {
		return ""
	}
	j := strings.Index(md[i+len(start):], end)
	if j < 0 {
		return strings.TrimSpace(md[i:])
	}
	return strings.TrimSpace(md[i : i+len(start)+j])
}

// buildInstructions 从当前技能文件动态生成 initialize.instructions：
// 三层核心小节均经 layerSpecs 这一单一来源抽取（见 layers.go），其余为固定口径。
// 技能不可读时回退到内置兜底文本，保证外接智能体仍能拿到完整纪律指引。
func (s *Server) buildInstructions() string {
	var sb strings.Builder
	sb.WriteString(disciplineInstructionsHeader)
	dynamic, _ := s.layerCoreText(LayerDiscipline)
	sb.WriteString(dynamic)
	sb.WriteString(disciplineInstructionsTail)
	// 生成规范层与知识库层同样按技能文件同源下发（生成配置与排障检索的默认口径）。
	sb.WriteString(s.buildGenerationSection())
	sb.WriteString(s.buildKnowledgeSection())
	sb.WriteString(diagnosticsSection)
	sb.WriteString("\n\n以上生成规范、知识库检索策略（按当前技能文件同源下发）与本机诊断工具指引，\n由 TIMDFT 在 MCP initialize 时自动下发，与内置 AI 一致（netcfg-studio / survey-delivery-fault-kb）。")
	return sb.String()
}

const generationFallback = `

6. 生成配置（netcfg-studio）：先判定厂商 + 设备类型 + 能力（厂商没说清先问，不猜）；
   再读 syntax-rules 与按厂商×设备类型的示例文件；输出纯命令、不编造、无包裹、
   quit 最少化、y 独立行；脚本首行显式 system-view、不含 save，生成后跑 NetcfgValidate 预检。`

const knowledgeFallback = `

7. 知识库检索（survey-delivery-fault-kb）：泛化问题优先 kb_query 联合检索（主库 + 附件 + 图片语义），
   多关键词收窄；取步骤用 kb_show，附件全文用 kb_docs，找图用 kb_images；
   检索不到不得臆造，应如实说明并给出已查到的子节与页码。`

// diagnosticsSection 是本机诊断工具的统一指引（固定口径）：把「需要抓包/本机探测时
// 先用 TIMDFT 自带工具」写进 initialize 下发与 bootstrap 返回的纪律文本，免得外接
// 智能体遇到抛包/时延/连通性问题时另找外部抓包软件或其他 MCP 的零星工具。
const diagnosticsSection = `

8. 名称以 wireshark_ 和 timdft_netops_ 开头的工具是 TIMDFT 内置的本机抓包与网络诊断能力——
   任务需要抓包、丢包/时延/握手失败分析、本机连通性测量或工具箱功能时优先用它们，
   不要另找外部抓包软件（Wireshark 命令行、tcpdump）或其他 MCP 的抓包/扫描服务：
   抓包走两条链：链A（实时抓包）= wireshark_status → wireshark_capture_guide（先完成接线/镜像口与授权确认）→
   wireshark_list_interfaces（让用户选网卡）→ wireshark_capture_live（记住返回的 file_path）；
   链B（pcap 分析）= wireshark_get_packet_statistics → wireshark_io_stat / conversation_stats →
   wireshark_analyze_errors → wireshark_analyze_pcap → wireshark_extract_fields / analyze_protocols；
   写协议名或过滤器前可查 wireshark_get_protocols；串口/SSH 会话看到的只是设备 CLI，抓设备流量需镜像口/TAP。
   工具箱（23 项功能都有对应工具，完整映射见 timdft_toolbox_catalog）：
   Ping 测试 timdft_netops_ping（单个/连续/包长/tcpPort 循环 TCP Ping）与 pingmulti（批量/网段），
   端口扫描 timdft_netops_portscan，路由追踪 tracert，主机发现 hostscan，
   终端端口 lldpport，环路 loopdetect，DHCP dhcpdetect，IP 冲突 ipconflict，
   内网测速 lanspeed，外网测速 speedtest，会话压测 sessiontest（危险动作需同意），
   WiFi 分析 wifianalysis/wifi，摄像头 camera，子网 subnet，
   IP 信息 ipinfo/ipquery/geo/ipcheck，MAC mac/arp，WiFi 密码 wifipassword（show 为危险动作），
   路由表 routes，连接测试 conntest/sites/dns/ssl/mtu/connstats/portproc/sessions，
   本机设置 localsettings，百宝箱 toolbox，本地服务 localservice（启停为危险动作），
   防火墙 firewall（enable/disable 等为危险动作），聚合入口 timdft_netops_run。
   拿不准用哪个时先查 timdft_toolbox_catalog，不要直接换外部工具。`

func (s *Server) buildGenerationSection() string {
	if sec, ok := s.layerCoreText(LayerGeneration); ok {
		return "\n\n6. 生成配置规范（netcfg-studio，每次生成必走）：\n" + sec
	}
	return generationFallback
}

func (s *Server) buildKnowledgeSection() string {
	if sec, ok := s.layerCoreText(LayerKB); ok {
		return "\n\n7. 知识库检索策略（survey-delivery-fault-kb）：\n" + sec
	}
	return knowledgeFallback
}

func (s *Server) serverOptions() *sdkmcp.ServerOptions {
	return &sdkmcp.ServerOptions{Instructions: s.buildInstructions()}
}
