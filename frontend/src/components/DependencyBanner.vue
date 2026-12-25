<template>
  <div v-if="missing.length" class="dep-banner">
    <div class="dep-head">
      <svg class="dep-icon" viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z" /><path d="M12 9v4" /><path d="M12 17h.01" /></svg>
      <span class="dep-head-title">{{ t('deps.title') }}</span>
      <span class="dep-head-actions">
        <el-button size="small" text :loading="loading" @click="refresh">{{ t('deps.recheck') }}</el-button>
        <el-button size="small" text @click="collapsed = !collapsed">{{ collapsed ? t('deps.expand') : t('deps.collapse') }}</el-button>
      </span>
    </div>
    <div v-if="!collapsed" class="dep-body">
      <div v-for="m in missing" :key="m.key" class="dep-item">
        <div class="dep-item-title">{{ t('deps.' + m.key) }}</div>
        <div class="dep-item-hint">{{ t('deps.' + m.key + 'Hint') }}</div>
        <div class="dep-item-links">
          <a v-for="l in linksFor(m.key)" :key="l.url" :href="l.url" target="_blank" rel="noopener noreferrer">{{ l.label }}</a>
        </div>
        <div v-if="m.detail" class="dep-item-detail">{{ m.detail }}</div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from '../i18n'
import { GetDependencyStatus } from '../../bindings/github.com/junzhoublog/timdft/app'

const props = withDefaults(defineProps<{ scope?: 'browser' | 'mcp' }>(), { scope: 'browser' })
const { t } = useI18n()
const items = ref<{ key: string; ok: boolean; detail?: string }[]>([])
const loading = ref(false)
const collapsed = ref(false)

const SCOPE_KEYS: Record<string, string[]> = {
  browser: ['webview2', 'browser', 'playwright', 'node'],
  mcp: ['node', 'playwright', 'wireshark'],
}
const missing = computed(() => items.value.filter(i => !i.ok && SCOPE_KEYS[props.scope].includes(i.key)))

async function refresh() {
  loading.value = true
  try {
    const st = await GetDependencyStatus()
    items.value = st?.items || []
  } catch {
    items.value = []
  } finally {
    loading.value = false
  }
}

function linksFor(key: string): { url: string; label: string }[] {
  switch (key) {
    case 'node':
      return [{ url: 'https://nodejs.org/zh-cn', label: t('deps.linkNode') }]
    case 'playwright':
      return [
        { url: 'https://www.npmjs.com/package/@playwright/mcp', label: t('deps.linkPlaywright') },
        { url: 'https://npmmirror.com/', label: t('deps.linkMirror') },
      ]
    case 'browser':
      return [
        { url: 'https://www.microsoft.com/zh-cn/edge', label: t('deps.linkEdge') },
        { url: 'https://www.google.cn/chrome/', label: t('deps.linkChrome') },
      ]
    case 'webview2':
      return [{ url: 'https://developer.microsoft.com/zh-cn/microsoft-edge/webview2/', label: t('deps.linkWebView2') }]
    case 'wireshark':
      return [
        { url: 'https://www.wireshark.org/download.html', label: t('deps.linkWireshark') },
        { url: 'https://npcap.com/#download', label: t('deps.linkNpcap') },
      ]
    default:
      return []
  }
}

onMounted(refresh)
defineExpose({ refresh })
</script>

<style scoped>
.dep-banner { border: 1px solid var(--el-color-warning-light-5); background: var(--el-color-warning-light-9); border-radius: 6px; padding: 8px 12px; margin: 0 0 10px; color: var(--el-text-color-primary); }
.dep-head { display: flex; align-items: center; gap: 8px; }
.dep-icon { color: var(--el-color-warning); flex: none; }
.dep-head-title { font-weight: 600; font-size: 13px; }
.dep-head-actions { margin-left: auto; display: flex; gap: 4px; }
.dep-body { margin-top: 6px; display: flex; flex-direction: column; gap: 8px; }
.dep-item { border-top: 1px dashed var(--el-color-warning-light-5); padding-top: 6px; }
.dep-item:first-child { border-top: none; padding-top: 0; }
.dep-item-title { font-weight: 600; font-size: 13px; }
.dep-item-hint { font-size: 12px; color: var(--el-text-color-regular); margin: 2px 0; }
.dep-item-links { display: flex; flex-wrap: wrap; gap: 10px; }
.dep-item-links a { font-size: 12px; color: var(--el-color-primary); text-decoration: none; }
.dep-item-links a:hover { text-decoration: underline; }
.dep-item-detail { font-size: 11px; color: var(--el-text-color-secondary); margin-top: 2px; word-break: break-all; }
</style>