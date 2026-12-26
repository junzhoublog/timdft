<template>
  <div class="tr">
    <!-- 参数卡 -->
    <section class="tr-ctrl">
      <div class="tr-row">
        <label class="tr-field">目标
          <input v-model="target" class="tr-inp grow" placeholder="请输入目标主机" :disabled="running" @keyup.enter="start" />
        </label>
        <label class="tr-field">最大跳数
          <input v-model.number="maxHops" type="number" min="1" max="64" class="tr-inp num" :disabled="running" />
        </label>
        <label class="tr-check"><input v-model="fast" type="checkbox" :disabled="running" /> 快速（tracert -d）</label>
        <div class="tr-actions">
          <button type="button" class="tr-btn ghost" :disabled="running" @click="clear">清空</button>
          <button type="button" class="tr-btn ghost" :disabled="!state" @click="exportReport">导出</button>
          <button v-if="running" type="button" class="tr-btn ghost" @click="stop">停止</button>
          <button v-else type="button" class="tr-btn primary" @click="start">开始追踪</button>
        </div>
      </div>
      <div class="tr-row">
        <button v-for="q in quick" :key="q.ip" type="button" class="tr-chip" :class="{ active: target === q.ip }"
          :aria-pressed="target === q.ip" :disabled="running" @click="target = q.ip">{{ q.label }}</button>
      </div>
      <p v-if="error" class="tr-err" role="alert">{{ error }}</p>
    </section>

    <!-- 状态条：空 / 运行 / 失败 / 到达 / 停止 -->
    <div class="tr-verdict" :class="verdict.cls" aria-live="polite">
      <span class="tr-dot" :class="{ pulse: running }"></span>
      <span>{{ verdict.text }}</span>
    </div>

    <!-- KPI -->
    <section class="tr-metrics">
      <div class="tr-metric"><span>目标 IP</span><b class="mono">{{ state?.targetIp || '—' }}</b></div>
      <div class="tr-metric"><span>已发现跳数</span><b class="mono">{{ hops.length }}</b></div>
      <div class="tr-metric"><span>是否到达</span><b class="mono" :class="reach.cls">{{ reach.text }}</b></div>
      <div class="tr-metric"><span>末跳时延</span><b class="mono">{{ state?.totalMs ? fmt(state.totalMs) + ' ms' : '—' }}</b></div>
    </section>

    <!-- 桌面三列：路径曲线 / 跳点列表 / 原始输出 -->
    <div class="tr-body">
      <section class="tr-card path">
        <div class="tr-sec">路径时延曲线</div>
        <svg v-if="hops.length" class="tr-chart" :viewBox="`0 0 ${W} ${H}`" :width="W" :height="H"
          role="group" aria-label="路径时延曲线，点击跳点查看明细">
          <defs>
            <linearGradient :id="lineGrad" x1="0" y1="0" x2="1" y2="0">
              <stop offset="0" style="stop-color:var(--tr-purple)" />
              <stop offset="1" style="stop-color:var(--tr-cyan)" />
            </linearGradient>
            <linearGradient :id="areaGrad" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0" style="stop-color:var(--tr-cyan);stop-opacity:.26" />
              <stop offset="1" style="stop-color:var(--tr-cyan);stop-opacity:.02" />
            </linearGradient>
          </defs>
          <rect class="tr-plot" :x="L" :y="T" :width="R - L" :height="B - T" rx="4" />
          <g v-for="(t, i) in yTicks" :key="'y' + i">
            <line class="tr-split" :x1="L" :x2="R" :y1="t.y" :y2="t.y" />
            <text class="tr-tick" :x="L - 6" :y="t.y + 3" text-anchor="end">{{ t.label }}</text>
          </g>
          <line class="tr-axis" :x1="L" :x2="R" :y1="B" :y2="B" />
          <line class="tr-axis" :x1="L" :x2="L" :y1="T" :y2="B" />
          <path v-for="(s, i) in segments" :key="'a' + i" :d="s.area" :fill="`url(#${areaGrad})`" />
          <polyline v-for="(s, i) in segments" :key="'l' + i" class="tr-line" :points="s.line" :stroke="`url(#${lineGrad})`" />
          <g v-for="c in cols" :key="c.ttl" class="tr-col" :class="{ on: sel === c.ttl }" role="button" tabindex="0"
            :aria-label="`跳 ${c.ttl}，${c.timeout ? '超时' : c.h.ip || '未知'}，${c.label}，点击查看明细`"
            @click="pick(c.ttl)" @keydown.enter.prevent="pick(c.ttl)" @keydown.space.prevent="pick(c.ttl)">
            <title>跳 {{ c.ttl }} · {{ c.timeout ? '超时' : c.h.ip || '—' }}{{ c.h.geo ? ' · ' + c.h.geo : '' }} · {{ c.label }}</title>
            <rect class="tr-hit" :x="c.hx" :y="T - 14" :width="c.hw" :height="B - T + 36" rx="4" />
            <template v-if="c.timeout">
              <rect class="tr-band" :x="c.x - 7" :y="T" width="14" :height="B - T" />
              <text class="tr-band-t" :x="c.x" :y="T - 5" text-anchor="middle">超时</text>
              <text class="tr-band-t" :x="c.x" :y="B - 6" text-anchor="middle">*</text>
            </template>
            <circle v-if="!c.timeout" class="tr-pt" :cx="c.x" :cy="c.y" r="4.5" :fill="c.color" />
            <circle v-if="sel === c.ttl && !c.timeout" class="tr-ring" :cx="c.x" :cy="c.y" r="8" />
            <text v-if="c.showLab" class="tr-xlab" :class="{ on: sel === c.ttl }" :x="c.x" :y="B + 16" text-anchor="middle">{{ c.ttl }}</text>
          </g>
          <text class="tr-tick" x="10" y="14">ms</text>
          <text class="tr-tick" :x="W - 8" :y="H - 8" text-anchor="end">跳</text>
        </svg>
        <div v-else class="tr-empty">开始后按跳绘制 RTT</div>
      </section>

      <section class="tr-card hops">
        <div class="tr-sec">跳点列表</div>
        <div class="tr-hoplist">
          <button v-for="h in hops" :key="h.ttl" type="button" class="tr-hop" :class="[hopClass(h), { on: sel === h.ttl }]"
            :aria-pressed="sel === h.ttl" @click="pick(h.ttl)">
            <span class="n">{{ h.ttl }}</span>
            <span class="meta">
              <span class="ip">{{ h.timeout ? '超时' : h.ip || '—' }}</span>
              <span v-if="h.geo" class="geo">{{ h.geo }}</span>
            </span>
            <span class="ms">{{ h.timeout || !(h.avgMs > 0) ? '*' : fmt(h.avgMs) + ' ms' }}</span>
          </button>
          <div v-if="!hops.length" class="tr-empty">等待跳点…</div>
        </div>
        <div v-if="selected" class="tr-detail">
          <div>跳 <b>{{ selected.ttl }}</b> · <b>{{ selected.timeout ? '超时' : selected.ip || '—' }}</b><template v-if="selected.hostname"> · {{ selected.hostname }}</template></div>
          <div v-if="selected.geo" class="geo-line">{{ selected.geo }}</div>
          <div v-if="selected.isp || selected.as" class="geo-line">{{ selected.isp || '—' }}<template v-if="selected.as"> · {{ selected.as }}</template></div>
          <div>三次探测(ms)： <template v-for="(r, i) in selProbes" :key="i"><b>{{ r }}</b><span v-if="i < selProbes.length - 1"> / </span></template></div>
        </div>
      </section>

      <section class="tr-card log">
        <div class="tr-sec">原始输出</div>
        <pre ref="logEl" class="tr-log">{{ (state?.lines || []).join('\n') || '等待开始…' }}</pre>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref } from 'vue'
