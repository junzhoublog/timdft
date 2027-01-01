package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// 写类工具的规则回执闸门。
//
// 内置 AI 的前端是我们自己的代码，每轮自动把共享规则注入系统提示词
// （frontend/src/services/agent.ts），不需要闸门。外接智能体不同：MCP 服务端
// 无法写客户端的系统提示词，initialize.instructions 只是建议，客户端可以忽略。
// 服务端唯一能强制的位置是工具边界，所以这里把 change.go 已有的 rulesVersion
// 绑定模式扩展到全部写类工具：客户端必须先调 timdft_agent_bootstrap 取得当前
// 版本回执，否则写操作被拒绝。
//
// 拒绝时把当前规则全文一次性附在同一条响应里（instructions 已含装维知识库层、
// 生成规范层、纪律执行层的核心小节），使「强制」与「注入」一次完成：正常流程
// 零上下文膨胀，只有违规时才付出 token 成本。只读与检索类工具不设卡，避免误伤
// 正常查询。

// rulesReceipt is one client's acknowledgement of a specific rules version.
type rulesReceipt struct {
	version string
	at      time.Time
}

var errRulesReceiptMissing = errors.New("rules receipt missing or stale; call timdft_agent_bootstrap first")

// tokenClient returns the raw token name injected by authMiddleware. It is
// empty for the in-process built-in AI session and the standalone stdio helper,
// which are not gated because they already receive the rules every turn.
// clientLabel is deliberately NOT used here: it falls back to clientInfo.Name
// and would make the built-in session look like an external client.
func tokenClient(ctx context.Context) string {
	name, _ := ctx.Value(tokenNameContextKey{}).(string)
	return name
}

// noteRulesReceipt records that a client fetched the given rules version.
func (s *Server) noteRulesReceipt(ctx context.Context, version string) {
	client := tokenClient(ctx)
	if client == "" || version == "" {
		return
	}
	s.rulesMu.Lock()
	defer s.rulesMu.Unlock()
	if s.receipts == nil {
		s.receipts = make(map[string]rulesReceipt)
	}
	s.receipts[client] = rulesReceipt{version: version, at: time.Now()}
}

func (s *Server) hasRulesReceipt(client, version string) bool {
	s.rulesMu.Lock()
	defer s.rulesMu.Unlock()
	r, ok := s.receipts[client]
	return ok && r.version == version
}

// requiresRulesReceipt lists the tools that change device, file or app state.
// Read-only inspection, KB retrieval, skill reading, NetCfg validation and the
// bootstrap/route tools are never gated. Unknown future tools default to
// ungated so adding a read tool cannot break clients by accident.
func requiresRulesReceipt(tool string) bool {
	switch tool {
	case "connect",
		"timdft_exec", "exec_command", "uniterm_send_key",
		"uniterm_interrupt", "interrupt_command",
		"upload_file", "download_file",
		"timdft_script", "timdft_backup", "timdft_save_gate",
		// 网络工具箱写/危险动作（压测、服务启停、本机设置、WiFi 密码、控制台、防火墙、全端口扫描）
		"timdft_netops_run", "timdft_netops_sessiontest", "timdft_netops_localservice",
		"timdft_netops_localsettings", "timdft_netops_wifipassword", "timdft_netops_toolbox",
		"timdft_netops_firewall", "timdft_netops_portscan":
		return true
	}
	switch {
	case strings.HasPrefix(tool, "timdft_topology"), strings.HasPrefix(tool, "timdft_drawio"):
		return true
	case strings.HasPrefix(tool, "browser_"):
		return tool != "browser_open" && tool != "browser_snapshot" && tool != "browser_screenshot"
	case strings.HasPrefix(tool, "playwright_"):
		return bridgeRisk(strings.TrimPrefix(tool, "playwright_"), nil) != RiskRead
	case strings.HasPrefix(tool, "wireshark_"):
		return bridgeRisk(strings.TrimPrefix(tool, "wireshark_"), nil) != RiskRead
	}
	return false
}

// enforceRulesReceipt blocks a write call whose client holds no current receipt.
// The block is returned as a tool-level error result (IsError) rather than a
// transport error, so the model receives an actionable next step.
func (s *Server) enforceRulesReceipt(ctx context.Context, req *mcp.CallToolRequest, tool string) (*mcp.CallToolResult, bool) {
	if !requiresRulesReceipt(tool) {
		return nil, false
	}
	client := tokenClient(ctx)
	if client == "" {
		// Built-in AI / stdio helper: rules are injected every turn already.
		return nil, false
	}
	current := s.currentRulesVersion()
	if s.hasRulesReceipt(client, current) {
		return nil, false
	}
	// Short, actionable refusal. The full rules are deliberately NOT repeated
	// here: the client must call timdft_agent_bootstrap to obtain the receipt
	// anyway, and that response already carries the complete shared rules.
	// Attaching them here too would deliver the same text twice in one round
	// trip.
	text := "写操作被拒绝：未持有当前规则版本回执，本次调用没有执行任何命令。\n" +
		"工具 " + tool + " 属于写/变更类。下一步：调用 timdft_agent_bootstrap（无参数），" +
		"其响应含完整共享规则（装维知识库层、生成规范层、纪律执行层核心小节）与 rulesVersion=" + current + "；" +
		"取得回执后重试本次调用。需要更细的厂商规范时再用 timdft_skill_read 读取对应技能。"
	res := &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: text}},
	}
	s.audit(ctx, req, tool, "", "", nil, errRulesReceiptMissing)
	return res, true
}

// ── 只读工具的分层口径尾注 ────────────────────────────────────────────
//
// 知识库层与生成规范层没有硬闸门（检索和预检本身不改状态），改为在结果尾部
// 附一小段对应层口径，反复曝光而不膨胀上下文。纪律执行层已由变更状态机硬强制，
// 不需要尾注。

const kbLayerReminder = "[知识库层口径] 泛化问题优先 timdft_kb_query 联合检索（主库+附件+图片语义；单关键词最准，多词为 OR 匹配，要收窄用 timdft_kb_search 多词 AND）；取步骤用 kb_show，附件全文用 kb_docs，找图用 kb_images。检索不到不得臆造，应如实说明并给出已查到的子节与页码。细则见 survey-delivery-fault-kb。"

const netcfgLayerReminder = "[生成规范层口径] 先判定厂商+设备类型+能力（没说清先问，不猜），再读 syntax-rules 与厂商×设备类型示例；输出纯命令、无包裹、quit 最少化、y 独立行、脚本首行显式 system-view、不含 save。预检通过后仍须 dry_run 经用户确认取得 change_id/approval_id 才能执行。细则见 netcfg-studio。"

func layerReminder(tool string) string {
	switch {
	case strings.HasPrefix(tool, "timdft_kb_"):
		return kbLayerReminder
	case tool == "timdft_netcfg_validate":
		return netcfgLayerReminder
	}
	return ""
}

// appendLayerReminder adds the reminder as a trailing text block while keeping
// the typed structured output intact: the SDK fills StructuredContent from Out
// and only auto-fills Content when we leave it empty.
func appendLayerReminder(res *mcp.CallToolResult, out any, note string) *mcp.CallToolResult {
	if res == nil {
		res = &mcp.CallToolResult{}
	}
	if len(res.Content) == 0 {
		if buf, err := json.Marshal(out); err == nil {
			res.Content = []mcp.Content{&mcp.TextContent{Text: string(buf)}}
		}
	}
	res.Content = append(res.Content, &mcp.TextContent{Text: note})
	return res
}
