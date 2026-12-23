<template>
  <div class="browser-tab">
    <DependencyBanner scope="browser" />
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

    <!-- Reserved area: a native WebView2 child control (main-thread STA) is
         placed over it by the backend: smooth + full CDP/Playwright. -->
    <div ref="nativeAreaRef" class="browser-native-area">
      <img v-if="snapshotUrl" :src="snapshotUrl" class="browser-snapshot" alt="" />
    </div>

    <div class="browser-footnote">{{ t('browser.webviewNote') }}</div>
  </div>
</template>

<script setup lang="ts">
import { onActivated, onBeforeUnmount, onDeactivated, onMounted, ref, watch } from 'vue'
import { useI18n } from '../i18n'
import {
  CreateSession,
  EmbeddedWebviewAttach,
  EmbeddedWebviewRect,
  EmbeddedWebviewNavigate,
  EmbeddedWebviewShow,
  EmbeddedWebviewSnapshot,
  EmbeddedWebviewDestroy,
} from '../../bindings/github.com/junzhoublog/timdft/app'
import { usePanelStore } from '../stores/panelStore'
import DependencyBanner from './DependencyBanner.vue'
import { nativeOverlayOpen } from '../utils/nativeOverlay'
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
const nativeAreaRef = ref<HTMLElement | null>(null)
const snapshotUrl = ref('')
let attached = false
let active = true
let resizeObserver: ResizeObserver | null = null
let overlayGen = 0
let lastSnap = 0

// The native WebView2 child paints above the main webview, so any HTML
// overlay (header menu / dialogs / poppers) would appear behind it. Hide the
// child while an overlay is open and restore it when the overlay closes.
function applyVisibility() {
  if (attached) EmbeddedWebviewShow(props.panelId, active && !nativeOverlayOpen.value).catch(() => {})
}
// Freeze-frame: while a main-webview overlay is open, show a snapshot of the
// page in the browser area (content stays visible under the overlay) and hide
// the native child; restore the live child when the overlay closes.
watch(nativeOverlayOpen, async (open) => {
  const gen = ++overlayGen
  if (open && attached && active) {
    // Debounce repeated captures on rapid overlay toggles (submenu hover):
    // reuse the last snapshot within 300ms; keep the latest generation only.
    const now = Date.now()
    if (!snapshotUrl.value || now - lastSnap > 300) {
      const url = await EmbeddedWebviewSnapshot(props.panelId).catch(() => '')
      if (gen !== overlayGen) return
      snapshotUrl.value = url
      lastSnap = now
    }
    applyVisibility()
  } else if (!open) {
    // Restore the live child first and keep the snapshot underneath until the
    // child has repainted, then drop it (avoids a blank flash on restore).
    applyVisibility()
    await new Promise(r => setTimeout(r, 120))
    if (gen === overlayGen) snapshotUrl.value = ''
  } else {
    applyVisibility()
  }
})

function normalize(raw: string): string {
  const s = (raw || '').trim()
  if (!s) return ''
  if (/^https?:\/\//i.test(s)) return s
  return 'http://' + s
}

function rect() {
  const el = nativeAreaRef.value
  if (!el) return null
  const r = el.getBoundingClientRect()
  if (r.width < 2 || r.height < 2) return null
  const dpr = window.devicePixelRatio || 1
  return { x: Math.round(r.left * dpr), y: Math.round(r.top * dpr), w: Math.round(r.width * dpr), h: Math.round(r.height * dpr) }
}

async function attach() {
  const r = rect()
  if (!r) return
  try {
    const id = await EmbeddedWebviewAttach(props.panelId, r.x, r.y, r.w, r.h, normalize(addr.value))
    attached = true
    if (id) {
      panelStore.bindSession(props.panelId, id)
      sessionStore.initSession(id)
      panelStore.updateStatus(props.panelId, 'connected')
    }
    applyVisibility()
  } catch { /* WebView2 unavailable */ }
}

function syncRect() {
  if (!attached) return
  const r = rect()
  if (r) EmbeddedWebviewRect(props.panelId, r.x, r.y, r.w, r.h).catch(() => {})
}

function go() {
  const url = normalize(addr.value)
  if (!url) return
  if (!attached) { attach(); return }
  EmbeddedWebviewNavigate(props.panelId, url).catch(() => {})
}

function reload() {
  if (attached && addr.value) EmbeddedWebviewNavigate(props.panelId, normalize(addr.value)).catch(() => {})
}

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

onMounted(() => {
  attach()
  const el = nativeAreaRef.value
  if (el && typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => syncRect())
    resizeObserver.observe(el)
  }
  window.addEventListener('resize', syncRect)
})

onActivated(() => {
  active = true
  if (attached) applyVisibility()
  else attach()
  syncRect()
})

onDeactivated(() => {
  active = false
  applyVisibility()
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', syncRect)
  if (resizeObserver) resizeObserver.disconnect()
  if (attached) EmbeddedWebviewDestroy(props.panelId).catch(() => {})
})
</script>

<style scoped>
.browser-tab { display: flex; flex-direction: column; height: 100%; min-height: 0; }
.browser-toolbar {
  display: flex; align-items: center; gap: 8px; flex: 0 0 auto;
  padding: 5px 10px; border-bottom: 1px solid var(--el-border-color, rgba(127,127,127,0.25));
  font-size: 12px; min-width: 0;
}
.browser-toolbar-icon { flex: 0 0 auto; opacity: 0.75; }
.browser-addr {
  flex: 1; min-width: 0; height: 26px; padding: 0 8px;
  border: 1px solid var(--el-border-color, rgba(127,127,127,0.35)); border-radius: 4px;
  background: var(--el-fill-color-blank, transparent); color: inherit;
  font-family: 'JetBrains Mono', Consolas, monospace; font-size: 12px; outline: none;
}
.browser-addr:focus { border-color: var(--el-color-primary, #409eff); }
.browser-toolbar-actions { display: flex; align-items: center; gap: 6px; flex: 0 0 auto; }
.browser-native-area { flex: 1; min-height: 0; width: 100%; background: transparent; position: relative; }
.browser-snapshot { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: fill; pointer-events: none; }
.browser-footnote {
  flex: 0 0 auto; padding: 3px 10px; font-size: 11px; opacity: 0.55;
  border-top: 1px solid var(--el-border-color, rgba(127,127,127,0.15));
}
</style>