import { NetopsTracertStart, NetopsTracertStatus, NetopsTracertStop } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'

const quick = [
  { label: '阿里 DNS', ip: '223.5.5.5' },
  { label: '腾讯 DNS', ip: '119.29.29.29' },
  { label: '百度', ip: 'www.baidu.com' },
  { label: 'Cloudflare', ip: '1.1.1.1' },
]
const target = ref('223.5.5.5')
const maxHops = ref(30)
const fast = ref(true)
const running = ref(false)
const error = ref('')
const jobId = ref('')
const state = ref<any>(null)
const sel = ref<number | null>(null)
const follow = ref(true)
const logEl = ref<HTMLElement | null>(null)
let timer: any = null
let grace = 0

const hops = computed(() => state.value?.hops || [])
const selected = computed(() => hops.value.find((h: any) => h.ttl === sel.value) || null)
const fmt = (v: any) => (v === undefined || v === null || Number.isNaN(Number(v)) ? '—' : Number(v).toFixed(1))
const probeText = (h: any) => {
  const rs = h.rtts || []
  if (!rs.length) return h.timeout ? '* * *' : '—'
  return rs.map((v: number) => (v < 1 ? '<1' : Math.round(v))).join(' / ')
}
const probes = (h: any) => {
  const rs = h.rtts || []
  if (!rs.length) return h.timeout ? ['*', '*', '*'] : ['—']
  return rs.map((v: number) => (v == null ? '*' : (v < 1 ? '<1' : Math.round(v)) + ' ms'))
}
const selProbes = computed(() => (selected.value ? probes(selected.value) : []))

