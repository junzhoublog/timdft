import { ref } from 'vue'
import { SaveTerminalHistory, LoadTerminalHistory, LoadShellHistory } from '../../bindings/github.com/junzhoublog/timdft/app'
import { chat, cancelChatSession } from '../services/llm'
import { useQuickCommandStore } from '../stores/quickCommandStore'
import { useI18n } from '../i18n'

function generateUUID(): string {
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = Math.random() * 16 | 0
    const v = c === 'x' ? r : (r & 0x3 | 0x8)
    return v.toString(16)
  })
}

export interface HistoryEntry {
  id: string
  command: string
}

export interface SuggestionItem {
  type: 'history' | 'quick-command' | 'ai-preview' | 'ai-result' | 'ai-error'
  label: string
  value: string
  icon?: string
  description?: string
  matchIndices?: number[]
  commandMatchIndices?: number[]  // For quick-command items when match is on command text
  id?: string  // For history items only
  // Read from the login shell's own history file. uniTerm does not own that
  // file, so these cannot be deleted from the popup.
  readonly?: boolean
}

export interface SuggestionsState {
  visible: boolean
  items: SuggestionItem[]
  selectedIndex: number
  loading: boolean
}

function isAIItem(item: SuggestionItem): boolean {
  return item.type === 'ai-preview' || item.type === 'ai-result' || item.type === 'ai-error'
}

const MAX_HISTORY = 500
const MAX_COMMAND_LENGTH = 200

const historyCache = new Map<string, HistoryEntry>() // key = command
let historyLoaded = false
const historyEntries = ref<HistoryEntry[]>([])

// The login shell's own history (~/.zsh_history etc.), newest first. Read once
// per app run: it is only consulted for local panels, where the file barely
// moves while uniTerm is open, and re-reading it per keystroke would be waste.
let shellHistory: string[] = []
let shellHistoryLoaded = false

function syncHistoryEntries() {
  // Reverse: newest first
  historyEntries.value = Array.from(historyCache.values()).reverse()
}

