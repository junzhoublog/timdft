<template>
  <div class="nop">
    <div class="nop-bar">
      <label>目标<input v-model="target" class="nop-inp wide" placeholder="请输入目标主机" :disabled="running" @keyup.enter="start" /></label>
      <label>范围
        <select v-model="rangeKey" class="nop-inp" style="max-width:190px;flex:0 0 auto" :disabled="running" @change="onRange">
          <option v-for="r in ranges" :key="r.key" :value="r.key">{{ r.label }}</option>
        </select>
      </label>
      <label>端口<input v-model="ports" class="nop-inp" placeholder="自定义起止或列表" :disabled="running || rangeKey !== 'custom'" /></label>
      <label>线程<input v-model.number="threads" type="number" class="nop-inp num" :disabled="running" /></label>
      <label>超时(ms)<input v-model.number="timeout" type="number" class="nop-inp num" :disabled="running" /></label>
      <button class="nop-btn ghost" :disabled="running" @click="clear">清空</button>
      <button class="nop-btn ghost" :disabled="!state" @click="exportReport">导出</button>
      <button v-if="running" class="nop-btn ghost" @click="stop">停止</button>
      <button v-else class="nop-btn" @click="start">开始扫描</button>
    </div>
    <div class="nop-muted">{{ rangeHint }}<span v-if="rangeKey === 'full'"> 全端口扫描约 65535 个口，可能耗时很长。</span></div>

    <div v-if="error" class="nop-err">{{ error }}</div>
    <template v-if="state">
      <div class="nop-verdict" :class="state.running ? 'neutral' : state.openCount ? 'good' : 'warn'">
        目标：{{ state.target }} · 范围 {{ state.range }} · 开放 {{ state.openCount }}/{{ state.scanned }} · 耗时 {{ (state.elapsedMs / 1000).toFixed(1) }}s{{ state.stopped ? ' · 已停止' : '' }}
      </div>
      <div class="nop-progress"><i :style="{ width: pct + '%' }"></i></div>
      <div class="nop-kpis">
        <div class="nop-kpi"><span>进度</span><b>{{ state.scanned }}/{{ state.total }}</b></div>
        <div class="nop-kpi"><span>开放</span><b class="ok">{{ state.openCount }}</b></div>
        <div class="nop-kpi"><span>高风险</span><b :class="state.highRisk ? 'bad' : ''">{{ state.highRisk }}</b></div>
        <div class="nop-kpi"><span>中风险</span><b :class="state.midRisk ? 'warn' : ''">{{ state.midRisk }}</b></div>
        <div class="nop-kpi"><span>耗时</span><b>{{ (state.elapsedMs / 1000).toFixed(1) }}<small style="font-size:10px"> s</small></b></div>
      </div>

      <div class="nop-bar">
        <span class="nop-muted">筛选</span>
        <button v-for="c in cats" :key="c" class="nop-chip" :class="{ active: filter === c }" @click="filter = c">{{ c }}</button>
        <span class="nop-muted">当前开放 {{ shown.length }}</span>
      </div>

      <div class="nop-grid">
        <div class="nop-panel">
          <div class="nop-title">服务分类</div>
          <svg v-if="catBars.length" viewBox="0 0 300 110" class="nop-bars">
            <line x1="20" y1="90" x2="295" y2="90" stroke="currentColor" stroke-opacity=".3" />
            <g v-for="(b, i) in catBars" :key="i">
              <rect :x="26 + i * 38" :y="90 - b.h" width="26" :height="b.h" fill="currentColor" fill-opacity=".65" />
              <text :x="39 + i * 38" y="100" font-size="7" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ b.label }}</text>
              <text :x="39 + i * 38" :y="86 - b.h" font-size="8" text-anchor="middle" fill="currentColor">{{ b.count }}</text>
            </g>
          </svg>
          <div v-else class="nop-muted">暂无</div>
        </div>
        <div class="nop-panel">
          <div class="nop-title">时延（当前筛选）</div>
          <svg v-if="latBars.length" viewBox="0 0 300 110" class="nop-bars">
            <line x1="20" y1="90" x2="295" y2="90" stroke="currentColor" stroke-opacity=".3" />
            <g v-for="(b, i) in latBars" :key="i">
              <rect :x="24 + i * 24" :y="90 - b.h" width="16" :height="b.h" fill="currentColor" :fill-opacity="b.risk === '高' ? '.85' : '.5'" />
              <text :x="32 + i * 24" y="100" font-size="6" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ b.port }}</text>
            </g>
          </svg>
          <div v-else class="nop-muted">暂无</div>
        </div>
      </div>

      <div class="nop-panel">
        <div class="nop-title">服务识别 · 点击查看 Banner</div>
        <div class="nop-cards" v-if="shown.length">
          <div v-for="p in shown" :key="p.port" class="nop-card" :class="{ active: sel === p.port }" @click="sel = p.port">
            <b>{{ p.port }} · {{ p.service }}</b>
            <div>{{ p.category }} · <span :class="p.risk === '高' ? 'bad' : p.risk === '中' ? 'warn' : 'ok'">{{ p.risk }}风险</span></div>
            <div class="nop-muted">{{ p.latencyMs.toFixed(1) }} ms</div>
          </div>
        </div>
        <div v-else class="nop-muted">扫描中，发现开放端口后实时展示…</div>
      </div>

      <div class="nop-panel">
        <div class="nop-title">端口详情</div>
        <template v-if="selected">
          <table class="nop-tbl">
            <tr><th>端口</th><th>服务</th><th>分类</th><th>风险</th><th>时延 ms</th></tr>
            <tr><td>{{ selected.port }}</td><td>{{ selected.service }}</td><td>{{ selected.category }}</td><td>{{ selected.risk }}</td><td>{{ selected.latencyMs.toFixed(1) }}</td></tr>
          </table>
          <div class="nop-title" style="margin-top:10px">识别说明</div>
          <pre class="nop-log">{{ selected.banner || selected.note || '（无明文 Banner / TLS 端口）' }}</pre>
        </template>
        <div v-else class="nop-muted">选择左侧服务卡片</div>
      </div>

      <div class="nop-panel nop-scroll">
        <div class="nop-title">开放端口明细 · {{ shown.length }}</div>
        <table class="nop-tbl">
          <tr><th>端口</th><th>服务</th><th>分类</th><th>风险</th><th>时延 ms</th><th>说明</th></tr>
          <tr v-for="p in shown" :key="p.port">
            <td>{{ p.port }}</td><td>{{ p.service }}</td><td>{{ p.category }}</td>
            <td :class="p.risk === '高' ? 'bad' : p.risk === '中' ? 'warn' : 'ok'">{{ p.risk }}</td>
            <td>{{ p.latencyMs.toFixed(1) }}</td>
            <td class="nop-muted">{{ p.note || shortBanner(p.banner) }}</td>
          </tr>
          <tr v-if="!shown.length"><td colspan="6" class="nop-muted">开始扫描后显示服务卡片</td></tr>
        </table>
      </div>
    </template>
    <div v-else-if="!running" class="nop-muted">输入目标后点击开始扫描</div>

    <div class="nop-panel">
      <div class="nop-title">实时日志</div>
      <pre class="nop-log" ref="logEl">{{ (state?.lines || []).join('\n') || '等待…' }}</pre>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref } from 'vue'