// 跳点分级（与参考组件一致）：<20ms 优 / <60ms 良 / <120ms 一般 / 更高偏慢 / 超时失败
const validAvg = (h: any) => !h.timeout && Number(h.avgMs) > 0
const hopClass = (h: any) => (!validAvg(h) ? 'bad' : h.avgMs < 20 ? 'ok' : h.avgMs < 60 ? 'good' : h.avgMs < 120 ? 'warn' : 'slow')
const hopColor = (h: any) => ({ bad: 'var(--tr-rose)', ok: 'var(--tr-green)', good: 'var(--tr-cyan)', warn: 'var(--tr-amber)', slow: 'var(--tr-orange)' }[hopClass(h)])

const reach = computed(() => {
  const st = state.value
  if (running.value) return { text: '追踪中', cls: 'run' }
  if (st?.stopped) return { text: '已停止', cls: 'warn' }
  if (st?.reached) return { text: '已到达', cls: 'ok' }
  if (hops.value.length) return { text: '未到达', cls: 'bad' }
  return { text: '—', cls: '' }
})
const verdict = computed(() => {
  const st = state.value
  if (error.value && !st) return { cls: 'bad', text: `启动失败：${error.value}` }
  if (!st) return { cls: 'idle', text: '输入目标后点击开始追踪，逐跳时延与归属地实时绘制' }
  const tail = `${st.hopCount ?? hops.value.length} 跳 · 末跳 ${st.totalMs ? fmt(st.totalMs) + ' ms' : '—'}`
  if (st.running) return { cls: 'run', text: `追踪中 · 目标 ${st.target || target.value} · 已用时 ${((st.elapsedMs || 0) / 1000).toFixed(1)}s · ${tail}` }
  if (st.stopped) return { cls: 'warn', text: `已停止 · ${tail}` }
  if (st.reached) return { cls: 'good', text: `已到达 ${st.targetIp || st.target || ''} · ${tail}` }
  return { cls: 'bad', text: `未到达 · ${tail}` }
})

