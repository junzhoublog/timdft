import { chat, AVAILABLE_TOOLS, ChatCancelledError, ChatTimeoutError, captureChatConfiguration } from './llm'
import { prepareAgentContext } from './contextCompaction'
import { executeCommand, startCommand, captureTerminal, collectOutput, sendTerminalKey, interruptJob } from './terminalAgent'
import type { ExecuteResult } from './terminalAgent'
import {
  assessLocalRisk,
  commandEchoesObservedOutput,
  noteObservedOutput,
  resetObservedOutput,
} from './localRisk'
import { useAIStore } from '../stores/aiStore'
import { useSettingsStore } from '../stores/settingsStore'
import { useTabStore } from '../stores/tabStore'
import { usePanelStore } from '../stores/panelStore'
import { useSessionStore } from '../stores/sessionStore'
import { useSkillStore } from '../stores/skillStore'
import { loadRemoteMCPTools, toAgentToolEntry, callRemoteMCPTool, isRemoteMCPTool } from './mcpTools'
import { GetSkillFile, ListSkillFiles, GetDependencyStatus, GetAgentBootstrap, GetAgentSkillContext } from '../../bindings/github.com/junzhoublog/timdft/app'
import type { AIAttachment, AIMessage } from '../types/ai'
import { Events } from '@wailsio/runtime'
import {
  InputValidationError,
  validateRequiredString,
  validateObject,
} from '../utils/runtimeTypeCheck'

// Global token listener management: only one runAgent instance should receive
// ai:token events at a time. Registering a new listener automatically cancels
// the previous one, preventing duplicate streaming into multiple assistant
// messages when a stop/continue sequence races. F-315: each register call
// bumps a generation counter; the returned cleanup only clears module state
// when its generation still matches, so an early-return path that gets
// superseded by a re-entry (approveTool → runAgent; rejectTool / answer /
// dismissQuestion setTimeout→runAgent) can't accidentally clobber a newer
// pair by running its stale cleanup.
let activeTokenUnsubscribe: (() => void) | null = null
let activeAssistantMsg: AIMessage | null = null
let activeGeneration = 0

function registerTokenListener(callback: (data: any) => void): () => void {
  activeTokenUnsubscribe?.()
  activeTokenUnsubscribe =Events.On('ai:token', (ev) => callback(ev.data))
  activeGeneration++
  const myGeneration = activeGeneration
  return () => {
    if (myGeneration !== activeGeneration) return
    activeTokenUnsubscribe?.()
    activeTokenUnsubscribe = null
    activeAssistantMsg = null
  }
}

function setActiveAssistantMsg(msg: AIMessage | null) {
  activeAssistantMsg = msg
}

function getActivePanel() {
  const tabStore = useTabStore()
  const panelStore = usePanelStore()

  // Check for AI-locked panel first
  const lockedPanelId = tabStore.getAILockedPanel()
  if (lockedPanelId) {
    return panelStore.getPanel(lockedPanelId)
  }

  // Fall back to active panel based on tab type
  const activeTab = tabStore.activeTab
  if (!activeTab) return undefined

  if (activeTab.type === 'terminal' || activeTab.type === 'settings') {
    return panelStore.getPanel(activeTab.panelId)
  }

  if (activeTab.type === 'workspace' && activeTab.activePanelId) {
    return panelStore.getPanel(activeTab.activePanelId)
  }

  return undefined
}

function hasActiveSession(): boolean {
  const panel = getActivePanel()
  return !!panel?.sessionId
}

type RiskLevel = 'read' | 'write' | 'dangerous'

export const VALID_RISK: readonly RiskLevel[] = ['read', 'write', 'dangerous']

// 风险等级排序：read < write < dangerous，用于取 max(modelRisk, localRisk)。
const RISK_RANK: Record<RiskLevel, number> = { read: 0, write: 1, dangerous: 2 }

// 明确只读形态：命中这些动词且不含重定向/管道/命令替换时，命令本身只读。
// 用于纠正模型把 kb.py search / Get-ChildItem 等只读命令标成 write/dangerous
// 导致的逐条误审批（R2：只读绝不标高危）。不在名单内的命令不受影响，
// rm -rf / reload / save 等仍按 modelRisk 与 localRisk 取 max 处理。
const READ_ONLY_VERBS = new Set([
  'display', 'show', 'cat', 'ls', 'dir', 'pwd', 'cd', 'cls', 'clear',
  'whoami', 'hostname', 'systeminfo', 'ver', 'date', 'time', 'help',
  'ping', 'tracert', 'pathping', 'nslookup', 'ipconfig', 'arp', 'route',
  'netstat', 'netsh', 'get-childitem', 'get-netadapter', 'get-netipaddress',
  'get-dnsclientserveraddress', 'get-netroute', 'get-netneighbor', 'get-service',
  'get-process', 'get-netconnectionprofile', 'get-winevent', 'get-computerinfo',
  'type', 'findstr', 'fc', 'echo',
])

