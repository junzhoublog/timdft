<template>
  <div class="browser-tab">
    <div class="browser-toolbar">
      <svg class="browser-toolbar-icon" viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <circle cx="12" cy="12" r="9" />
        <path d="M3 12h18" />
        <path d="M12 3a15 15 0 0 1 0 18a15 15 0 0 1 0-18" />
      </svg>
      <input
        v-model="addr"
        class="browser-addr"
        :placeholder="t('browser.addrPlaceholder')"
        spellcheck="false"
        @keydown.enter.prevent="go"
      />
      <div class="browser-toolbar-actions">
        <el-button size="small" @click="go">{{ t('browser.go') }}</el-button>
        <el-button size="small" @click="reload">{{ t('browser.reload') }}</el-button>
        <el-button size="small" @click="openExternal">{{ t('browser.standalone') }}</el-button>
      </div>
    </div>

    <iframe
      :key="iframeKey"
      :src="iframeSrc || 'about:blank'"
      class="browser-frame"
      frameborder="0"
      allow="clipboard-read; clipboard-write; fullscreen"
    ></iframe>

    <div class="browser-footnote">{{ t('browser.framingNote') }}</div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from '../i18n'
import { CreateSession, RegisterEmbeddedBrowser } from '../../bindings/github.com/junzhoublog/timdft/app'
import { usePanelStore } from '../stores/panelStore'
import { useSessionStore } from '../stores/sessionStore'
import type { ConnectionConfig } from '../types/session'

const props = defineProps<{
  panelId: string
  config: ConnectionConfig | null
  sessionId: string | null
}>()

const { t } = useI18n()
const panelStore = usePanelStore()
const sessionStore = useSessionStore()

const addr = ref(props.config?.host || '')
const loaded = ref(props.config?.host || '')
const iframeKey = ref(0)

// The embedded browser is an iframe inside the TIMDFT WebView2 — the same
// DOM-rendered path that makes local terminals smooth (no cross-process
// window, no re-parenting, no deadlock).
const iframeSrc = computed(() => normalize(loaded.value))

function normalize(raw: string): string {
  const s = (raw || '').trim()
  if (!s) return ''
  if (/^https?:\/\//i.test(s)) return s
  return 'http://' + s
}

function go() {
  loaded.value = addr.value
  iframeKey.value++
}

function reload() {
  iframeKey.value++
}

// Open a real controllable browser window (CDP) for pages that refuse to be
// framed, or when a separate external browser is preferred.
async function openExternal() {
  if (!props.config) return
  const cfg = { ...props.config, host: normalize(addr.value || props.config.host) }
  try {
    const info = await CreateSession('browser', cfg)
    panelStore.bindSession(props.panelId, info.id)
    sessionStore.initSession(info.id)
    panelStore.updateStatus(props.panelId, 'connected')
  } catch {
    panelStore.updateStatus(props.panelId, 'error')
  }
}

// Register the embedded iframe as a CDP-attached browser session so the
// built-in AI / MCP browser_* tools can drive the in-tab device page directly.
onMounted(async () => {
  try {
    const id = await RegisterEmbeddedBrowser()
    if (id) {
      panelStore.bindSession(props.panelId, id)
      sessionStore.initSession(id)
      panelStore.updateStatus(props.panelId, 'connected')
    }
  } catch { /* CDP unavailable: iframe still usable by human */ }
})
</script>

<style scoped>
.browser-tab {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
}
.browser-toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 0 0 auto;
  padding: 5px 10px;
  border-bottom: 1px solid var(--el-border-color, rgba(127, 127, 127, 0.25));
  font-size: 12px;
  min-width: 0;
}
.browser-toolbar-icon { flex: 0 0 auto; opacity: 0.75; }
.browser-addr {
  flex: 1;
  min-width: 0;
  height: 26px;
  padding: 0 8px;
  border: 1px solid var(--el-border-color, rgba(127, 127, 127, 0.35));
  border-radius: 4px;
  background: var(--el-fill-color-blank, transparent);
  color: inherit;
  font-family: 'JetBrains Mono', Consolas, monospace;
  font-size: 12px;
  outline: none;
}
.browser-addr:focus { border-color: var(--el-color-primary, #409eff); }
.browser-toolbar-actions { display: flex; align-items: center; gap: 6px; flex: 0 0 auto; }
.browser-frame {
  flex: 1;
  min-height: 0;
  width: 100%;
  border: 0;
  background: #fff;
}
.browser-card-wrap {
  display: flex;
  align-items: center;
  justify-content: center;
  flex: 1;
  padding: 24px;
}
.browser-card {
  max-width: 520px;
  text-align: center;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}
.browser-card-icon { opacity: 0.75; }
.browser-card-title { margin: 0; font-size: 18px; font-weight: 600; }
.browser-card-hint { margin: 0; font-size: 13px; opacity: 0.7; line-height: 1.6; }
.browser-footnote {
  flex: 0 0 auto;
  padding: 3px 10px;
  font-size: 11px;
  opacity: 0.55;
  border-top: 1px solid var(--el-border-color, rgba(127, 127, 127, 0.15));
}
</style>