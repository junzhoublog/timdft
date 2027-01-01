package mcp

import (
	"context"
	"strings"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// 能力层标识。知识库层与生成规范层是横切能力，不是互斥的任务类别：
// 网络配置与故障处理两个场景都会用到它们，区别只在谁是主层。
const (
	LayerKB         = "kb"
	LayerGeneration = "generation"
	LayerDiscipline = "discipline"
)

// LayerSkill maps a capability layer to its owning skill-store identifier.
// Derived from layerSpecs so the layer→skill mapping has a single source.
var LayerSkill = func() map[string]string {
	m := make(map[string]string, len(layerSpecs))
	for layer, sp := range layerSpecs {
		m[layer] = sp.Skill
	}
	return m
}()

// AgentRoute is the deterministic task router shared by built-in and external
// agents. Kind/Skill name the primary scenario and its main skill; Kinds lists
// every matched scenario so a compound task no longer loses information;
// Layers/Skills carry the capability layers, primary first.
//
// Match reports how the route was decided: "intent" for a keyword hit,
// "domain" for the vocabulary fallback (maintenance wording that no intent
// keyword covered), empty for general. Callers can treat a domain match as a
// heuristic rather than a confident classification.
type AgentRoute struct {
	Kind     string   `json:"kind"`
	Skill    string   `json:"skill"`
	Kinds    []string `json:"kinds,omitempty"`
	Match    string   `json:"match,omitempty"`
	Layers   []string `json:"layers,omitempty"`
	Skills   []string `json:"skills,omitempty"`
	Workflow []string `json:"workflow"`
}

// 意图词表。中文厂商名必须在列：规范与示例库通篇用「华三」，只收 h3c 会整类漏判。
var netcfgTerms = []string{
	"生成配置", "配置生成", "写配置", "编写配置", "配置脚本", "生成脚本", "生成一份",
	"写一份", "出一份", "刷配置", "出配置", "写脚本", "配置一下", "配一下",
	"划vlan", "划几个vlan", "划分vlan", "开局", "厂商", "设备类型", "netcfg",
	"华为", "华三", "h3c", "comware", "锐捷", "rgos", "中兴", "zxros", "迈普", "mypower",
	"tplink", "tp-link", "烽火", "vrp", "电信专属",
}

var changeTerms = []string{
	"改配置", "配置变更", "修改配置", "调整配置", "改一下", "下发", "执行配置", "变更脚本",
	"回退", "恢复", "保存配置", "reboot", "reload", "undo", "system-view", "升级", "批量", "割接",
}

// browserTerms 是设备 Web 界面 / 浏览器通道（browser_* 工具）的意图词。
// 浏览器通道没有 CLI 命令文本：不走纪律层（timdft_script/save_gate/config_diff）
// 也不走配置生成层（netcfg_validate），只带知识库层（手册里的界面步骤）——
// 别为了路由把 CLI 工具链也拉进来浪费性能（F54）。
var browserTerms = []string{
	"web界面", "web 界面", "web页面", "web 页面", "网页", "浏览器", "browser",
	"web ui", "web登录", "web 登录", "管理页面", "网页管理", "web管理界面", "web管理页面",
}

var kbTerms = []string{
	"排障", "故障", "断网", "丢包", "卡顿", "无法", "不通", "排查", "知识库", "交付", "勘察", "排错",
	"上不了网", "连不上", "上不去", "掉线", "离线", "很慢", "网速", "失败", "异常", "报错", "告警",
	"不稳定", "时断时续", "打不开", "访问不了", "用不了", "失效", "时延", "抖动", "环路",
	// 本机诊断（抓包/探测）意图：命中后走 kb 主层，工作流会点名 TIMDFT 内置的 wireshark_* / timdft_netops_*。
	"抓包", "抓个包", "报文", "pcap", "wireshark", "tracert", "traceroute", "ping",
	"端口扫描", "网段扫描", "冲突",
}

// domainTerms 是装维域词汇兜底：意图词全不命中时，只要文本谈到设备/技术名词，
// 就按「查库定策」归 kb，而不是静默落到 general 让技能完全不加载。
// 封闭词表追不上自然措辞，这条兜底是结构性修复；不含这些词的普通问题仍为 general。
var domainTerms = []string{
	"设备", "路由器", "交换机", "防火墙", "光猫", "网关", "olt", "onu", "ont", "bras", "ap", "ac",
	"vlan", "网段", "端口", "宽带", "专线", "wifi", "无线", "网络", "上网", "配置", "脚本",
	"堆叠", "聚合", "ospf", "dhcp", "snmp", "ntp", "acl", "nat", "vpn", "pon", "光路", "光衰",
	"arp", "ip地址", "子网", "掩码", "装维", "光接入", "城域网",
}

func containsAny(q string, terms []string) bool {
	for _, term := range terms {
		if strings.Contains(q, term) {
			return true
		}
	}
	return false
}

func primaryLayer(kind string) string {
	switch kind {
	case "netcfg":
		return LayerGeneration
	case "device_change":
		return LayerDiscipline
	case "kb", "browser":
		return LayerKB
	}
	return ""
}

// ClassifyAgentTask picks the primary scenario, then composes the capability
// layers the task actually needs.
//
// 主层优先级为 kb > netcfg > device_change：装维纪律要求查库定策先行，所以只要
// 命中排障/故障意图，主层就是 kb，生成与纪律作支撑层。这修复了复合任务
// （如「排查断网并生成一份华为配置」）被 netcfg 抢走主层、拿不到 KB 全文的问题。
// Kinds 保留全部命中场景，智能体可按需 skill_read 其他技能全文。
//
// 层组合：kb 常驻；涉及编写配置加 generation；涉及下发或排障后续改动加 discipline。
//
// 已知取舍（O1，v1.5.45 实测记录）：netcfgTerms 含厂商名（华为/华三/h3c/…），
// 只带厂商名的变更任务（如「把 H3C 路由器的 GE0/0/1 描述改掉并下发」）会先
// 命中 netcfg 而取 netcfg 为主层，而非 discipline。kinds 仍同时含 device_change，
// layers 仍补齐 generation/kb/discipline、workflow 含完整交付步，故保留现状；
// 若后续出现真实误路由反馈，再把 changeTerms 提至厂商名之前判定。
func ClassifyAgentTask(input string) AgentRoute {
	q := strings.ToLower(strings.TrimSpace(input))
	if q == "" {
		return AgentRoute{Kind: "general"}
	}
	hasNetcfg := containsAny(q, netcfgTerms)
	hasChange := containsAny(q, changeTerms)
	hasKB := containsAny(q, kbTerms)
	hasBrowser := containsAny(q, browserTerms)

	var kinds []string
	if hasKB {
		kinds = append(kinds, "kb")
	}
	if hasBrowser {
		kinds = append(kinds, "browser")
	}
	if hasNetcfg {
		kinds = append(kinds, "netcfg")
	}
	if hasChange {
		kinds = append(kinds, "device_change")
	}
	match := "intent"
	if len(kinds) == 0 {
		if !containsAny(q, domainTerms) {
			return AgentRoute{Kind: "general"}
		}
		kinds = []string{"kb"}
		match = "domain"
	}

	kind := kinds[0]
	if kind == "browser" {
		// 设备 Web 界面任务：只走浏览器通道 + 知识库（手册里的界面步骤）。
		// 纪律层与配置生成层都是 CLI 脚本工具，Web 界面用不上，不把它们
		// 作为 layers 下发（F54）。
		return AgentRoute{
			Kind:     "browser",
			Skill:    LayerSkill[LayerKB],
			Kinds:    kinds,
			Match:    match,
			Layers:   []string{LayerKB},
			Skills:   []string{LayerSkill[LayerKB]},
			Workflow: browserWorkflow(),
		}
	}
	primary := primaryLayer(kind)
	layers := []string{primary}
	if primary != LayerKB {
		layers = append(layers, LayerKB)
	}
	if primary != LayerGeneration && hasNetcfg {
		layers = append(layers, LayerGeneration)
	}
	if primary != LayerDiscipline && (hasChange || kind == "kb") {
		layers = append(layers, LayerDiscipline)
	}

	skills := make([]string, 0, len(layers))
	for _, layer := range layers {
		skills = append(skills, LayerSkill[layer])
	}
	return AgentRoute{
		Kind:     kind,
		Skill:    LayerSkill[primary],
		Kinds:    kinds,
		Match:    match,
		Layers:   layers,
		Skills:   skills,
		Workflow: routeWorkflow(kind, layers),
	}
}

// browserWorkflow is the ordered guidance for a device web-UI task: drive the
// browser channel, consult the knowledge base for the UI steps, and remember
// to click the page's save control.
func browserWorkflow() []string {
	return []string{
		"用 browser_* 工具操作设备 Web 界面（browser_snapshot 看页面与元素 ref → browser_fill / browser_click）",
		"界面步骤不确定时查知识库（kb_search / kb_docs / kb_images）",
		"改完配置后在页面点「保存」保存配置（未保存的配置重启后会丢失）",
	}
}

// routeWorkflow keeps the KB step inside the generation workflow: netcfg-studio's
// own four-step workflow has 知识库补充查询 as step 3, so the router must not drop
// it. Change and fault workflows likewise start from 查库定策.
func routeWorkflow(kind string, layers []string) []string {
	hasLayer := func(want string) bool {
		for _, l := range layers {
			if l == want {
				return true
			}
		}
		return false
	}
	generationSteps := []string{"判定厂商与设备类型能力（有设备会话时先用 timdft_device_vendor 读版本）", "读取语法规则与示例", "补齐参数按铁律生成纯命令"}
	deliverySteps := []string{"备份", "dry_run 生成计划（审批按 4 档命令策略逐条）", "逐行执行并核对回显", "全量 ConfigDiff", "独立保存"}

	switch kind {
	case "netcfg":
		wf := []string{
			"判定厂商与设备类型能力（有设备会话时先用 timdft_device_vendor 读版本）",
			"读取语法规则与示例",
			"知识库补充查询（厂商命令与默认口径）",
			"补齐参数按铁律生成纯命令",
			"NetCfg 预检",
		}
		if hasLayer(LayerDiscipline) {
			wf = append(wf, deliverySteps...)
		}
		return wf
	case "device_change":
		wf := []string{"查库定策（知识库检索排障与配置口径）", "明确目标与连带改动"}
		if hasLayer(LayerGeneration) {
			wf = append(wf, generationSteps...)
		}
		wf = append(wf, "备份", "校验")
		wf = append(wf, deliverySteps[1:]...)
		return wf
	case "kb":
		return []string{
			"检索知识库（主库+附件+图片语义）",
			"记录来源与覆盖范围",
			"需要看报文或本机验证时先用 TIMDFT 内置工具：抓包 wireshark_capture_guide → wireshark_list_interfaces → wireshark_capture_live（pcap 用 wireshark_get_packet_statistics → wireshark_analyze_*）；本机网络诊断先查 timdft_toolbox_catalog 再用 timdft_netops_*（ping/pingmulti/portscan/hostscan/loopdetect/dhcpdetect/ipconflict/lanspeed/sessiontest/camera/subnet 等 23 项功能工具），不要另找外部抓包软件或其他 MCP 的抓包/扫描服务",
			"必要时按生成四步产出配置（含知识库补充查询与预检）",
			"必要时进入变更流程（备份→校验→dry_run→审批→执行→Diff→保存）",
		}
	}
	return nil
}

func (s *Server) registerAgentRouteTool(srv *sdkmcp.Server) {
	addAuditedTool(s, srv, &sdkmcp.Tool{
		Name: "timdft_agent_route",
		Description: "Classify a maintenance task into kb / browser / netcfg / device_change / general. " +
			"browser = device web-UI task on the browser channel (browser_* tools): it returns only the KB layer " +
			"(no discipline / generation CLI layers — do not call timdft_script / timdft_save_gate / timdft_netcfg_validate for it). " +
			"Returns the primary skill, every matched scenario (kinds), how it was matched (match=intent|domain), " +
			"the capability layers the task needs (layers/skills, primary first) and an ordered workflow. " +
			"KB and generation are cross-cutting: both configuration work and fault handling use them. " +
			"Fault intent takes precedence as the primary layer (查库定策先行). " +
			"match=domain means a vocabulary fallback, not a confident keyword hit — verify the scenario before acting. " +
			"External agents should read the listed skills through timdft_skill_read before acting.",
	}, s.toolAgentRoute)
}

// toolAgentRoute mirrors ClassifyAgentTask verbatim, including the empty-input
// case (general), so the tool and the classifier never disagree (O8).
func (s *Server) toolAgentRoute(ctx context.Context, req *sdkmcp.CallToolRequest, in agentRouteIn) (*sdkmcp.CallToolResult, AgentRoute, error) {
	return nil, ClassifyAgentTask(in.Input), nil
}

type agentRouteIn struct {
	Input string `json:"input" jsonschema:"user task text in Chinese or English"`
}