function isDefinitivelyReadOnly(command: string): boolean {
  const t = command.trim().toLowerCase()
  if (!t) return false
  // 任何重定向、管道、命令替换、多命令串联都可能是写，不享受只读豁免。
  if (/[>`$|;&]/.test(t)) return false
  const head = t.split(/\s+/)[0]
  if (READ_ONLY_VERBS.has(head)) return true
  // kb.py / validate 之外的检索型脚本：python kb.py search|show|query|docs|images|toc|list|stats。
  if (/^(?:python|python3|py)\s+\S*kb\.py\s+(search|show|query|docs|images|toc|list|stats|attachments|links)\b/.test(t)) return true
  return false
}

/**
 * 计算工具调用的风险等级。
 *
 * 纵深防御：同时考虑模型自声明的 `input.risk`（不可信——prompt injection
 * 可将其篡改为 "read" 以绕过确认）和本地模式匹配 assessLocalRisk（独立于
 * 模型声明），取两者中更严格的一方。这样即使模型把 `rm -rf ~` 声明为
 * risk:"read"，localRisk 仍会返回 "dangerous"，最终按 dangerous 处理。
 *
 * 非 execute_command / start_command 工具一律 dangerous（default-closed）。
 */
export function getRisk(tu: { name: string; input: Record<string, unknown> }): RiskLevel {
  if (tu.name !== 'execute_command' && tu.name !== 'start_command') return 'dangerous'

  const command = typeof tu.input.command === 'string' ? tu.input.command : ''
  // 明确只读形态直接归 read（R2），先于模型声明与本地模式匹配，避免模型
  // 把只读检索/查看命令误标为 write/dangerous 而反复触发确认。
  if (isDefinitivelyReadOnly(command)) return 'read'

  // 模型声明的风险（不可信）
  const declared = tu.input.risk
  const modelRisk: RiskLevel =
    declared === 'read' || declared === 'write' || declared === 'dangerous'
      ? declared
      : 'dangerous' // default-closed: unknown / missing / wrong-typed → dangerous

  // 本地模式匹配风险（独立于模型声明，纯静态分析）
  const localRisk = assessLocalRisk(command) as RiskLevel

  // 取两者最高：任一来源判定为 dangerous 则 dangerous，任一判定为 write 则至少 write
  return RISK_RANK[localRisk] > RISK_RANK[modelRisk] ? localRisk : modelRisk
}

// `echoed` means the command was observed in untrusted tool output (terminal,
// skill file, MCP result). Such a command always requires confirmation,
// including bypass mode; getRisk() itself is untouched.
function shouldConfirm(risk: RiskLevel, echoed = false): boolean {
  const store = useAIStore()
  switch (store.mode) {
    case 'confirm_all': return true
    case 'confirm_write': return echoed || risk !== 'read'
    case 'confirm_dangerous': return echoed || risk === 'dangerous'
    case 'bypass': return echoed
    default: return echoed || risk !== 'read'
  }
}

// ---- Tool input validators (FE-P0-3) ----
// Hand-rolled shape checks for the 7 most-used tools. The LLM is untrusted;
// `tu.input.command as string` would yield "[object Object]" for `command: {}`.
// On any failure we throw InputValidationError so the dispatch site can
// surface the error back to the model and continue the agent loop.

function positiveMilliseconds(value: unknown, fallback: number): number {
  return typeof value === 'number' && Number.isFinite(value) && value > 0 ? value : fallback
}

function nonNegativeLines(value: unknown, fallback: number, name: string): number {
  if (value === undefined || value === null) return fallback
  if (typeof value !== 'number' || !Number.isSafeInteger(value) || value < 0) {
    throw new InputValidationError(`${name} must be a non-negative integer`)
  }
  return value
}

interface ExecuteCommandInput {
  command: string
  timeout_ms: number
  head_lines: number
  tail_lines: number
  panel?: string
}

function validateExecuteCommandInput(raw: unknown): ExecuteCommandInput {
  const obj = validateObject(raw, 'execute_command input')
  return {
    command: validateRequiredString(obj.command, 'command'),
    timeout_ms: positiveMilliseconds(obj.timeout_ms, 60000),
    head_lines: nonNegativeLines(obj.head_lines, 50, 'head_lines'),
    tail_lines: nonNegativeLines(obj.tail_lines, 300, 'tail_lines'),
    panel: typeof obj.panel === 'string' ? obj.panel : undefined,
  }
}

interface StartCommandInput {
  command: string
  panel?: string
}

function validateStartCommandInput(raw: unknown): StartCommandInput {
  const obj = validateObject(raw, 'start_command input')
  return {
    command: validateRequiredString(obj.command, 'command'),
    panel: typeof obj.panel === 'string' ? obj.panel : undefined,
  }
}

interface SendTerminalKeyInput {
  input?: string
  control?: 'ctrl_c' | 'ctrl_d' | 'enter'
  send_enter: boolean
  panel?: string
}

function validateSendTerminalKeyInput(raw: unknown): SendTerminalKeyInput {
  const obj = validateObject(raw, 'send_terminal_key input')
  const control = obj.control
  let validatedControl: 'ctrl_c' | 'ctrl_d' | 'enter' | undefined
  if (control === undefined) {
    validatedControl = undefined
  } else if (control === 'ctrl_c' || control === 'ctrl_d' || control === 'enter') {
    validatedControl = control
  } else {
    throw new InputValidationError(`control must be one of ctrl_c, ctrl_d, enter`)
  }
  return {
    input: typeof obj.input === 'string' ? obj.input : undefined,
    control: validatedControl,
    send_enter: typeof obj.send_enter === 'boolean' ? obj.send_enter : true,
    panel: typeof obj.panel === 'string' ? obj.panel : undefined,
  }
}

interface AskUserInput {
  question: string
  header?: string
  options: Array<{ label: string; description: string }>
  multiSelect: boolean
}

function validateAskUserInput(raw: unknown): AskUserInput {
  const obj = validateObject(raw, 'ask_user input')
  const rawOptions = obj.options
  const options: Array<{ label: string; description: string }> = []
  if (Array.isArray(rawOptions)) {
    for (const item of rawOptions) {
      if (item && typeof item === 'object' && !Array.isArray(item)) {
        const o = item as Record<string, unknown>
        const label = typeof o.label === 'string' ? o.label : ''
        const description = typeof o.description === 'string' ? o.description : ''
        if (label) options.push({ label, description })
      }
    }
  }
  return {
    question: validateRequiredString(obj.question, 'question'),
    header: typeof obj.header === 'string' ? obj.header : undefined,
    options,
    multiSelect: typeof obj.multiSelect === 'boolean' ? obj.multiSelect : false,
  }
}

interface SaveSkillInput {
  name: string
  description: string
  body: string
}

function validateSaveSkillInput(raw: unknown): SaveSkillInput {
  const obj = validateObject(raw, 'save_skill input')
  return {
    name: validateRequiredString(obj.name, 'name'),
    description: validateRequiredString(obj.description, 'description'),
    body: validateRequiredString(obj.body, 'body'),
  }
}

interface UseSkillInput {
  name: string
}

function validateUseSkillInput(raw: unknown): UseSkillInput {
  const obj = validateObject(raw, 'use_skill input')
  return { name: validateRequiredString(obj.name, 'name') }
}

interface ReadSkillFileInput {
  name: string
  path: string
}

function validateReadSkillFileInput(raw: unknown): ReadSkillFileInput {
  const obj = validateObject(raw, 'read_skill_file input')
  return {
    name: validateRequiredString(obj.name, 'name'),
    path: validateRequiredString(obj.path, 'path'),
  }
}

// F-312: cap the bytes stored in a tool message so a single tool call can't
// blow up the conversation computed. The model can still see the beginning
// and end of long output; the in-between is dropped with a clear marker.
// 32 KB total, 8 KB head, 16 KB tail — biased to the tail because error
// messages and final state almost always live at the bottom of terminal output.
const TOOL_RESULT_MAX_BYTES = 32 * 1024
const TOOL_RESULT_HEAD_BYTES = 8 * 1024
const TOOL_RESULT_TAIL_BYTES = 16 * 1024

function capToolResult(text: string): string {
  if (text.length <= TOOL_RESULT_MAX_BYTES) return text
  const head = text.slice(0, TOOL_RESULT_HEAD_BYTES)
  const tail = text.slice(text.length - TOOL_RESULT_TAIL_BYTES)
  const omitted = text.length - TOOL_RESULT_HEAD_BYTES - TOOL_RESULT_TAIL_BYTES
  return `${head}\n\n─────── [已截断: 工具结果共 ${text.length} 字节, 已省略 ${omitted} 字节] ────────\n调整工具参数（如 head_lines / tail_lines）或分段调用以查看被截断部分。\n\n${tail}`
}

function formatExecuteResult(result: ExecuteResult): string {
  if (result.completed ?? (!result.cancelled && !result.timedOut && result.exitCode >= 0)) {
    return `${result.output}\n\n[COMMAND COMPLETED]`
  }
  if (!result.timedOut) return `${result.output}\n\n[COMMAND COMPLETION UNCONFIRMED]`
  // Put the timeout guidance right after the status line so the AI sees the
  // verdict before reading the follow-up advice.
  return `${result.output}\n\n[COMMAND TIMED OUT]\n\n`
    + `⚠️ The command did not finish within the timeout and may still be running.\n`
    + `Do not resend the same command.\n`
    + `• If the output shows progress (percentages, scrolling filenames, etc.) → use collect_output to keep waiting\n`
    + `• If the output shows a password/confirmation prompt → use send_terminal_key to respond\n`
    + `• If the command is stuck and unresponsive → use interrupt_command to cancel`
}

// A start rejected because the previous execution still owns the session must
// tell the model how to proceed, not just that it failed — otherwise the model
// can only guess between retrying (futile while busy) and giving up.
function busyOrError(prefix: string, e: any): string {
  const message = String(e?.message ?? e)
  if (message.includes('session is busy')) {
    return '[COMMAND NOT STARTED: session is busy with a previous execution]\n\n'
      + `⚠️ An earlier command may still be running in the terminal.\n`
      + `Do not resend this command yet.\n`
      + `• If the previous command is still producing output → use collect_output to keep waiting for it\n`
      + `• If it is stuck → use interrupt_command to cancel it, then retry`
  }
  return `[${prefix}: ${message}]`
}

function getShellName(path?: string): string {
  if (!path) return 'Unknown'
  const lower = path.toLowerCase()
  if (lower.includes('pwsh')) return 'PowerShell'
  if (lower.includes('powershell')) return 'Windows PowerShell'
  if (lower.includes('bash')) return 'Bash'
  if (lower.includes('zsh')) return 'Zsh'
  if (lower.includes('fish')) return 'Fish'
  if (lower.includes('cmd')) return 'CMD'
  if (lower.includes('sh')) return 'Sh'
  return path.split(/[\\/]/).pop() || 'Unknown'
}

/**
 * Shell-specific suffix: appended to system rules dynamically (NOT cached).
 * Lightweight enough that it doesn't significantly impact cache efficiency.
 */
function getShellGuidance(shellPath?: string, isWindowsShell?: boolean, isWindowsOpenSSH?: boolean): string {
  if (isWindowsOpenSSH) {
    return '\n\nThe active terminal is a Windows OpenSSH remote. Its shell could be CMD or PowerShell — determine which first (e.g. run `echo %COMSPEC%` / `ver` for CMD, or `$PSVersionTable` for PowerShell), then use the matching syntax: CMD (dir, type, cd, wmic) or PowerShell (Get-ChildItem, Get-Content, Set-Location).'
  }
  if (isWindowsShell) {
    const isCmd = shellPath?.toLowerCase().includes('cmd')
    return isCmd
      ? '\n\nThe active terminal is Windows CMD. Use CMD syntax (dir, cd, type, wmic, etc.).'
      : '\n\nThe active terminal is Windows PowerShell. Use cmdlets like Get-ChildItem, Set-Location, Get-Content, etc.'
  }
  return '\n\nThe active terminal is a Unix-like shell. Use standard Unix syntax (ls, cat, grep, find, etc.).'
}

/**
 * Whether the given panel is a Windows OpenSSH remote, as detected by the
 * backend from the SSH server identification string and reported via the
 * session:status event. Only meaningful once the connection is established.
 */
function isWindowsOpenSSHPanel(p: { sessionId: string | null } | undefined): boolean {
  if (!p?.sessionId) return false
  return useSessionStore().getRemoteOS(p.sessionId) === 'windows-openssh'
}

/**
 * Build the dynamic context header injected into the latest user message.
 * Carries current shell/terminal state WITHOUT polluting the system prompt.
 */
function buildDynamicContext(): string {
  const store = useAIStore()
  const tabStore = useTabStore()
  const panelStore = usePanelStore()

  const lockedPanels = tabStore.getAILockedPanels()
  const panelIds = lockedPanels.length > 0
    ? lockedPanels
    : (() => {
        const activePanel = getActivePanel()
        return activePanel ? [activePanel.id] : []
      })()

  if (panelIds.length === 0) return ''

  const parts: string[] = []
  parts.push('AVAILABLE PANELS:')

  // Collect panels, dedupe titles with id suffix
  const titleCounts = new Map<string, number>()
  const panels = panelIds.map(id => panelStore.getPanel(id)).filter(Boolean)

  // First pass: count titles to detect duplicates
  for (const p of panels) {
    titleCounts.set(p!.title, (titleCounts.get(p!.title) || 0) + 1)
  }

  // Second pass: build display names
  let idx = 1
  for (const p of panels) {
    if (!p) continue
    const shellPath = p.config?.shellPath
    const shellName = shellPath
      ? getShellName(shellPath)
      : (p.type === 'ssh' ? (isWindowsOpenSSHPanel(p) ? 'SSH (Windows OpenSSH)' : 'SSH (Unix-like)') : 'Unknown')

    const displayName = titleCounts.get(p.title)! > 1
      ? `${p.title} (id: ${p.id})`
      : p.title

    const lineParts: string[] = []
    lineParts.push(`  ${idx}. "${displayName}" [${shellName}]`)

    if (p.type === 'ssh' && p.config) {
      lineParts.push(` [SSH: ${p.config.user}@${p.config.host}:${p.config.port}]`)
    }

    parts.push(lineParts.join(''))
    idx++
  }

  // Multiple panels are ambiguous — make the model ask instead of guessing
  // the first locked panel (issue #974).
  if (panels.length > 1) {
    parts.push('\nMultiple panels are associated. When the user has NOT specified which panel to run a command in, ask them first (via ask_user) instead of picking one yourself.')
  }

  parts.push('\n' + '='.repeat(40))

  // Terminal switch detection
  const lastCtx = store.lastPanelContext
  if (lastCtx && lockedPanels.length > 0 && !lockedPanels.includes(lastCtx.panelId)) {
    const prev = lastCtx.shellPath ? getShellName(lastCtx.shellPath) : 'another terminal'
    const firstPanel = panelStore.getPanel(lockedPanels[0])
    const currShell = firstPanel?.config?.shellPath
    const curr = currShell ? getShellName(currShell) : (firstPanel?.type === 'ssh' ? 'SSH' : 'local terminal')
    parts.push(`\n【NOTICE】User changed AI panel selection from "${prev}" to "${curr}". Now targeting "${firstPanel?.title || 'unknown'}". Reassess the environment from scratch.`)
  }

  return parts.join('\n')
}

/**
 * Build the system prompt: static rules from store + lightweight shell guidance.
 * Dynamic context (shell banner, switch notices) goes into the user message.
 */
function buildSystemPrompt(sharedInstructions = ''): string {
  const store = useAIStore()
  const activePanel = getActivePanel()
  const shellPath = activePanel?.config?.shellPath
  const isWindowsShell = !!shellPath && (
    shellPath.toLowerCase().includes('powershell') ||
    shellPath.toLowerCase().includes('pwsh') ||
    shellPath.toLowerCase().includes('cmd')
  )
  const isWindowsOpenSSH = isWindowsOpenSSHPanel(activePanel)
  const shared = sharedInstructions.trim() ? `\n\n${sharedInstructions.trim()}` : ''
  return store.systemPrompt + shared + getShellGuidance(shellPath, isWindowsShell, isWindowsOpenSSH) + buildSkillIndex() + buildBrowserGuidance() + buildWiresharkGuidance()
}

/**
 * Tell the model about the built-in browser window and the browser tools that
 * drive it. Without this the model tends to answer "I cannot operate a browser"
 * or calls the tools with an invented session_id.
 */
function buildBrowserGuidance(): string {
  return '\n\n浏览器操作：用户可能已经通过「新建连接 → 终端 → 浏览器」打开了一个浏览器窗口（用于配置设备的 Web 管理界面）。需要操作该浏览器时，调用内置浏览器工具（MCP 工具名以 mcp__timdft__browser 开头）：mcp__timdft__browser_snapshot（读取当前页面标题/地址/文本和带 ref 的可交互元素）、mcp__timdft__browser_open（在窗口中打开 http(s) 地址）、mcp__timdft__browser_click / mcp__timdft__browser_fill / mcp__timdft__browser_press（按 ref 点击/填表/按键）、mcp__timdft__browser_screenshot（截图）。可用 mcp__timdft__list_sessions 查看 type=browser 的会话；只打开一个浏览器会话时 session_id 可以省略。典型流程：先 browser_snapshot 看清页面 → 必要时 browser_open 打开地址 → browser_fill / browser_click 操作 → 再 browser_snapshot 核对结果。写级/危险级操作仍按审批策略确认。BROWSER AUTOMATION: use the mcp__timdft__browser_* tools to drive the browser window opened from a Browser connection; session_id is optional when a single browser session is open.'
}

/** Built-in Wireshark troubleshooting workflow; external agents receive the
 * same rules through the wireshark_* tool descriptions and capture guide. */
function buildWiresharkGuidance(): string {
  return '\n\nWireshark 故障抓包：wireshark-mcp 由 TIMDFT 按需启动独立 stdio 进程，工具名为 mcp__wireshark__*，无需 Python 或额外 MCP 配置。处理断网、丢包、时延、DHCP、TCP 重传或协议交互故障，且现有 CLI/统计不足以定位时，可使用抓包分析。实时抓包前必须先调用 mcp__wireshark__capture_guide，把授权、交换机镜像目的端口或以太网 TAP 接线步骤明确交给用户；确认用户已接好设备后调用 mcp__wireshark__list_interfaces，让用户选择接口，用户开始复现故障后才调用 mcp__wireshark__capture_live。普通直连网卡看不到其他端口单播流量；不得把串口/SSH 终端输出当作抓包，也不得声称远程设备流量会自动出现在本机。需要配置镜像时先列出源/目的端口和方向并走正常变更审批。Wireshark 未安装时用 mcp__wireshark__status 的链接引导用户安装 TShark/Npcap，不自动安装。离线 pcap/pcapng 分析先 mcp__wireshark__get_packet_statistics / mcp__wireshark__io_stat / mcp__wireshark__conversation_stats，再用精确显示过滤器查看 20–50 个样本，避免全量原始报文进入上下文。'
}

// Probe dependencies only when the model actually asks for a Wireshark tool.
// Status and the physical wiring guide are free; real capture/analysis shows
// an in-chat install card instead of running with a missing dependency.
async function wiresharkDependencyWarning(toolName: string): Promise<string> {
  const prefix = 'mcp__wireshark__'
  if (!toolName.startsWith(prefix)) return ''
  const name = toolName.slice(prefix.length)
  if (name === 'status' || name === 'capture_guide') return ''
  try {
    const status = await GetDependencyStatus()
    const item = (status?.items || []).find((i: any) => i.key === 'wireshark')
    if (item?.ok) return ''
    return `抓包或 PCAP 分析需要安装 Wireshark / TShark；Windows 实时抓包还需要 Npcap。请先安装后重试。\n\n- [Wireshark 官方下载](https://www.wireshark.org/download.html)\n- [Npcap 官方下载](https://npcap.com/#download)\n\n本次未执行 ${toolName}。${item?.detail ? '\n\n' + item.detail : ''}`
  } catch {
    return ''
  }
}

/**
 * L1 skill index: name + description of enabled skills, appended to the system
 * prompt so the model knows which skills exist (to invoke or avoid duplicating).
 */
function buildSkillIndex(): string {
  const skillStore = useSkillStore()
  const list = skillStore.enabledSkills.filter(s => s.modelInvocable)
  if (list.length === 0) return ''
  const lines = list.map(s => `- /${s.name}: ${s.description}`).join('\n')
  return `\n\nAVAILABLE SKILLS (when one matches the task, call the use_skill tool with its name to load its full instructions before acting; do NOT duplicate an existing one with save_skill):\n${lines}`
}

/**
 * Run one user turn (plus the autonomous tool loop that follows it).
 *
 * `attachments` are the images / text files the user attached in the sidebar.
 * They are validated by the caller (services/attachments.ts) and forwarded to
 * the model unchanged — uniTerm does not interpret them itself.
 */
export async function runAgent(userInput: string, skillName?: string, skillBody?: string, commandBody?: string, attachments?: AIAttachment[]) {
  const store = useAIStore()

  if (!hasActiveSession()) {
    // 输入框已禁用，正常流程不会走到这里；兜底直接返回，不写入任何消息
    return
  }

  // A menu change applies to the next run, never halfway through a tool loop.
  const configuration = captureChatConfiguration()
  let sharedInstructions = ''
  try {
    sharedInstructions = (await GetAgentBootstrap()).instructions || ''
  } catch {
    // The existing static rules remain a safe fallback if stores are not ready.
  }
  // Skills whose full text is already in this turn's context. use_skill checks
  // this so an auto-loaded (or explicitly selected) skill is not injected twice.
  const loadedSkillsThisTurn = new Set<string>()
  if (skillName) loadedSkillsThisTurn.add(skillName)
  let routedSkillName = ''
  let routedSkillBody = ''
  if (!skillName) {
    try {
      // Graded cross-layer context: the primary layer's full text plus a
      // pointer to the supporting layers, whose core sections already ride in
      // the shared instructions every turn and are not repeated here.
      const ctx = await GetAgentSkillContext(userInput)
      if (ctx?.text) {
        const names = (ctx.route?.skills?.length ? ctx.route.skills : [ctx.route?.skill]).filter(Boolean) as string[]
        names.forEach((n) => loadedSkillsThisTurn.add(n))
        // A domain-vocabulary fallback is a heuristic, not a confident keyword
        // hit; say so in the header so the model verifies the scenario first.
        const hint = ctx.route?.match === 'domain' ? '（域词兜底判定，请先确认场景）' : ''
        routedSkillName = names.join(' + ') + hint
        routedSkillBody = ctx.text
      }
    } catch {
      // Routing is an enhancement, never a reason to block the user's task.
    }
  }

  // Auto-reject any pending command/question from previous turn
  if (userInput && store.pendingCommand) {
    store.addMessage({
      id: `msg-${Date.now()}`,
      role: 'tool',
      content: 'User started a new conversation. Previous command was cancelled.',
      tool_call_id: store.pendingCommand.toolId
    })
    store.clearPendingCommand()
  }
  if (userInput && store.pendingQuestion) {
    store.addMessage({
      id: `msg-${Date.now()}`,
      role: 'tool',
      content: 'User started a new conversation. Previous question was dismissed.',
      tool_call_id: store.pendingQuestion.toolId
    })
    store.clearPendingQuestion()
  }

  // A new user turn opens a fresh provenance window: output observed during
  // the previous turn must not keep gating commands in this one.
  if (userInput || (skillName && skillBody) || commandBody || attachments?.length) {
    resetObservedOutput()
  }

  store.resetStop()
  store.isRunning = true
  store.status = 'thinking'
  store.contextStats = null
  store.thinkingText = ''
  store.thinkingStartedAt = 0

  // Auto-lock: when a turn starts with no locked panel, pin the AI to the
  // panel that is active right now — same effect as the user clicking
  // "Lock AI". The binding persists for the whole conversation (tab switches
  // don't retarget it) and is cleared by createSession/switchSession.
  const tabStore = useTabStore()
  if (tabStore.getAILockedPanels().length === 0) {
    const activePanel = getActivePanel()
    if (activePanel) tabStore.addAILockedPanel(activePanel.id)
  }

  // Record current panel context so buildDynamicContext can detect terminal switches
  const lockedPanels = tabStore.getAILockedPanels()
  const activePanel = getActivePanel()
  const trackPanelId = lockedPanels.length > 0 ? lockedPanels[0] : activePanel?.id
  if (trackPanelId) {
    const panelStore = usePanelStore()
    const tp = panelStore.getPanel(trackPanelId)
    store.setLastPanelContext(trackPanelId, tp?.config?.shellPath || '')
  }

  // An attachment-only turn (paste a screenshot, hit send) is a valid user
  // message with no prose, so attachments count towards "there is something to
  // send" alongside text, skills and commands.
  if (userInput || (skillName && skillBody) || commandBody || attachments?.length) {
    const dynamicCtx = buildDynamicContext()
    // skill/command 正文进 _contextHeader（发给模型但 UI 隐藏），content 只留用户原始输入
    let header = dynamicCtx || ''
    if (skillName && skillBody) {
      const skillCtx = `[Skill: ${skillName}]\n${skillBody}`
      header = header ? `${skillCtx}\n\n${header}` : skillCtx
      store.addSkillCard(skillName, 'explicit')
    }
    if (commandBody) {
      const cmdCtx = `[Command]\n${commandBody}`
      header = header ? `${cmdCtx}\n\n${header}` : cmdCtx
    }
    if (routedSkillBody) {
      const routeCtx = `[Auto skill: ${routedSkillName}]\n${routedSkillBody}`
      header = header ? `${routeCtx}\n\n${header}` : routeCtx
    }
    // 仅选 skill/命令未输入文字时，给一句明确指令作为 content，避免发送空的 user 消息。
    // 只有附件没有文字时 content 保持为空——附件块本身就是完整内容。
    let content = userInput
    if (!content && skillName) content = `请执行 skill「${skillName}」。`
    else if (!content && commandBody) content = `请执行命令。`
    store.addMessage({
      id: `msg-${Date.now()}`,
      role: 'user',
      content,
      _contextHeader: header || undefined,
      attachments: attachments?.length ? attachments : undefined
    })
  }

  // Track whether streaming already delivered text, to skip onChunk duplication
  let streamedText = ''

  // Register stream event listener (fires from Go backend SSE events)
  const cleanupTokenListener = registerTokenListener((data: any) => {
    if (store.stopRequested) return
    if (activeAssistantMsg && data.text) {
      if (turnThinkingStart && activeAssistantMsg.thinking && !activeAssistantMsg.thinkingDurationMs) {
        finalizeThinkingDuration(activeAssistantMsg)
      }
      activeAssistantMsg.content += data.text
      streamedText += data.text
      store.status = 'outputting'
    }
  })
  const runGeneration = activeGeneration

  // Reasoning/thinking deltas (ai:thinking). Streamed into the store's live
  // buffer (clickable "Thinking..." box) and appended to the current assistant
  // message so it persists with the conversation. Also tracks when thinking
  // began so the box can show a live elapsed timer and the finished block can
  // record its total duration.
  let turnThinkingStart = 0
  const unsubThinking = Events.On('ai:thinking', (ev) => {
    if (store.stopRequested) return
    const data: any = ev.data
    const text = typeof data === 'string' ? data : (data?.text ?? '')
    if (!text) return
    if (!turnThinkingStart) {
      turnThinkingStart = Date.now()
      store.thinkingStartedAt = turnThinkingStart
    }
    store.thinkingText += text
    if (activeAssistantMsg) {
      activeAssistantMsg.thinking = (activeAssistantMsg.thinking || '') + text
    }
  })

  // Freeze the live elapsed timer / stamp the duration once thinking ends
  // (the model has started emitting visible output or tool calls).
  function finalizeThinkingDuration(msg: AIMessage) {
    if (turnThinkingStart && msg.thinking && !msg.thinkingDurationMs) {
      msg.thinkingDurationMs = Date.now() - turnThinkingStart
    }
    turnThinkingStart = 0
  }
  function cleanupStreamListeners() {
    cleanupTokenListener()
    unsubThinking?.()
    if (runGeneration === activeGeneration) setActiveAssistantMsg(null)
  }

  // External MCP client tools: fetched once per run and merged into the tool
  // set. A failing/external server degrades to an empty list (see mcpTools).
  const remoteTools = await loadRemoteMCPTools()
  const mergedTools = [...AVAILABLE_TOOLS, ...remoteTools.map(toAgentToolEntry)]

  let turnCount = 0
  let compactionFailed = false
  const maxTurns = useSettingsStore().settings.ai.maxTurns ?? 20

  while (maxTurns === 0 || turnCount < maxTurns) {
    if (runGeneration !== activeGeneration) {
      cleanupStreamListeners()
      return
    }
    turnCount++

    if (store.stopRequested) {
      store.addMessage({
        id: `msg-${Date.now()}`,
        role: 'tool',
        content: '[INTERRUPTED]'
      })
      store.isRunning = false
      cleanupStreamListeners()
      return
    }

    // Drain queued user messages at the turn boundary. Injected messages become
    // real user turns; reset turnCount so the new instruction regains its full
    // autonomous-turn budget.
    if (store.queuedMessages.length > 0) {
      // Each drained message is a real user turn, so it starts a new
      // provenance window just like a fresh runAgent call.
      resetObservedOutput()
      const drained = store.queuedMessages.splice(0)
      drained.forEach((q, i) => {
        let header = ''
        if (q.skillName && q.skillBody) {
          header = `[Skill: ${q.skillName}]\n${q.skillBody}`
          store.addSkillCard(q.skillName, 'explicit')
        }
        if (q.commandBody) {
          const cmdCtx = `[Command]\n${q.commandBody}`
          header = header ? `${cmdCtx}\n\n${header}` : cmdCtx
        }
        store.addMessage({
          id: `msg-${Date.now()}-${i}`,
          role: 'user',
          content: q.content || (q.skillName ? `请执行 skill「${q.skillName}」。` : `请执行命令。`),
          _contextHeader: header || undefined,
          attachments: q.attachments?.length ? q.attachments : undefined,
        })
      })
      turnCount = 0
    }

    const assistantMsg = store.addMessage({
      id: `msg-${Date.now()}`,
      role: 'assistant',
      content: ''
    })
    setActiveAssistantMsg(assistantMsg)

    const toolUses: Array<{ id: string; name: string; input: Record<string, unknown> }> = []

    const chatOptions: any = {
      configuration,
      system: buildSystemPrompt(sharedInstructions),
      messages: [],
      tools: mergedTools,
      onChunk: (chunk: string) => {
        if (store.stopRequested) return
        if (streamedText) return // already handled by ai:token events
        assistantMsg.content += chunk
      },
      onToolUse: (tu: { id: string; name: string; input: Record<string, unknown> }) => {
        if (store.stopRequested) return
        toolUses.push(tu)
      }
    }
    try {
      store.status = 'thinking'
      const prepared = await prepareAgentContext(chatOptions.system, mergedTools, compactionFailed, () => runGeneration === activeGeneration, configuration?.model)
      compactionFailed ||= prepared.failed
      if (store.stopRequested || runGeneration !== activeGeneration) throw new ChatCancelledError()
      chatOptions.messages = prepared.messages
      await chat(chatOptions)
      // Preserve raw API message blocks for conversation history
      if (chatOptions._rawApiMsg) {
        assistantMsg._rawApiMsg = chatOptions._rawApiMsg
      }
      // Backfill thinking if live ai:thinking events were missed
      const thinkingFromResponse = (chatOptions as any)._thinkingText as string | undefined
      if (thinkingFromResponse && !assistantMsg.thinking) {
        assistantMsg.thinking = thinkingFromResponse
        if (!store.thinkingText.includes(thinkingFromResponse)) {
          store.thinkingText += thinkingFromResponse
        }
      }
      // Stamp duration if the turn ended without visible output tokens
      finalizeThinkingDuration(assistantMsg)
      // Save immediately so the complete assistant content and raw API message are persisted
      store.doSave()
    } catch (e: any) {
      if (runGeneration !== activeGeneration) {
        cleanupStreamListeners()
        return
      }
      const errMsg = e.message ?? String(e)
      // Convert the failed assistant placeholder to a display-only tool message.
      // This keeps the error visible in the UI without polluting the API conversation.
      assistantMsg.role = 'tool'
      if (e instanceof ChatCancelledError || store.stopRequested) {
        assistantMsg.content = '[INTERRUPTED]'
      } else if (e instanceof ChatTimeoutError) {
        assistantMsg.content = '[TIMEOUT]'
      } else {
        assistantMsg.content = `[Error: ${errMsg}]`
      }
      delete assistantMsg._rawApiMsg
      delete assistantMsg.tool_calls
      store.setDebugInfo(store.conversation, errMsg)
      // The placeholder was saved before the request. Persist the failure
      // immediately too, otherwise the last failed turn stays blank on disk.
      store.doSave()
      store.isRunning = false
      cleanupStreamListeners()
      return
    }

    if (store.stopRequested) {
      // Cancel any tool calls that were received but not executed
      const cancelledIds = new Set<string>()
      const rawContent = assistantMsg._rawApiMsg?.content
      if (Array.isArray(rawContent)) {
        for (const block of rawContent) {
          if (block.type === 'tool_use' && !cancelledIds.has(block.id)) {
            store.addMessage({
              id: `msg-${Date.now()}`,
              role: 'tool',
              content: 'Command was cancelled by user (Stop).',
              tool_call_id: block.id
            })
            cancelledIds.add(block.id)
          }
        }
      }
      // If no tool calls were pending, the user stopped during text generation.
      // Replace the partial assistant message with a clean stop notice.
      if (cancelledIds.size === 0) {
        assistantMsg.role = 'tool'
        assistantMsg.content = '[INTERRUPTED]'
        delete assistantMsg._rawApiMsg
        delete assistantMsg.tool_calls
      }
      store.isRunning = false
      cleanupStreamListeners()
      return
    }

    // Enforce single tool call.
    //
    // When the model answers with parallel tool calls, only the first one is
    // executed. The dropped ones stay in assistantMsg._rawApiMsg but never
    // receive a tool_result, which leaves a *dangling* tool_use in the stored
    // session. contextGroups() (aiContext.ts) treats an invocation without a
    // result as unresolved and keeps its group open, so it swallows the whole
    // remaining transcript into a single group. compactionCut() cannot trim
    // that group ("the newest meaningful group is always retained"), so the
    // request stays over budget every turn and the oversized tool results in
    // it get stubbed — the conversation effectively loses its history.
    //
    // Record a tool_result for every dropped call so the stored history stays
    // consistent — same shape as the stopRequested path above.
    if (toolUses.length > 1) {
      for (const skipped of toolUses.slice(1)) {
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: '[Skipped: uniTerm executes one tool call per turn.]',
          tool_call_id: skipped.id
        })
      }
      toolUses.splice(1)
    }

    // Store tool calls in the message for UI confirmation
    if (toolUses.length > 0) {
      assistantMsg.tool_calls = toolUses.map(tu => ({
        id: tu.id,
        type: 'function' as const,
        function: {
          name: tu.name,
          arguments: JSON.stringify(tu.input)
        }
      }))
    }

    if (!assistantMsg.content && toolUses.length === 0) {
      assistantMsg.content = '[No response received from the model. Check your API settings and network connection.]'
      store.isRunning = false
      cleanupStreamListeners()
      return
    }

    if (toolUses.length === 0) {
      // If the user queued messages while the model was responding, don't end —
      // continue looping so the next iteration drains and processes them.
      if (store.queuedMessages.length > 0) {
        continue
      }
      store.isRunning = false
      cleanupStreamListeners()
      return
    }

    // Process exactly one tool call
    const tu = toolUses[0]

    // Surface a malformed tool_use back to the model instead of executing it.
    // Returns true if the caller should `continue` (skip this iteration).
    function handleInvalidInput(reason: string): true {
      store.addMessage({
        id: `msg-${Date.now()}`,
        role: 'tool',
        content: `[Error: invalid ${tu.name} input — ${reason}]. Retry with the documented JSON shape.`,
        tool_call_id: tu.id
      })
      return true
    }

    if (tu.name === 'execute_command') {
      let validated: ExecuteCommandInput
      try {
        validated = validateExecuteCommandInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const command = validated.command
      // Honor the model-provided timeout as-is (no clamping); the validator
      // falls back to 60s when the argument is missing or invalid.
      const timeoutMs = validated.timeout_ms
      const headLines = validated.head_lines
      const tailLines = validated.tail_lines
      const risk = getRisk(tu)
      const echoed = commandEchoesObservedOutput(command)

      if (shouldConfirm(risk, echoed)) {
        store.setPendingCommand({
          messageId: assistantMsg.id,
          toolId: tu.id,
          toolName: tu.name,
          command,
          risk,
          dangerous: risk === 'dangerous',
          panel: validated.panel,
          timeout: timeoutMs,
          headLines,
          tailLines
        })
        store.status = 'confirming'
        assistantMsg.tool_calls = [{
          id: tu.id,
          type: 'function' as const,
          function: {
            name: tu.name,
            arguments: JSON.stringify(tu.input)
          }
        }]
        store.isRunning = false
        cleanupStreamListeners()
        return
      }

      try {
        store.status = 'executing'
        const panelTitle = validated.panel
        const result = await executeCommand(command, timeoutMs, headLines, tailLines, () => store.stopRequested, panelTitle)
        if (result.cancelled || store.stopRequested) {
          store.addMessage({
            id: `msg-${Date.now()}`,
            role: 'tool',
            content: '[INTERRUPTED]'
          })
          store.isRunning = false
          cleanupStreamListeners()
          return
        }
        noteObservedOutput(result.output, command)
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(formatExecuteResult(result)),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: busyOrError('Error executing command', e),
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'start_command') {
      let validated: StartCommandInput
      try {
        validated = validateStartCommandInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const command = validated.command
      const risk = getRisk(tu)
      const echoed = commandEchoesObservedOutput(command)

      if (shouldConfirm(risk, echoed)) {
        store.setPendingCommand({
          messageId: assistantMsg.id,
          toolId: tu.id,
          toolName: tu.name,
          command,
          risk,
          dangerous: risk === 'dangerous',
          panel: validated.panel
        })
        store.status = 'confirming'
        assistantMsg.tool_calls = [{
          id: tu.id,
          type: 'function' as const,
          function: {
            name: tu.name,
            arguments: JSON.stringify(tu.input)
          }
        }]
        store.isRunning = false
        cleanupStreamListeners()
        return
      }

      try {
        store.status = 'executing'
        const panelTitle = validated.panel
        const result = await startCommand(command, panelTitle)
        noteObservedOutput(result.output, command)
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(result.output || '(command started)'),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: busyOrError('Error starting command', e),
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'capture_terminal') {
      try {
        const tailLines = nonNegativeLines(tu.input.tail_lines, 200, 'tail_lines')
        store.status = 'executing'
        const panelTitle = tu.input.panel as string | undefined
        const result = await captureTerminal(tailLines, panelTitle)
        noteObservedOutput(result.output)
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(result.output || '(terminal is empty)'),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error capturing terminal: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'collect_output') {
      // Honor the model-provided timeout as-is (no clamping); `|| 30` falls
      // back to 30s when the argument is missing or invalid.
      const timeoutMs = positiveMilliseconds(tu.input.timeout_ms, 30000)
      try {
        const headLines = nonNegativeLines(tu.input.head_lines, 100, 'head_lines')
        const tailLines = nonNegativeLines(tu.input.tail_lines, 300, 'tail_lines')
        store.status = 'executing'
        const panelTitle = tu.input.panel as string | undefined
        const result = await collectOutput(timeoutMs, headLines, tailLines, () => store.stopRequested, panelTitle)
        if (store.stopRequested) {
          store.addMessage({
            id: `msg-${Date.now()}`,
            role: 'tool',
            content: '[INTERRUPTED]'
          })
          store.isRunning = false
          cleanupStreamListeners()
          return
        }
        noteObservedOutput(result.output)
        const status = result.completed ? '[COMMAND COMPLETED]' : '[COMMAND COMPLETION UNCONFIRMED]'
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(`${result.output}\n\n${status}`),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error collecting output: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'send_terminal_key') {
      let validated: SendTerminalKeyInput
      try {
        validated = validateSendTerminalKeyInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const input = validated.input
      const control = validated.control
      const sendEnter = validated.send_enter
      try {
        store.status = 'executing'
        const panelTitle = validated.panel
        const result = await sendTerminalKey(
          input,
          control,
          sendEnter,
          panelTitle
        )
        noteObservedOutput(result.output)
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(result.output || '(input sent)'),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error sending terminal input: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'interrupt_command') {
      try {
        store.status = 'executing'
        const panelTitle = tu.input.panel as string | undefined
        // Close the backend watcher (frees the session busy lock) before
        // killing the foreground process: after Ctrl+C the shell acknowledgement
        // never prints, so the watcher alone would hold the lock until the TTL.
        await interruptJob(panelTitle)
        const result = await sendTerminalKey(undefined, 'ctrl_c', true, panelTitle)
        noteObservedOutput(result.output)
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(result.output || 'Sent Ctrl+C to interrupt the running command.'),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error sending Ctrl+C: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'ask_user') {
      let validated: AskUserInput
      try {
        validated = validateAskUserInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const question = validated.question
      const header = validated.header
      const options = validated.options
      const multiSelect = validated.multiSelect

      store.setPendingQuestion({
        messageId: assistantMsg.id,
        toolId: tu.id,
        question,
        header,
        options,
        multiSelect,
      })
      assistantMsg.tool_calls = [{
        id: tu.id,
        type: 'function' as const,
        function: {
          name: tu.name,
          arguments: JSON.stringify(tu.input)
        }
      }]
      store.status = 'confirming'
      store.isRunning = false
      cleanupStreamListeners()
      return
    } else if (tu.name === 'save_skill') {
      let validated: SaveSkillInput
      try {
        validated = validateSaveSkillInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const name = validated.name
      const description = validated.description
      const body = validated.body
      try {
        store.status = 'executing'
        const skillStore = useSkillStore()
        await skillStore.saveByAgent(name, description, body)
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Skill saved: ${name}] The user can now invoke it with /${name}.`,
          tool_call_id: tu.id
        })
      } catch (e: any) {
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error saving skill: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'use_skill') {
      let validated: UseSkillInput
      try {
        validated = validateUseSkillInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const name = validated.name
      if (loadedSkillsThisTurn.has(name)) {
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Skill already loaded this turn: ${name}] 其全文已在本轮上下文中，不重复加载。请直接依据已加载内容行动；需要具体参考文件时用 read_skill_file。`,
          tool_call_id: tu.id
        })
        continue
      }
      try {
        const skillStore = useSkillStore()
        const meta = skillStore.skills.find(s => s.name === name)
        if (!meta) throw new Error(`skill "${name}" not found`)
        if (!meta.enabled) throw new Error(`skill "${name}" is disabled`)
        if (!meta.modelInvocable) throw new Error(`skill "${name}" is not model-invocable; the user must run it manually via /${name}`)
        const body = await skillStore.getBody(name)
        const files = await ListSkillFiles(name)
        store.addSkillCard(name, 'auto')
        const manifest = [
          body,
          files.references.length ? `\n\nREFERENCES:\n${files.references.map((f: string) => `- ${f}`).join('\n')}` : '',
          files.scripts.length ? `\n\nSCRIPTS:\n${files.scripts.map((f: string) => `- ${f}`).join('\n')}` : '',
        ].join('')
        noteObservedOutput(manifest)
        loadedSkillsThisTurn.add(name)
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(`[Skill loaded: ${name}]\n${manifest}`),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error loading skill: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'read_skill_file') {
      let validated: ReadSkillFileInput
      try {
        validated = validateReadSkillFileInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const name = validated.name
      const path = validated.path
      try {
        const content = await GetSkillFile(name, path)
        noteObservedOutput(content)
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(`[Skill file: ${name}/${path}]\n${content}`),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error reading skill file: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (isRemoteMCPTool(tu.name)) {
      // External MCP client tool: route straight to the Go manager. Arguments
      // are passed through as the model supplied them; no terminal/risk gating.
      const dependencyWarning = await wiresharkDependencyWarning(tu.name)
      if (dependencyWarning) {
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: dependencyWarning,
          tool_call_id: tu.id
        })
        continue
      }
      try {
        const result = await callRemoteMCPTool(tu.name, tu.input as Record<string, unknown>)
        noteObservedOutput(result)
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(result || `[${tu.name} returned no output]`),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        store.addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error calling ${tu.name}: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    }
  }

  // Max turns reached - prompt user to continue
  if (turnCount >= maxTurns) {
    store.addMessage({
      id: `msg-${Date.now()}`,
      role: 'assistant',
      content: `已达到最大对话轮次限制（${maxTurns}轮）。点击"继续"或发送任意消息以继续。`,
      needsContinue: true
    })
  }

  cleanupStreamListeners()
  store.isRunning = false
  store.doSave()
}

export async function continueAgent() {
  const store = useAIStore()
  const lastMsg = store.messages[store.messages.length - 1]
  if (lastMsg?.needsContinue) {
    store.messages.pop()
  }
  await runAgent('')
}

export async function approveTool(_messageId: string) {
  const store = useAIStore()
  const cmd = store.pendingCommand
  if (!cmd) return

  if (!hasActiveSession()) {
    store.clearPendingCommand()
    return
  }

  store.clearPendingCommand()
  store.isRunning = true
  store.status = 'executing'

  try {
    if (cmd.toolName === 'start_command') {
      const result = await startCommand(cmd.command, cmd.panel)
      noteObservedOutput(result.output, cmd.command)
      store.addMessage({
        id: `msg-${Date.now()}`,
        role: 'tool',
        content: capToolResult(result.output || '(command started)'),
        tool_call_id: cmd.toolId
      })
    } else {
      const result = await executeCommand(
        cmd.command,
        cmd.timeout,
        cmd.headLines,
        cmd.tailLines,
        () => store.stopRequested,
        cmd.panel
      )
      noteObservedOutput(result.output, cmd.command)
      store.addMessage({
        id: `msg-${Date.now()}`,
        role: 'tool',
        content: capToolResult(formatExecuteResult(result)),
        tool_call_id: cmd.toolId
      })
    }
  } catch (e: any) {
    store.addMessage({
      id: `msg-${Date.now()}`,
      role: 'tool',
      content: `[Error executing command: ${e.message ?? e}]`,
      tool_call_id: cmd.toolId
    })
  }
  await runAgent('')
}

export function rejectTool(_messageId: string) {
  const store = useAIStore()
  const cmd = store.pendingCommand
  if (!cmd) return

  store.clearPendingCommand()

  store.addMessage({
    id: `msg-${Date.now()}`,
    role: 'tool',
    content: 'User rejected this command.',
    tool_call_id: cmd.toolId
  })

  setTimeout(() => runAgent(''), 0)
}

export function answerQuestion(selectedLabels: string[], customText?: string) {
  const store = useAIStore()
  const q = store.pendingQuestion
  if (!q) return

  store.clearPendingQuestion()

  // Structured but model-readable: the answered question form is rebuilt in
  // the UI from this tool result, so the payload must stay parseable.
  const payload: Record<string, unknown> = {}
  if (selectedLabels.length) payload.selectedLabels = selectedLabels
  if (customText !== undefined && customText.trim() !== '') payload.customText = customText.trim()
  const answer = `User answered: ${JSON.stringify(payload)}`

  store.addMessage({
    id: `msg-${Date.now()}`,
    role: 'tool',
    content: answer,
    tool_call_id: q.toolId
  })

  setTimeout(() => runAgent(''), 0)
}

export function dismissQuestion() {
  const store = useAIStore()
  const q = store.pendingQuestion
  if (!q) return

  store.clearPendingQuestion()

  store.addMessage({
    id: `msg-${Date.now()}`,
    role: 'tool',
    content: 'User dismissed this question.',
    tool_call_id: q.toolId
  })

  setTimeout(() => runAgent(''), 0)
}
