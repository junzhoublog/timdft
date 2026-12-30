import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({
  chat: vi.fn(),
  cancelChatSession: vi.fn(),
  saveHistory: vi.fn(),
  loadHistory: vi.fn(),
  loadShellHistory: vi.fn(),
}))

vi.mock('../services/llm', () => ({ chat: mocks.chat, cancelChatSession: mocks.cancelChatSession }))
vi.mock('../../bindings/github.com/junzhoublog/timdft/app', () => ({
  SaveTerminalHistory: mocks.saveHistory,
  LoadTerminalHistory: mocks.loadHistory,
  LoadShellHistory: mocks.loadShellHistory,
}))
vi.mock('../stores/quickCommandStore', () => ({
  useQuickCommandStore: () => ({ loaded: true, commands: [], load: vi.fn() }),
}))
vi.mock('../i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

import { useSuggestions } from './useSuggestions'

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason?: unknown) => void
  const promise = new Promise<T>((res, rej) => { resolve = res; reject = rej })
  return { promise, resolve, reject }
}

describe('terminal suggestions and AI transcription', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    mocks.loadHistory.mockResolvedValue([])
    mocks.loadShellHistory.mockResolvedValue([])
    mocks.saveHistory.mockResolvedValue(undefined)
    mocks.cancelChatSession.mockResolvedValue(undefined)
  })

  afterEach(() => {
    vi.clearAllTimers()
    vi.useRealTimers()
    vi.clearAllMocks()
  })

  it('enables AI only for an explicit true setting', async () => {
    for (const value of [undefined, null, false, true] as any[]) {
      const suggestions = useSuggestions()
      await suggestions.updateSuggestions('git', value)
      await vi.advanceTimersByTimeAsync(150)
      expect(suggestions.state.value.items.some(item => item.type === 'ai-preview')).toBe(value === true)
      suggestions.close()
    }
  })

  it('strips Markdown fences from a successful AI command', async () => {
    const suggestions = useSuggestions()
    suggestions.state.value.items = [{ type: 'ai-preview', label: 'AI', value: '' }]
    mocks.chat.mockImplementationOnce(async ({ onChunk }: any) => { onChunk('```bash\nls -la\n```') })
    await suggestions.generateAISuggestion('ls')
    expect(suggestions.state.value.items).toContainEqual(expect.objectContaining({ type: 'ai-result', value: 'ls -la' }))
    expect(suggestions.state.value.loading).toBe(false)
  })

  it('uses a non-selectable error item for failures', async () => {
    const suggestions = useSuggestions()
    suggestions.state.value.items = [{ type: 'ai-preview', label: 'AI', value: '' }]
    mocks.chat.mockRejectedValueOnce(new Error('offline'))
    await suggestions.generateAISuggestion('ip addr')
    expect(suggestions.state.value.items).toContainEqual(expect.objectContaining({ type: 'ai-error', label: 'terminal.aiTranscribeFailed', value: '' }))
    suggestions.selectNext()
    expect(suggestions.getSelectedItem()).toBeNull()
  })

  it('replaces an empty successful response with an empty-result error', async () => {
    const suggestions = useSuggestions()
    suggestions.state.value.items = [{ type: 'ai-preview', label: 'AI', value: '' }]
    mocks.chat.mockResolvedValueOnce(undefined)
    await suggestions.generateAISuggestion('git')
    expect(suggestions.state.value.items).toContainEqual(expect.objectContaining({ type: 'ai-error', label: 'terminal.aiTranscribeEmpty' }))
    expect(suggestions.state.value.items.some(item => item.label === 'Thinking...')).toBe(false)
  })

  it('skips error items while navigating real suggestions', () => {
    const suggestions = useSuggestions()
    suggestions.state.value.items = [
      { type: 'history', label: 'git status', value: 'git status' },
      { type: 'ai-error', label: 'failed', value: '' },
    ]
    suggestions.selectNext()
    expect(suggestions.getSelectedItem()?.value).toBe('git status')
    suggestions.selectNext()
    expect(suggestions.getSelectedItem()?.value).toBe('git status')
  })

  it('blocks sensitive input without calling the model', async () => {
    const suggestions = useSuggestions()
    suggestions.state.value.items = [{ type: 'ai-preview', label: 'AI', value: '' }]
    await suggestions.generateAISuggestion("curl -H 'Authorization: Bearer secret-value' https://example.com")
    expect(mocks.chat).not.toHaveBeenCalled()
    expect(suggestions.state.value.items).toContainEqual(expect.objectContaining({ type: 'ai-error', label: 'terminal.aiTranscribeSensitive' }))
  })

  it('guards duplicate clicks and gives the request its own session ID', async () => {
    const suggestions = useSuggestions()
    suggestions.state.value.items = [{ type: 'ai-preview', label: 'AI', value: '' }]
    const pending = deferred<void>()
    mocks.chat.mockReturnValueOnce(pending.promise)
    const first = suggestions.generateAISuggestion('git')
    const second = suggestions.generateAISuggestion('git')
    expect(mocks.chat).toHaveBeenCalledTimes(1)
    expect(mocks.chat.mock.calls[0][0].sessionId).toMatch(/^terminal-transcription-/)
    pending.resolve()
    await Promise.all([first, second])
  })

  it('cancels on close and ignores late chunks and completion', async () => {
    const suggestions = useSuggestions()
    suggestions.state.value.items = [{ type: 'ai-preview', label: 'AI', value: '' }]
    const pending = deferred<void>()
    let options: any
    mocks.chat.mockImplementationOnce((value: any) => { options = value; return pending.promise })
    const request = suggestions.generateAISuggestion('git')
    suggestions.close()
    expect(mocks.cancelChatSession).toHaveBeenCalledWith(options.sessionId)
    options.onChunk('git status')
    pending.resolve()
    await request
    expect(suggestions.state.value.items).toEqual([])
    expect(suggestions.state.value.loading).toBe(false)
  })

  it('cancels the backend request on timeout and exposes an error state', async () => {
    const suggestions = useSuggestions()
    suggestions.state.value.items = [{ type: 'ai-preview', label: 'AI', value: '' }]
    const pending = deferred<void>()
    mocks.chat.mockReturnValueOnce(pending.promise)
    const request = suggestions.generateAISuggestion('git')
    const sessionId = mocks.chat.mock.calls[0][0].sessionId
    await vi.advanceTimersByTimeAsync(25000)
    await request
    expect(mocks.cancelChatSession).toHaveBeenCalledWith(sessionId)
    expect(suggestions.state.value.items).toContainEqual(expect.objectContaining({ type: 'ai-error', label: 'terminal.aiTranscribeTimeout' }))
    expect(suggestions.state.value.loading).toBe(false)
    pending.resolve()
    await pending.promise
  })

  it('can remove AI items without discarding history candidates', () => {
    const suggestions = useSuggestions()
    const history = { type: 'history' as const, label: 'git status', value: 'git status' }
    suggestions.state.value.items = [history, { type: 'ai-preview', label: 'AI', value: '' }]
    suggestions.state.value.visible = true
    suggestions.cancelAISuggestion()
    expect(suggestions.state.value.items).toEqual([history])
    expect(suggestions.state.value.visible).toBe(true)
  })
})