export function useSuggestions() {
  const { t } = useI18n()
  const state = ref<SuggestionsState>({
    visible: false,
    items: [],
    selectedIndex: -1,
    loading: false,
  })

  // If user presses Escape, suppress suggestions until next command (Enter)
  let suppressedUntilNextCommand = false

  let debounceTimer: ReturnType<typeof setTimeout> | null = null
  let saveDebounceTimer: ReturnType<typeof setTimeout> | null = null
  let aiGeneration = 0
  let activeAISessionId = ''
  let aiTimeoutTimer: ReturnType<typeof setTimeout> | null = null

  async function loadHistory(): Promise<HistoryEntry[]> {
    if (historyLoaded) {
      syncHistoryEntries()
      return historyEntries.value
    }
    try {
      const entries = await LoadTerminalHistory()
      entries.forEach((entry: HistoryEntry) => historyCache.set(entry.command, entry))
      historyLoaded = true
      syncHistoryEntries()
      return historyEntries.value
    } catch {
      return []
    }
  }

  async function loadShellHistory(): Promise<void> {
    if (shellHistoryLoaded) return
    shellHistoryLoaded = true
    try {
      shellHistory = await LoadShellHistory()
    } catch {
      // No shell history is a normal state (unknown shell, unreadable file);
      // uniTerm's own history still works.
      shellHistory = []
    }
  }

  async function saveHistory(entries: HistoryEntry[]) {
    try {
      await SaveTerminalHistory(entries)
    } catch (e) {
      console.error('Failed to save terminal history:', e)
    }
  }

  function containsSensitiveCommand(command: string): boolean {
    return /\b(password|passwd|token|api[_-]?key|secret|private[_-]?key)\s*[=:]\s*\S+/i.test(command) ||
      /\b(-p|--password)\s+\S+/i.test(command) ||
      /Authorization:\s*Bearer\s+\S+/i.test(command)
  }

  function shouldSkipCommand(command: string): boolean {
    const trimmed = command.trim()
    if (!trimmed) return true
    if (trimmed.includes('__AI_DONE_')) return true
    if (trimmed.length > MAX_COMMAND_LENGTH) return true
    if (trimmed.length <= 1) return true
    // Shell comments (e.g. "# apt update")
    if (trimmed.startsWith('#')) return true
    // Session control commands
    if (/^(exit|logout|clear)$/i.test(trimmed)) return true
    // System control / dangerous commands
    if (/^\s*(reboot|shutdown|halt|poweroff)(\s+.*)?$/i.test(trimmed)) return true
    if (/^\s*init\s+(0|6)\b/i.test(trimmed)) return true
    // Commands with potential sensitive info (passwords, tokens, secrets, keys)
    if (containsSensitiveCommand(trimmed)) return true
    return false
  }

  function addHistoryCommand(command: string) {
    if (shouldSkipCommand(command)) return
    if (historyCache.has(command)) {
      historyCache.delete(command)
    }
    historyCache.set(command, { id: generateUUID(), command })
    syncHistoryEntries()
    if (historyCache.size > MAX_HISTORY) {
      const firstKey = historyCache.keys().next().value
      if (firstKey !== undefined) {
        historyCache.delete(firstKey)
        syncHistoryEntries()
      }
    }
    // Debounce save to avoid blocking on every Enter (Go does JSON marshal + file write)
    if (saveDebounceTimer) {
      clearTimeout(saveDebounceTimer)
    }
    saveDebounceTimer = setTimeout(() => {
      saveDebounceTimer = null
      saveHistory(Array.from(historyCache.values()))
    }, 500)
  }

  function removeHistoryCommandById(id: string) {
    let commandToDelete: string | undefined
    for (const [cmd, entry] of historyCache) {
      if (entry.id === id) {
        commandToDelete = cmd
        break
      }
    }
    if (commandToDelete === undefined) return
    historyCache.delete(commandToDelete)
    syncHistoryEntries()
    // Also remove from current visible items if present
    state.value.items = state.value.items.filter(item => {
      if (item.type !== 'history') return true
      return historyCache.has(item.value)
    })
    // Adjust selectedIndex if needed
    if (state.value.selectedIndex >= state.value.items.length) {
      state.value.selectedIndex = state.value.items.length - 1
    }
    // Close popup if no history items left
    if (state.value.items.every(item => item.type !== 'history')) {
      state.value.visible = false
    }
    // Share the same debounce timer with addHistoryCommand to avoid race
    if (saveDebounceTimer) {
      clearTimeout(saveDebounceTimer)
    }
    saveDebounceTimer = setTimeout(() => {
      saveDebounceTimer = null
      saveHistory(Array.from(historyCache.values()))
    }, 500)
  }

  function removeHistoryCommandsById(ids: string[]) {
    const idSet = new Set(ids)
    for (const [cmd, entry] of historyCache) {
      if (idSet.has(entry.id)) {
        historyCache.delete(cmd)
      }
    }
    syncHistoryEntries()
    // Also remove from current visible items if present
    state.value.items = state.value.items.filter(item => {
      if (item.type !== 'history') return true
      return historyCache.has(item.value)
    })
    // Adjust selectedIndex if needed
    if (state.value.selectedIndex >= state.value.items.length) {
      state.value.selectedIndex = state.value.items.length - 1
    }
    // Close popup if no history items left
    if (state.value.items.every(item => item.type !== 'history')) {
      state.value.visible = false
    }
    // Share the same debounce timer with addHistoryCommand to avoid race
    if (saveDebounceTimer) {
      clearTimeout(saveDebounceTimer)
    }
    saveDebounceTimer = setTimeout(() => {
      saveDebounceTimer = null
      saveHistory(Array.from(historyCache.values()))
    }, 500)
  }

  function getFuzzyMatchIndices(command: string, prefix: string): number[] {
    const cmd = command.toLowerCase()
    const pre = prefix.toLowerCase()
    const indices: number[] = []
    let cmdIdx = 0
    let preIdx = 0
    while (cmdIdx < cmd.length && preIdx < pre.length) {
      if (cmd[cmdIdx] === pre[preIdx]) {
        indices.push(cmdIdx)
        preIdx++
      }
      cmdIdx++
    }
    return indices
  }

  function getHistorySuggestions(prefix: string, includeShell = false): SuggestionItem[] {
    if (!prefix) return []
    const lowerPrefix = prefix.toLowerCase()
    const matches: SuggestionItem[] = []
    type Candidate = { id: string; command: string; readonly?: boolean }
    let entries: Candidate[] = Array.from(historyCache.values()).reverse()
    if (includeShell) {
      // Appended, so commands actually run in uniTerm still rank first. The
      // login shell's history belongs to this machine, hence local panels only
      // — see LoadShellHistory. shouldSkipCommand is the same secret/noise
      // filter uniTerm's own history is recorded through.
      entries = entries.concat(
        shellHistory
          .filter(command => !historyCache.has(command) && !shouldSkipCommand(command))
          .map(command => ({ id: `shell:${command}`, command, readonly: true })),
      )
    }

    // First pass: exact prefix matches (higher priority)
    for (const entry of entries) {
      const cmd = entry.command
      if (cmd.length > MAX_COMMAND_LENGTH) continue
      if (cmd.toLowerCase().startsWith(lowerPrefix)) {
        const indices: number[] = []
        for (let i = 0; i < lowerPrefix.length && i < cmd.length; i++) {
          indices.push(i)
        }
        matches.push({
          type: 'history',
          label: cmd,
          value: cmd,
          description: '历史',
          matchIndices: indices,
          id: entry.id,
          readonly: entry.readonly,
        })
      }
    }

    // Second pass: fuzzy matches (like Ctrl+R)。仅在单 token 输入时启用，
    // 整行命令输入（含空格）只走整行前缀匹配，避免 display ech 误推 echo（R3）。
    const allowFuzzy = lowerPrefix.length >= 2 && !lowerPrefix.includes(' ')
    for (const entry of entries) {
      if (!allowFuzzy) break
      const cmd = entry.command
      if (cmd.length > MAX_COMMAND_LENGTH) continue
      if (matches.some(m => m.value === cmd)) continue
      const indices = getFuzzyMatchIndices(cmd, lowerPrefix)
      if (indices.length === lowerPrefix.length) {
        matches.push({
          type: 'history',
          label: cmd,
          value: cmd,
          description: '历史',
          matchIndices: indices,
          id: entry.id,
          readonly: entry.readonly,
        })
      }
    }

    return matches.slice(0, 10)
  }

  function getQuickCommandSuggestions(prefix: string): SuggestionItem[] {
    if (!prefix) return []
    const lowerPrefix = prefix.toLowerCase()
    const matches: SuggestionItem[] = []
    // Read directly from store (lazy load if needed)
    const qcStore = useQuickCommandStore()
    if (!qcStore.loaded) {
      qcStore.load()
    }
    for (const cmd of qcStore.commands) {
      const label = cmd.name || cmd.command
      const lowerLabel = label.toLowerCase()
      const lowerCmd = cmd.command.toLowerCase()
      if (lowerLabel.includes(lowerPrefix) || lowerCmd.includes(lowerPrefix)) {
        // Compute label match indices
        const lblIdx = lowerLabel.indexOf(lowerPrefix)
        const labelIndices: number[] = []
        if (lblIdx >= 0) {
          for (let i = 0; i < lowerPrefix.length; i++) labelIndices.push(lblIdx + i)
        }
        // Compute command match indices
        const cmdIdx = lowerCmd.indexOf(lowerPrefix)
        const cmdIndices: number[] = []
        if (cmdIdx >= 0) {
          for (let i = 0; i < lowerPrefix.length; i++) cmdIndices.push(cmdIdx + i)
        }
        matches.push({
          type: 'quick-command',
          label,
          value: cmd.command,
          description: t('terminal.suggestionQuickCommand'),
          matchIndices: labelIndices.length > 0 ? labelIndices : undefined,
          commandMatchIndices: cmdIndices.length > 0 ? cmdIndices : undefined,
          id: cmd.id,
        })
      }
    }
    return matches.slice(0, 10)
  }

  async function generateAISuggestion(currentInput: string): Promise<void> {
    if (!currentInput.trim() || state.value.loading) return

    if (containsSensitiveCommand(currentInput)) {
      const items = state.value.items.filter(item => !isAIItem(item))
      items.push({
        type: 'ai-error',
        label: t('terminal.aiTranscribeSensitive'),
        value: '',
        description: 'AI',
      })
      state.value.items = items
      state.value.selectedIndex = -1
      return
    }

    const generation = ++aiGeneration
    const sessionId = `terminal-transcription-${Date.now()}-${generation}`
    activeAISessionId = sessionId
    clearAITimeout()

    const items = state.value.items.filter(item => !isAIItem(item))
    items.push({ type: 'ai-preview', label: 'Thinking...', value: '', description: 'AI' })
    state.value.items = items
    state.value.visible = true
    state.value.loading = true

    let aiResult = ''
    let timedOut = false
    try {
      await Promise.race([
        chat({
          system: '你是终端命令助手。用户正在 SSH 终端中输入命令。请根据当前输入上下文，补全或改写为一个完整、正确的命令。只返回命令本身，不要添加解释、不要添加 markdown 代码块。',
          messages: [{ role: 'user', content: `当前输入: ${currentInput}` }],
          sessionId,
          onChunk: (chunk: string) => {
            if (generation === aiGeneration) aiResult += chunk
          },
        }),
        new Promise((_, reject) => {
          aiTimeoutTimer = setTimeout(() => {
            timedOut = true
            reject(new Error('AI 转写超时'))
          }, 25000)
        }),
      ])
      if (generation !== aiGeneration) return

      const cleaned = aiResult.trim().replace(/^```[\w]*\n?/, '').replace(/\n?```$/, '')
      const finalItems = state.value.items.filter(item => !isAIItem(item))
      finalItems.push(cleaned
        ? { type: 'ai-result', label: cleaned, value: cleaned, description: 'AI' }
        : { type: 'ai-error', label: t('terminal.aiTranscribeEmpty'), value: '', description: 'AI' })
      state.value.items = finalItems
      state.value.selectedIndex = cleaned ? finalItems.length - 1 : -1
    } catch {
      if (generation !== aiGeneration) return
      if (timedOut) cancelBackendAIRequest(sessionId)
      const finalItems = state.value.items.filter(item => !isAIItem(item))
      finalItems.push({
        type: 'ai-error',
        label: timedOut ? t('terminal.aiTranscribeTimeout') : t('terminal.aiTranscribeFailed'),
        value: '',
        description: 'AI',
      })
      state.value.items = finalItems
      state.value.selectedIndex = -1
    } finally {
      clearAITimeout()
      if (generation === aiGeneration) {
        state.value.loading = false
        if (activeAISessionId === sessionId) activeAISessionId = ''
      }
    }
  }

  async function updateSuggestions(token: string, aiTranscriptionEnabled?: boolean, includeShellHistory = false) {
    if (debounceTimer) {
      clearTimeout(debounceTimer)
    }
    if (!token || suppressedUntilNextCommand) {
      state.value.visible = false
      state.value.items = []
      return
    }
    debounceTimer = setTimeout(async () => {
      if (state.value.loading || !token) return
      const historyItems = getHistorySuggestions(token, includeShellHistory)
      const quickCommandItems = getQuickCommandSuggestions(token)
      const items: SuggestionItem[] = [...quickCommandItems, ...historyItems]
      if (aiTranscriptionEnabled === true) {
        items.push({
          type: 'ai-preview',
          label: t('terminal.aiTranscribing'),
          value: '',
          description: 'AI',
        })
      }
      state.value.items = items
      state.value.selectedIndex = -1
      state.value.visible = items.length > 0
    }, 150)
  }

  function selectableIndices(): number[] {
    return state.value.items
      .map((item, index) => ({ item, index }))
      .filter(({ item }) => item.type !== 'ai-error')
      .map(({ index }) => index)
  }

  function cancelPendingUpdate() {
    if (debounceTimer) {
      clearTimeout(debounceTimer)
      debounceTimer = null
    }
  }

  function selectNext() {
    const indices = selectableIndices()
    if (indices.length === 0) {
      state.value.selectedIndex = -1
      return
    }
    cancelPendingUpdate()
    const position = indices.indexOf(state.value.selectedIndex)
    state.value.selectedIndex = position < 0 ? indices[0] : indices[(position + 1) % indices.length]
  }

  function selectPrev() {
    const indices = selectableIndices()
    if (indices.length === 0) {
      state.value.selectedIndex = -1
      return
    }
    cancelPendingUpdate()
    const position = indices.indexOf(state.value.selectedIndex)
    state.value.selectedIndex = position < 0
      ? indices[indices.length - 1]
      : indices[(position - 1 + indices.length) % indices.length]
  }

  function getSelectedItem(): SuggestionItem | null {
    if (state.value.items.length === 0 || state.value.selectedIndex < 0) return null
    return state.value.items[state.value.selectedIndex]
  }

  function clearAITimeout() {
    if (aiTimeoutTimer) {
      clearTimeout(aiTimeoutTimer)
      aiTimeoutTimer = null
    }
  }

  function cancelBackendAIRequest(sessionId: string) {
    if (sessionId) void cancelChatSession(sessionId).catch(() => {})
  }

  function cancelAISuggestion() {
    aiGeneration++
    clearAITimeout()
    const sessionId = activeAISessionId
    activeAISessionId = ''
    cancelBackendAIRequest(sessionId)
    state.value.loading = false
    const selected = getSelectedItem()
    state.value.items = state.value.items.filter(item => !isAIItem(item))
    state.value.selectedIndex = selected ? state.value.items.indexOf(selected) : -1
    if (state.value.items.length === 0) state.value.visible = false
  }

  function close() {
    if (debounceTimer) {
      clearTimeout(debounceTimer)
      debounceTimer = null
    }
    cancelAISuggestion()
    state.value.visible = false
    state.value.items = []
    state.value.selectedIndex = -1
  }

  function suppress() {
    suppressedUntilNextCommand = true
    close()
  }

  function resetSuppress() {
    suppressedUntilNextCommand = false
  }

  function isVisible(): boolean {
    return state.value.visible
  }

  // R3：历史命令清空（含磁盘文件与旧脏数据）。
  function clearHistory() {
    historyCache.clear()
    state.value.items = []
    state.value.visible = false
    saveHistory([])
  }

  return {
    state,
    historyEntries,
    loadHistory,
    loadShellHistory,
    addHistoryCommand,
    removeHistoryCommandById,
    removeHistoryCommandsById,
    updateSuggestions,
    generateAISuggestion,
    selectNext,
    selectPrev,
    getSelectedItem,
    cancelAISuggestion,
    close,
    suppress,
    isVisible,
    resetSuppress,
    clearHistory,
  }
}
