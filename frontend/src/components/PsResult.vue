<template>
  <div class="psr">
    <div v-if="result && result.error" class="verdict bad">{{ result.error }}</div>
    <div v-if="verdict" class="verdict" :class="verdictClass">{{ verdict }}</div>

    <div v-if="numKv.length" class="psr-kpis">
      <div v-for="k in numKv.slice(0, 6)" :key="k.key" class="kpi"><span>{{ k.key }}</span><b>{{ k.val }}</b></div>
    </div>

    <div v-if="numKv.length" class="panel">
      <div class="panel-title">数值指标</div>
      <svg viewBox="0 0 300 90" class="bars">
        <line x1="20" y1="80" x2="295" y2="80" stroke="currentColor" stroke-opacity=".3" />
        <g v-for="(b, i) in barKv" :key="b.key">
          <rect :x="24 + i * 26" :y="80 - b.h" width="16" :height="b.h" fill="currentColor" fill-opacity=".65" />
          <text :x="32 + i * 26" y="88" font-size="6" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ short(b.key) }}</text>
        </g>
      </svg>
    </div>

    <div class="panel">
      <div class="panel-title">明细（key = value）</div>
      <table class="tbl">
        <tr v-for="(v, k) in result.kv" :key="k"><td class="k">{{ k }}</td><td>{{ v }}</td></tr>
      </table>
    </div>

    <div class="panel">
      <div class="panel-title">原始输出</div>
      <pre class="log">{{ result.raw || '—' }}</pre>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
const props = defineProps<{ action: string; result: any }>()

const kv = computed(() => props.result?.kv || {})
const verdict = computed(() => {
  for (const k of Object.keys(kv.value)) {
    if (/verdict|state|summary|result|判定/.test(k)) return kv.value[k]
  }
  return ''
})
const verdictClass = computed(() => /冲突|冒充|疑似|风暴|环路|私接|异常|fail|error/.test(verdict.value) ? 'bad' : /未发现|正常|ok|未见/.test(verdict.value) ? 'good' : 'neutral')
const numKv = computed(() => Object.entries(kv.value)
  .filter(([, v]) => v !== '' && !Number.isNaN(parseFloat(String(v))) && /^-?[\d.]+$/.test(String(v).trim()))
  .map(([key, v]) => ({ key, val: String(v), num: parseFloat(String(v)) })))
const barKv = computed(() => {
  const list = numKv.value.slice(0, 10)
  const max = Math.max(1, ...list.map(k => Math.abs(k.num)))
  return list.map(k => ({ key: k.key, h: Math.max(2, Math.round(70 * Math.abs(k.num) / max)) }))
})
const short = (k: string) => k.length > 8 ? k.slice(0, 7) + '…' : k
</script>

<style scoped>
.psr { display: flex; flex-direction: column; gap: 12px; }
.verdict { padding: 10px 14px; border-radius: 8px; font-size: 13px; font-weight: 600; border: 1px solid; }
.verdict.good { color: var(--el-color-success, #10b981); border-color: var(--el-color-success, #10b981); background: var(--el-color-success-light-9, rgba(16,185,129,.1)); }
.verdict.bad { color: var(--el-color-danger, #ef4444); border-color: var(--el-color-danger, #ef4444); background: var(--el-color-danger-light-9, rgba(239,68,68,.1)); }
.verdict.neutral { color: inherit; border-color: var(--el-border-color, rgba(127,127,127,.35)); }
.psr-kpis { display: grid; grid-template-columns: repeat(auto-fit, minmax(110px, 1fr)); gap: 10px; }
.kpi { border: 1px solid var(--el-border-color, rgba(127,127,127,.2)); border-radius: 8px; padding: 8px 12px; display: flex; flex-direction: column; }
.kpi span { font-size: 10px; opacity: .6; word-break: break-all; }
.kpi b { font-size: 16px; }
.panel { border: 1px solid var(--el-border-color, rgba(127,127,127,.2)); border-radius: 8px; padding: 12px; }
.panel-title { font-size: 12px; font-weight: 600; opacity: .8; margin-bottom: 8px; }
.bars { width: 100%; color: var(--el-color-primary, #10b981); }
.tbl { border-collapse: collapse; width: 100%; font-size: 12px; }
.tbl td { padding: 4px 10px; border-bottom: 1px solid var(--el-border-color, rgba(127,127,127,.15)); vertical-align: top; }
.tbl td.k { opacity: .6; white-space: nowrap; }
.log { max-height: 240px; overflow-y: auto; font-size: 11px; opacity: .8; white-space: pre-wrap; background: var(--el-fill-color, rgba(127,127,127,.08)); border-radius: 6px; padding: 8px; }
</style>