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

3. 只读命令可视图自动重试（用户视图→system-view→return 再 system-view）；
   写命令（含 undo）刻意不自动重试，避免重复下发。
   网络设备单条查询不要用 uniterm_exec（无 shell 退出码会等到超时）：
   用 uniterm_send_key + uniterm_capture/uniterm_collect_output，成组命令用 timdft_script。
   Y/N 悬挂期间绝不发下一条业务命令；确认用脚本中单独一行 y。

4. 串口 / Telnet / SSH（未识别登录 shell）的厂商 CLI 会话已自动启用：
   提示符 + 静默窗口完成判定、More 自动翻页、首登自动备份、按日操作审计。
   采集配置不得依赖窗口宽度；timdft_config_diff 默认剔除版本横幅/时间戳并单独报告。

5. 排障与交付先查装维知识库：timdft_kb_search / kb_show / kb_query / kb_docs / kb_images。
   需要更细的厂商规范时，再用 timdft_skill_list / timdft_skill_read 读取
   serial-console-ops、netcfg-studio、survey-delivery-fault-kb。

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
// 五步法与回退原则直接取 serial-console-ops 的小节，其余为固定口径。
// 技能不可读时回退到内置兜底文本，保证外接智能体仍能拿到完整纪律指引。
func (s *Server) buildInstructions() string {
	var sb strings.Builder
	sb.WriteString(disciplineInstructionsHeader)
	dynamic := ""
	if s.env.SkillRead != nil {
		if md, err := s.env.SkillRead("serial-console-ops", "SKILL.md"); err == nil {
			five := extractSkillSection(md, "## 改配置五步法", "## 回退不等于复原")
			rollback := extractSkillSection(md, "## 回退不等于复原", "## 批量脚本")
			if five != "" && rollback != "" {
				dynamic = five + "\n\n" + rollback
			}
		}
	}
	if dynamic == "" {
		dynamic = disciplineInstructionsFallback
	}
	sb.WriteString(dynamic)
	sb.WriteString(disciplineInstructionsTail)
	// 生成规范层与知识库层同样按技能文件同源下发（生成配置与排障检索的默认口径）。
	sb.WriteString(s.buildGenerationSection())
	sb.WriteString(s.buildKnowledgeSection())
	sb.WriteString("\n\n以上生成规范与知识库检索策略由 TIMDFT 在 MCP initialize 时按当前技能文件自动下发，\n与内置 AI 的 netcfg-studio / survey-delivery-fault-kb 技能一致。")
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

func (s *Server) buildGenerationSection() string {
	if s.env.SkillRead != nil {
		if md, err := s.env.SkillRead("netcfg-studio", "SKILL.md"); err == nil {
			if sec := extractSkillSection(md, "## 工作流（每次生成必走四步）", "## 红线"); sec != "" {
				return "\n\n6. 生成配置规范（netcfg-studio，每次生成必走）：\n" + sec
			}
		}
	}
	return generationFallback
}

func (s *Server) buildKnowledgeSection() string {
	if s.env.SkillRead != nil {
		if md, err := s.env.SkillRead("survey-delivery-fault-kb", "SKILL.md"); err == nil {
			if sec := extractSkillSection(md, "## 检索策略", "## 数据边界"); sec != "" {
				return "\n\n7. 知识库检索策略（survey-delivery-fault-kb）：\n" + sec
			}
		}
	}
	return knowledgeFallback
}

func (s *Server) serverOptions() *sdkmcp.ServerOptions {
	return &sdkmcp.ServerOptions{Instructions: s.buildInstructions()}
}