import { NetopsPortScanStart, NetopsPortScanStatus, NetopsPortScanStop } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'
import './netops.css'

const ranges = [
  { key: 'normal', label: '常规 (1-1024)', hint: 'Well-known 端口段，日常排查首选' },
  { key: 'common', label: '常用 (1-1000)', hint: '常用端口连续段扫描' },
  { key: 'quick', label: '快速 (关键口)', hint: '运维高频离散口，省时省力' },
  { key: 'full', label: '全端口 (1-65535)', hint: '完整扫描，耗时较长' },
  { key: 'custom', label: '自定义', hint: '手动指定起止端口或列表' },
]
const cats = ['全部', '远程', '数据库', '邮件', '文件', '缓存', '物联', '其他']
const target = ref('192.168.0.1')
const rangeKey = ref('quick')
const ports = ref('')
const threads = ref(64)
const timeout = ref(1200)
const running = ref(false)
const error = ref('')
const jobId = ref('')
const state = ref<any>(null)
const filter = ref('全部')
const sel = ref<number | null>(null)
const logEl = ref<HTMLElement | null>(null)
let timer: any = null
let grace = 0

const rangeHint = computed(() => ranges.find(r => r.key === rangeKey.value)?.hint || '')
const pct = computed(() => (state.value?.total ? Math.round(100 * state.value.scanned / state.value.total) : 0))
const shown = computed(() => {
  const list = state.value?.ports || []
  return filter.value === '全部' ? list : list.filter((p: any) => p.category === filter.value)
})
const selected = computed(() => (state.value?.ports || []).find((p: any) => p.port === sel.value) || null)
const catBars = computed(() => {
  const m = new Map<string, number>()
  for (const p of state.value?.ports || []) m.set(p.category, (m.get(p.category) || 0) + 1)
  const list = [...m.entries()].map(([label, count]) => ({ label, count })).sort((a, b) => b.count - a.count).slice(0, 7)
  const max = Math.max(1, ...list.map(x => x.count))
  return list.map(x => ({ ...x, h: Math.max(2, Math.round(70 * x.count / max)) }))
})
const latBars = computed(() => {
  const list = shown.value.slice(0, 11)
  const max = Math.max(1, ...list.map((p: any) => p.latencyMs))
  return list.map((p: any) => ({ port: p.port, risk: p.risk, h: Math.max(2, Math.round(70 * p.latencyMs / max)) }))
})
const shortBanner = (b: string) => {
  if (!b) return '—'
  const s = b.replace(/\s+/g, ' ')
  return s.length > 48 ? s.slice(0, 48) + '…' : s
}
function onRange() { if (rangeKey.value !== 'custom') ports.value = '' }