// SVG 曲线几何（显式 width/height，viewBox 等比缩放）
const W = 640, H = 240, L = 46, R = 624, T = 22, B = 206
let gradSeq = 0
const uid = ++gradSeq
const lineGrad = `tr-line-${uid}`
const areaGrad = `tr-area-${uid}`
const yMax = computed(() => Math.max(10, ...hops.value.filter(validAvg).map((h: any) => Number(h.avgMs))) * 1.3)
const xOf = (i: number) => (hops.value.length > 1 ? L + (i * (R - L)) / (hops.value.length - 1) : (L + R) / 2)
const yOf = (v: number) => B - (Math.min(Math.max(0, v), yMax.value) / yMax.value) * (B - T)
const yTicks = computed(() => [0, 1, 2, 3, 4].map(k => {
  const v = (yMax.value * k) / 4
  return { v, y: yOf(v), label: v >= 10 ? v.toFixed(0) : v.toFixed(1) }
}))
const xStep = computed(() => Math.max(1, Math.ceil(hops.value.length / 16)))
const cols = computed(() => {
  const n = hops.value.length
  const colW = n > 1 ? (R - L) / (n - 1) : R - L
  return hops.value.map((h: any, i: number) => {
    const x = xOf(i)
    const hx = Math.max(8, x - colW / 2)
    return {
      h, ttl: h.ttl, x, y: validAvg(h) ? yOf(Number(h.avgMs)) : B,
      hx, hw: Math.min(W - 8, x + colW / 2) - hx,
      color: hopColor(h), timeout: !!h.timeout,
      label: h.timeout ? '超时' : (validAvg(h) ? fmt(h.avgMs) + ' ms' : '*'),
      showLab: i % xStep.value === 0 || i === n - 1,
    }
  })
})
const segments = computed(() => {
  const out: { line: string; area: string }[] = []
  let cur: string[] = []
  const flush = () => {
    if (cur.length > 1) {
      const first = cur[0].split(',')[0]
      const last = cur[cur.length - 1].split(',')[0]
      out.push({ line: cur.join(' '), area: `M${first},${B} L${cur.join(' L')} L${last},${B} Z` })
    }
    cur = []
  }
  hops.value.forEach((h: any, i: number) => {
    if (!validAvg(h)) { flush(); return }
    cur.push(`${xOf(i).toFixed(1)},${yOf(Number(h.avgMs)).toFixed(1)}`)
  })
  flush()
  return out
})

function pick(ttl: number) {
  sel.value = ttl
  follow.value = false
}

async function poll() {
  if (!jobId.value) return
  try {
    const st = await NetopsTracertStatus(jobId.value)
    state.value = st
    running.value = !!st.running
    if (follow.value && st.hops?.length) sel.value = st.hops[st.hops.length - 1].ttl
    await nextTick()
    if (logEl.value) logEl.value.scrollTop = logEl.value.scrollHeight
    if (!st.running) {
      grace++
      if (grace > 5) stopPolling()
    }
  } catch (e: any) {
    error.value = e?.message || String(e)
    stopPolling()
  }
}
function stopPolling() {
  if (timer) { clearInterval(timer); timer = null }
  running.value = false
}
async function start() {
  if (!target.value.trim()) { error.value = '请输入目标主机'; return }
  clear()
  error.value = ''
  grace = 0
  follow.value = true
  try {
    const limit = Math.max(1, Math.min(64, Math.round(maxHops.value) || 30))
    jobId.value = await NetopsTracertStart(target.value.trim(), limit, 800, fast.value, true)
    running.value = true
    timer = setInterval(poll, 600)
    poll()
  } catch (e: any) {
    error.value = e?.message || String(e)
  }
}
function stop() { if (jobId.value) NetopsTracertStop(jobId.value) }
function clear() {
  stopPolling()
  if (jobId.value) NetopsTracertStop(jobId.value)
  jobId.value = ''
  state.value = null
  sel.value = null
  follow.value = true
  grace = 0
}
function exportReport() {
  const st = state.value
  if (!st) return
  const rows = (st.hops || []).map((h: any) => `${h.ttl}\t${h.hostname || ''}\t${h.ip || ''}\t${h.timeout ? '超时' : fmt(h.avgMs)}\t${probeText(h)}\t${h.geo || ''}\t${h.isp || ''}`).join('\n')
  downloadText(`路由追踪-${stamp()}.txt`,
    `目标：${st.target} · 最大跳数 ${st.maxHops} · ${st.fast ? '快速 tracert -d' : '解析主机名'}\n目标 IP ${st.targetIp || '—'} · 跳数 ${st.hopCount} · ${st.stopped ? '已停止' : st.reached ? '已到达' : '未到达'} · 末跳 ${fmt(st.totalMs)} ms\n\n跳\t主机名\tIP\t平均ms\t三次探测ms\t归属地\t运营商\n${rows}\n\n${(st.lines || []).join('\n')}`)
}
onUnmounted(() => { stopPolling(); if (jobId.value) NetopsTracertStop(jobId.value) })
</script>

<style scoped>
/* 深色海军蓝仪表面板 + 紫/青数据色；浅色主题整体切换为浅底深字。 */
.tr {
  --tr-panel: #121b2e;
  --tr-panel-2: #1a2540;
  --tr-bg1: #0c1424;
  --tr-line: rgba(148, 180, 255, .18);
  --tr-line-soft: rgba(148, 180, 255, .1);
  --tr-text: #e7edf9;
  --tr-muted: #90a4c6;
  --tr-cyan: #2dd4bf;
  --tr-cyan-soft: rgba(45, 212, 191, .13);
  --tr-purple: #a78bfa;
  --tr-purple-soft: rgba(167, 139, 250, .16);
  --tr-green: #34d399;
  --tr-amber: #fbbf24;
  --tr-orange: #fb923c;
  --tr-rose: #fb7185;
  --tr-btn-text: #0b1322;
  display: flex;
  flex-direction: column;
  gap: 10px;
  color: var(--tr-text);
  font-size: 13px;
}
html[data-theme='light'] .tr {
  --tr-panel: var(--bg-elevated, #f8f8f8);
  --tr-panel-2: var(--bg-surface, #ebebeb);
  --tr-bg1: #f4f6fb;
  --tr-line: var(--border-subtle, #cbcbcb);
  --tr-line-soft: rgba(15, 30, 60, .08);
  --tr-text: var(--text-primary, #101010);
  --tr-muted: var(--text-muted, #505050);
  --tr-cyan: #0d9488;
  --tr-cyan-soft: rgba(13, 148, 136, .1);
  --tr-purple: #7c3aed;
  --tr-purple-soft: rgba(124, 58, 237, .1);
  --tr-green: #059669;
  --tr-amber: #b45309;
  --tr-orange: #c2410c;
  --tr-rose: #e11d48;
  --tr-btn-text: #ffffff;
}
.mono { font-family: var(--font-mono, 'JetBrains Mono Variable', monospace); }

/* 参数卡 */
.tr-ctrl { background: var(--tr-panel); border: 1px solid var(--tr-line); border-radius: 10px; padding: 10px 12px; display: flex; flex-direction: column; gap: 8px; }
.tr-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.tr-field { display: flex; align-items: center; gap: 6px; font-size: 12px; color: var(--tr-muted); white-space: nowrap; }
.tr-inp { border: 1px solid var(--tr-line); background: var(--tr-panel-2); color: var(--tr-text); border-radius: 8px; padding: 6px 10px; font-size: 13px; outline: none; min-width: 0; }
.tr-inp:focus { border-color: var(--tr-cyan); }
.tr-inp.grow { flex: 1; min-width: 160px; }
.tr-inp.num { width: 72px; }
.tr-inp:disabled { opacity: .6; }
.tr-check { display: flex; align-items: center; gap: 6px; font-size: 12px; color: var(--tr-muted); cursor: pointer; user-select: none; }
.tr-check input { accent-color: var(--tr-cyan); }
.tr-actions { display: flex; gap: 8px; margin-left: auto; }
.tr-btn { padding: 6px 14px; border-radius: 8px; border: 1px solid var(--tr-line); background: transparent; color: var(--tr-text); font-size: 12px; cursor: pointer; white-space: nowrap; transition: background .15s, border-color .15s, color .15s; }
.tr-btn:hover:not(:disabled) { border-color: var(--tr-cyan); color: var(--tr-cyan); background: var(--tr-cyan-soft); }
.tr-btn:disabled { opacity: .5; cursor: default; }
.tr-btn.primary { border: none; background: linear-gradient(135deg, var(--tr-purple), var(--tr-cyan)); color: var(--tr-btn-text); font-weight: 600; }
.tr-btn.primary:hover:not(:disabled) { filter: brightness(1.12); color: var(--tr-btn-text); }
.tr-chip { border: 1px solid var(--tr-line); background: var(--tr-panel-2); color: var(--tr-muted); border-radius: 999px; padding: 4px 12px; font-size: 11px; cursor: pointer; transition: background .15s, border-color .15s, color .15s; }
.tr-chip:hover:not(:disabled) { color: var(--tr-text); background: var(--tr-cyan-soft); border-color: var(--tr-cyan); }
.tr-chip.active { border-color: var(--tr-purple); color: var(--tr-purple); background: var(--tr-purple-soft); }
.tr-chip:disabled { opacity: .5; cursor: default; }
.tr-err { margin: 0; color: var(--tr-rose); font-size: 12px; }

/* 状态条 */
.tr-verdict { display: flex; align-items: center; gap: 8px; padding: 7px 12px; border-radius: 8px; border: 1px solid var(--tr-line); border-left: 3px solid var(--tr-muted); background: var(--tr-panel); font-size: 12px; color: var(--tr-muted); }
.tr-verdict.good { border-left-color: var(--tr-green); color: var(--tr-green); }
.tr-verdict.bad { border-left-color: var(--tr-rose); color: var(--tr-rose); }
.tr-verdict.warn { border-left-color: var(--tr-amber); color: var(--tr-amber); }
.tr-verdict.run { border-left-color: var(--tr-cyan); color: var(--tr-cyan); }
.tr-dot { width: 7px; height: 7px; border-radius: 50%; background: currentColor; flex: none; }
.tr-dot.pulse { animation: tr-pulse 1.2s ease-in-out infinite; }
@keyframes tr-pulse { 0%, 100% { opacity: 1; } 50% { opacity: .3; } }

/* KPI */
.tr-metrics { display: grid; grid-template-columns: repeat(4, 1fr); gap: 8px; }
.tr-metric { background: var(--tr-panel); border: 1px solid var(--tr-line); border-radius: 10px; padding: 8px 12px; display: flex; flex-direction: column; gap: 2px; min-width: 0; }
.tr-metric span { font-size: 10px; color: var(--tr-muted); letter-spacing: .5px; }
.tr-metric b { font-size: 15px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.tr-metric b.ok { color: var(--tr-green); }
.tr-metric b.bad { color: var(--tr-rose); }
.tr-metric b.warn { color: var(--tr-amber); }
.tr-metric b.run { color: var(--tr-cyan); }

/* 三列主体 */
.tr-body { display: grid; grid-template-columns: 1.4fr .9fr 1fr; gap: 8px; align-items: stretch; }
.tr-card { background: var(--tr-panel); border: 1px solid var(--tr-line); border-radius: 10px; padding: 10px 12px; display: flex; flex-direction: column; min-width: 0; min-height: 0; }
.tr-sec { flex: none; font-size: 11px; font-weight: 600; letter-spacing: 1px; color: var(--tr-muted); margin-bottom: 8px; }
.tr-empty { flex: 1; display: flex; align-items: center; justify-content: center; color: var(--tr-muted); font-size: 12px; min-height: 140px; }

/* SVG 曲线 */
.tr-chart { width: 100%; height: auto; min-height: 170px; display: block; }
.tr-plot { fill: var(--tr-bg1); fill-opacity: .55; }
.tr-axis { stroke: var(--tr-line); stroke-width: 1; }
.tr-split { stroke: var(--tr-line-soft); stroke-dasharray: 3 3; }
.tr-tick { fill: var(--tr-muted); font-size: 9px; font-family: var(--font-mono, monospace); }
.tr-line { fill: none; stroke-width: 2.5; stroke-linecap: round; stroke-linejoin: round; }
.tr-col { cursor: pointer; outline: none; }
.tr-hit { fill: transparent; }
.tr-col:hover .tr-hit { fill: var(--tr-cyan); fill-opacity: .07; }
.tr-col.on .tr-hit { stroke: var(--tr-purple); stroke-opacity: .65; stroke-width: 1; }
.tr-col:focus-visible .tr-hit { stroke: var(--tr-cyan); stroke-width: 1.5; stroke-dasharray: 4 2; }
.tr-pt { stroke: var(--tr-panel); stroke-width: 1.5; }
.tr-ring { fill: none; stroke: var(--tr-purple); stroke-width: 1.5; }
.tr-band { fill: var(--tr-rose); fill-opacity: .1; }
.tr-band-t { fill: var(--tr-rose); font-size: 8px; }
.tr-xlab { fill: var(--tr-muted); font-size: 9px; font-family: var(--font-mono, monospace); }
.tr-xlab.on { fill: var(--tr-purple); font-weight: 700; }

/* 跳点列表 + 明细 */
.tr-hoplist { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 4px; max-height: 360px; padding-right: 2px; }
.tr-hop { display: grid; grid-template-columns: 28px 1fr auto; gap: 8px; align-items: center; padding: 7px 8px; border-radius: 8px; border: 1px solid var(--tr-line-soft); background: var(--tr-panel-2); color: var(--tr-text); cursor: pointer; text-align: left; font-size: 12px; transition: border-color .15s, background .15s; }
.tr-hop:hover { border-color: var(--tr-cyan); }
.tr-hop.on { border-color: var(--tr-cyan); background: var(--tr-cyan-soft); }
.tr-hop .n { font-family: var(--font-mono, monospace); font-weight: 700; color: var(--tr-muted); }
.tr-hop .meta { min-width: 0; display: flex; flex-direction: column; gap: 2px; }
.tr-hop .ip { font-family: var(--font-mono, monospace); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.tr-hop .geo { font-size: 10px; color: var(--tr-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.tr-hop .ms { font-family: var(--font-mono, monospace); font-weight: 700; }
.tr-hop.ok .ms { color: var(--tr-green); }
.tr-hop.good .ms { color: var(--tr-cyan); }
.tr-hop.warn .ms { color: var(--tr-amber); }
.tr-hop.slow .ms, .tr-hop.bad .ms { color: var(--tr-rose); }
.tr-detail { flex: none; margin-top: 8px; padding: 8px 10px; border-radius: 8px; border: 1px solid var(--tr-line); background: var(--tr-bg1); font-size: 11px; color: var(--tr-muted); font-family: var(--font-mono, monospace); display: flex; flex-direction: column; gap: 4px; }
.tr-detail b { color: var(--tr-text); }
.tr-detail .geo-line { color: var(--tr-cyan); }

/* 原始输出 */
.tr-log { flex: 1; min-height: 160px; max-height: 360px; margin: 0; padding: 10px; overflow: auto; border-radius: 8px; border: 1px solid var(--tr-line); background: var(--tr-bg1); font-family: var(--font-mono, monospace); font-size: 12px; line-height: 1.45; white-space: pre-wrap; word-break: break-all; color: var(--tr-text); }

/* 键盘焦点 */
.tr-btn:focus-visible, .tr-chip:focus-visible, .tr-inp:focus-visible, .tr-hop:focus-visible, .tr-check input:focus-visible { outline: 2px solid var(--tr-cyan); outline-offset: 2px; }

/* 响应式 */
@media (max-width: 1100px) {
  .tr-body { grid-template-columns: 1fr 1fr; }
  .tr-card.path { grid-column: 1 / -1; }
}
@media (max-width: 700px) {
  .tr-body { grid-template-columns: 1fr; }
  .tr-card.path { grid-column: auto; }
  .tr-metrics { grid-template-columns: repeat(2, 1fr); }
  .tr-actions { margin-left: 0; width: 100%; }
  .tr-actions .tr-btn { flex: 1; }
  .tr-hoplist, .tr-log { max-height: 300px; }
}
@media (prefers-reduced-motion: reduce) {
  .tr-btn, .tr-chip, .tr-hop { transition: none; }
  .tr-dot.pulse { animation: none; }
}
</style>