async function poll() {
  if (!jobId.value) return
  try {
    const st = await NetopsPortScanStatus(jobId.value)
    state.value = st
    running.value = !!st.running
    if (sel.value === null && st.ports?.length) sel.value = st.ports[0].port
    await nextTick()
    if (logEl.value) logEl.value.scrollTop = logEl.value.scrollHeight
    if (!st.running) { grace++; if (grace > 2) stopPolling() }
  } catch (e: any) {
    error.value = e?.message || String(e)
    stopPolling()
  }
}
function stopPolling() { if (timer) { clearInterval(timer); timer = null } running.value = false }
async function start() {
  if (!target.value.trim()) { error.value = '请输入目标主机'; return }
  if (rangeKey.value === 'full' && !confirm('全端口扫描约 65535 个口，可能耗时很长，确定继续？')) return
  clear()
  error.value = ''
  grace = 0
  const spec = rangeKey.value === 'custom' ? (ports.value.trim() || 'quick') : rangeKey.value
  try {
    jobId.value = await NetopsPortScanStart(target.value.trim(), spec, threads.value, timeout.value)
    running.value = true
    timer = setInterval(poll, 600)
    poll()
  } catch (e: any) { error.value = e?.message || String(e) }
}
function stop() { if (jobId.value) NetopsPortScanStop(jobId.value) }
function clear() {
  stopPolling()
  if (jobId.value) NetopsPortScanStop(jobId.value)
  jobId.value = ''
  state.value = null
  sel.value = null
  grace = 0
}
function exportReport() {
  const st = state.value
  if (!st) return
  const rows = (st.ports || []).map((p: any) => `${p.port}\t${p.service}\t${p.category}\t${p.risk}\t${p.latencyMs.toFixed(1)}\t${p.note || p.banner || ''}`).join('\n')
  downloadText(`端口扫描-${stamp()}.txt`,
    `目标：${st.target} · 范围 ${st.range}\n开放 ${st.openCount}/${st.scanned} · 高风险 ${st.highRisk} · 中风险 ${st.midRisk} · 耗时 ${(st.elapsedMs / 1000).toFixed(1)}s\n\n端口\t服务\t分类\t风险\t时延ms\t说明\n${rows}\n\n${(st.lines || []).join('\n')}`)
}
onUnmounted(() => { stopPolling(); if (jobId.value) NetopsPortScanStop(jobId.value) })
</script>