<template>
  <div class="ps">
    <!-- 参数卡 -->
    <section class="ps-ctrl">
      <div class="ps-row">
        <label>目标<input v-model="target" class="ps-inp host" placeholder="请输入目标主机" :disabled="running" @keyup.enter="start" /></label>
        <label>范围
          <select v-model="rangeKey" class="ps-inp preset" :disabled="running" :title="rangeHint" @change="onRange">
            <option v-for="r in ranges" :key="r.key" :value="r.key">{{ r.label }}</option>
          </select>
        </label>
        <label>端口<input v-model="ports" class="ps-inp ports" placeholder="如 22,80,443 或 1-1024" :disabled="running || rangeKey !== 'custom'" /></label>
        <label>线程<input v-model.number="threads" type="number" min="1" max="512" class="ps-inp num" :disabled="running" /></label>
        <label>超时<input v-model.number="timeout" type="number" min="100" max="10000" step="100" class="ps-inp num" :disabled="running" /><span class="ps-unit">ms</span></label>
        <span class="ps-actions">
          <button type="button" class="ps-btn" :disabled="running" @click="clear">清空</button>
          <button type="button" class="ps-btn" :disabled="!state" @click="exportReport">导出</button>
          <button v-if="running" type="button" class="ps-btn danger" @click="stop">停止</button>
          <button v-else type="button" class="ps-btn primary" @click="start">开始扫描</button>
        </span>
      </div>
      <p class="ps-hint">{{ rangeHint }}<span v-if="rangeKey === 'full'" class="full"> 全端口扫描约 65535 个口，可能耗时很长。</span></p>
      <p v-if="error" class="ps-err" role="alert"><span aria-hidden="true">⚠</span>{{ error }}</p>
    </section>

    <!-- 空态 / 启动加载态 -->
    <section v-if="!state && !running" class="ps-panel ps-hero">
      <svg width="44" height="44" viewBox="0 0 48 48" fill="none" aria-hidden="true">
        <circle cx="24" cy="24" r="20" stroke="currentColor" stroke-opacity=".25" stroke-width="2" />
        <circle cx="24" cy="24" r="13" stroke="currentColor" stroke-opacity=".45" stroke-width="2" />
        <circle cx="24" cy="24" r="6" stroke="currentColor" stroke-opacity=".7" stroke-width="2" />
        <circle cx="24" cy="24" r="2.4" fill="currentColor" />
        <path d="M24 24 L38 10" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-opacity=".8" />
        <circle cx="38" cy="10" r="2.6" fill="currentColor" />
      </svg>
      <p class="t">输入目标主机后点击「开始扫描」</p>
      <p class="s">常规 / 常用 / 快速 / 全端口 / 自定义范围 · Banner 服务识别 · 风险分级</p>
    </section>
    <section v-else-if="!state && running" class="ps-panel ps-hero">
      <span class="ps-spinner" aria-hidden="true"></span>
      <p class="t">正在启动扫描…</p>
    </section>

    <template v-if="state">
      <!-- 状态 + 进度条 -->
      <section class="ps-prog-sec">
        <div class="ps-prog-head">
          <span class="ps-meta">目标 {{ state.target }} · 范围 {{ state.range }}</span>
          <span class="ps-status" :class="statusInfo.cls"><i aria-hidden="true"></i>{{ statusInfo.text }}</span>
          <span class="ps-pct">{{ pct }}%</span>
        </div>
        <div class="ps-prog" role="progressbar" aria-label="扫描进度" :aria-valuenow="pct" aria-valuemin="0" aria-valuemax="100">
          <i :class="{ live: running }" :style="{ width: pct + '%' }"></i>
        </div>
      </section>

      <!-- KPI -->
      <section class="ps-kpis">
        <div class="ps-kpi"><span>进度</span><b>{{ pct }}<small>%</small></b><small>{{ state.scanned }}/{{ state.total || '—' }}</small></div>
        <div class="ps-kpi"><span>开放</span><b class="ok">{{ state.openCount }}</b></div>
        <div class="ps-kpi"><span>高风险</span><b :class="state.highRisk ? 'bad' : ''">{{ state.highRisk }}</b></div>
        <div class="ps-kpi"><span>中风险</span><b :class="state.midRisk ? 'warn' : ''">{{ state.midRisk }}</b></div>
        <div class="ps-kpi"><span>耗时</span><b>{{ elapsedS }}<small> s</small></b></div>
      </section>

      <!-- 分类筛选 chips（真实计数） -->
      <section class="ps-filters" aria-label="分类筛选">
        <button type="button" class="ps-chip" :class="{ on: filter === '全部' }" :aria-pressed="filter === '全部'" @click="filter = '全部'">全部 <b>{{ openTotal }}</b></button>
        <button v-for="c in chipCats" :key="c.label" type="button" class="ps-chip" :class="{ on: filter === c.label }" :style="{ '--c': c.color }" :disabled="!c.count && filter !== c.label" :aria-pressed="filter === c.label" @click="filter = c.label">
          <i aria-hidden="true"></i>{{ c.label }} <b>{{ c.count }}</b>
        </button>
        <span class="ps-shown">当前开放 {{ shown.length }}</span>
      </section>

      <!-- 桌面三列：服务卡片墙 / 分类圆环 / 端口详情 -->
      <div class="ps-body">
        <section class="ps-panel ps-wall">
          <div class="ps-sec">服务识别 · 点击查看 Banner<span class="ps-count">{{ shown.length }}</span></div>
          <div v-if="shown.length" class="ps-cards">
            <button v-for="p in shown" :key="p.port" type="button" class="ps-svc" :class="[riskClass(p.risk), { on: sel === p.port }]" :style="{ '--accent': catVar(p.category) }" :aria-pressed="sel === p.port" :aria-label="`端口 ${p.port} ${p.service}`" @click="sel = p.port">
              <span class="ps-svc-top"><b class="ps-port">{{ p.port }}</b><span class="ps-risk">{{ p.risk }}</span></span>
              <span class="ps-svc-name">{{ p.service }}</span>
              <span class="ps-svc-cat">{{ p.category }}</span>
              <span class="ps-svc-ms">{{ (p.latencyMs || 0).toFixed(1) }} ms</span>
              <span v-if="p.banner" class="ps-svc-ban">{{ p.banner }}</span>
            </button>
          </div>
          <div v-else class="ps-empty">{{ running ? '扫描中，发现开放端口后实时展示…' : '开始扫描后显示开放端口与服务卡片' }}</div>
        </section>

        <section class="ps-panel">
          <div class="ps-sec">服务分类</div>
          <div class="ps-donut-wrap">
            <svg class="ps-donut" width="176" height="176" viewBox="0 0 176 176" role="img" :aria-label="`服务分类分布，共 ${openTotal} 个开放端口`">
              <circle class="ps-donut-track" cx="88" cy="88" r="64" />
              <circle v-for="s in donutSegs" :key="s.label" class="ps-donut-seg" cx="88" cy="88" r="64" :style="{ stroke: s.color }" :stroke-dasharray="s.dash" :transform="`rotate(${s.angle} 88 88)`" />
              <text class="ps-donut-num" x="88" y="86" text-anchor="middle">{{ openTotal }}</text>
              <text class="ps-donut-cap" x="88" y="103" text-anchor="middle">开放端口</text>
            </svg>
            <ul class="ps-legend">
              <li v-for="s in donutSegs" :key="s.label"><i :style="{ background: s.color }" aria-hidden="true"></i>{{ s.label }}<b>{{ s.count }}</b><small>{{ s.pct }}%</small></li>
              <li v-if="!donutSegs.length" class="none">暂无开放端口</li>
            </ul>
          </div>
        </section>

        <section class="ps-panel ps-detail">
          <div class="ps-sec">端口详情</div>
          <template v-if="selected">
            <div class="ps-d-port" :style="{ color: catVar(selected.category) }">{{ selected.port }}<small>/tcp</small></div>
            <div class="ps-d-svc">{{ selected.service }}</div>
            <div class="ps-d-tags">
              <span class="ps-tag" :style="{ background: catVar(selected.category) }">{{ selected.category }}</span>
              <span class="ps-tag" :class="riskClass(selected.risk)">{{ selected.risk }}风险</span>
              <span class="ps-tag mute">{{ (selected.latencyMs || 0).toFixed(1) }} ms</span>
            </div>
            <div class="ps-d-block">
              <div class="ps-k">识别说明</div>
              <div class="ps-v">{{ selected.note || '—' }}</div>
            </div>
            <div class="ps-d-block">
              <div class="ps-k">Banner</div>
              <pre class="ps-banner">{{ selected.banner || '（无明文 Banner / TLS 端口）' }}</pre>
            </div>
          </template>
          <div v-else class="ps-empty">选择左侧服务卡片</div>
        </section>
      </div>

      <!-- 下方：时延 + 实时日志 -->
      <div class="ps-bottom">
        <section class="ps-panel">
          <div class="ps-sec">时延（当前筛选）<span v-if="latBars.length" class="ps-sec-note">按时延 Top {{ latBars.length }}</span></div>
          <svg v-if="latBars.length" class="ps-lat" width="640" height="190" viewBox="0 0 640 190" role="img" aria-label="开放端口时延对比柱状图">
            <text class="ps-lat-lab" x="8" y="12">ms</text>
            <g v-for="f in [0, 0.5, 1]" :key="f">
              <line class="ps-lat-grid" x1="40" x2="630" :y1="166 - 150 * f" :y2="166 - 150 * f" />
              <text class="ps-lat-lab" x="34" :y="169 - 150 * f" text-anchor="end">{{ Math.round(latMax * f) }}</text>
            </g>
            <g v-for="b in latBars" :key="b.port">
              <rect :x="b.x" :y="b.y" :width="b.w" :height="b.h" rx="3" :style="{ fill: b.color }">
                <title>{{ b.port }} · {{ b.service }} · {{ b.ms.toFixed(1) }} ms · {{ b.risk }}风险</title>
              </rect>
              <text class="ps-lat-val" :x="b.cx" :y="b.y - 4" text-anchor="middle">{{ Math.round(b.ms) }}</text>
              <text class="ps-lat-lab" :x="b.cx" y="181" text-anchor="middle">{{ b.port }}</text>
            </g>
          </svg>
          <div v-else class="ps-empty">开始扫描后展示端口时延柱图</div>
        </section>
        <section class="ps-panel">
          <div class="ps-sec">实时日志<span class="ps-count">{{ state.lines?.length || 0 }}</span></div>
          <pre ref="logEl" class="ps-log">{{ logText }}</pre>
        </section>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref } from 'vue'
import { NetopsPortScanStart, NetopsPortScanStatus, NetopsPortScanStop } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'

const ranges = [
  { key: 'normal', label: '常规 (1-1024)', hint: 'Well-known 端口段，日常排查首选' },
  { key: 'common', label: '常用 (1-1000)', hint: '常用端口连续段扫描' },
  { key: 'quick', label: '快速 (关键口)', hint: '运维高频离散口，省时省力' },
  { key: 'full', label: '全端口 (1-65535)', hint: '完整扫描，耗时较长' },
  { key: 'custom', label: '自定义', hint: '手动指定起止端口或列表' },
]
// 与后端 netops.PortInfo 的中文分类一一对应；颜色走 scoped CSS 变量，浅色主题自动换深色
const catMeta = [
  { label: '远程', cssVar: '--ps-cat-remote' },
  { label: '数据库', cssVar: '--ps-cat-db' },
  { label: '邮件', cssVar: '--ps-cat-mail' },
  { label: '文件', cssVar: '--ps-cat-file' },
  { label: '缓存', cssVar: '--ps-cat-cache' },
  { label: '物联', cssVar: '--ps-cat-iot' },
  { label: '其他', cssVar: '--ps-cat-other' },
]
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
let timer: ReturnType<typeof setInterval> | null = null
let grace = 0

const rangeHint = computed(() => ranges.find(r => r.key === rangeKey.value)?.hint || '')
const pct = computed(() => (state.value?.total ? Math.min(100, Math.round(100 * state.value.scanned / state.value.total)) : 0))
const openTotal = computed(() => state.value?.ports?.length || 0)
const shown = computed(() => {
  const list = state.value?.ports || []
  return filter.value === '全部' ? list : list.filter((p: any) => p.category === filter.value)
})
const selected = computed(() => (state.value?.ports || []).find((p: any) => p.port === sel.value) || null)
const elapsedS = computed(() => ((state.value?.elapsedMs || 0) / 1000).toFixed(1))
const statusInfo = computed(() => running.value ? { cls: 'live', text: '扫描中' } : state.value?.stopped ? { cls: 'stop', text: '已停止' } : { cls: 'done', text: '已完成' })
const logText = computed(() => (state.value?.lines || []).slice(-40).join('\n') || '等待…')

const catCounts = computed(() => {
  const m = new Map<string, number>()
  for (const p of state.value?.ports || []) m.set(p.category, (m.get(p.category) || 0) + 1)
  return m
})
const chipCats = computed(() => catMeta.map(c => ({ label: c.label, color: `var(${c.cssVar})`, count: catCounts.value.get(c.label) || 0 })))
const catVar = (label: string) => `var(${catMeta.find(c => c.label === label)?.cssVar || '--ps-cat-other'})`
const riskClass = (r: string) => (r === '高' ? 'high' : r === '中' ? 'medium' : r === '低' ? 'low' : 'info')

// 圆环：每段用 dasharray 画弧，rotate 累加角度从 12 点方向顺时针排布
const DONUT_R = 64
const DONUT_C = 2 * Math.PI * DONUT_R
const donutSegs = computed(() => {
  const list = chipCats.value.filter(c => c.count > 0)
  const total = list.reduce((s, c) => s + c.count, 0)
  if (!total) return []
  let acc = 0
  return list.map(c => {
    const frac = c.count / total
    const len = frac * DONUT_C
    const gap = list.length > 1 ? Math.min(2.5, len * 0.3) : 0
    const draw = Math.max(len - gap, 0.5)
    const seg = { label: c.label, count: c.count, color: c.color, pct: Math.round(frac * 100), dash: `${draw} ${DONUT_C - draw}`, angle: acc * 360 - 90 }
    acc += frac
    return seg
  })
})

// 时延柱状图：当前筛选按时延降序 Top16，几何尺寸与 viewBox(640x190) 对应
const latBars = computed(() => {
  const list = [...shown.value].sort((a: any, b: any) => (b.latencyMs || 0) - (a.latencyMs || 0)).slice(0, 16)
  const max = Math.max(1, ...list.map((p: any) => p.latencyMs || 0))
  const slot = 590 / Math.max(1, list.length)
  const barW = Math.min(26, slot * 0.62)
  return list.map((p: any, i: number) => {
    const h = Math.max(2, Math.round((p.latencyMs || 0) / max * 150))
    const x = 40 + i * slot + (slot - barW) / 2
    return { port: p.port, service: p.service, risk: p.risk, ms: p.latencyMs || 0, x, y: 166 - h, w: barW, h, cx: x + barW / 2, color: catVar(p.category) }
  })
})
const latMax = computed(() => Math.max(1, ...latBars.value.map(b => b.ms)))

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
    // 结束后多轮询两次，确保拿到最终统计再停
    if (!st.running) { grace++; if (grace > 2) stopPolling() }
  } catch (e: any) {
    error.value = e?.message || String(e)
    stopPolling()
  }
}
function stopPolling() { if (timer) { clearInterval(timer); timer = null } running.value = false }
async function start() {
  if (!target.value.trim()) { error.value = '请输入目标主机'; return }
  if (rangeKey.value === 'custom') {
    const spec = ports.value.trim()
    if (!spec || !/^\d+(-\d+)?(,\d+(-\d+)?)*$/.test(spec)) { error.value = '端口范围无效（如 80,443 或 1-1024）'; return }
  }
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
  filter.value = '全部'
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

<style scoped>
/* 深色海军蓝 + 橙/青；浅色主题经 :root[data-theme='light'] 覆盖同一组变量 */
.ps {
  --ps-bg0: #0d1b31;
  --ps-bg1: #0a1424;
  --ps-panel: #10203a;
  --ps-panel2: #16294a;
  --ps-inset: #0b1830;
  --ps-line: rgba(126, 166, 222, 0.16);
  --ps-line2: rgba(126, 166, 222, 0.32);
  --ps-text: #e9f1fc;
  --ps-muted: #92a9ca;
  --ps-cyan: #2dd4bf;
  --ps-cyan2: #22d3ee;
  --ps-orange: #fb923c;
  --ps-rose: #fb7185;
  --ps-amber: #fbbf24;
  --ps-green: #34d399;
  --ps-slate: #94a3b8;
  --ps-on-accent: #05131f;
  --ps-on-tag: #071322;
  --ps-cat-remote: #fbbf24;
  --ps-cat-db: #fb7185;
  --ps-cat-mail: #a78bfa;
  --ps-cat-file: #fb923c;
  --ps-cat-cache: #34d399;
  --ps-cat-iot: #2dd4bf;
  --ps-cat-other: #94a3b8;

  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--ps-line);
  border-radius: 12px;
  background: linear-gradient(180deg, var(--ps-bg0), var(--ps-bg1));
  color: var(--ps-text);
  font-size: 12px;
  min-width: 0;
}
:root[data-theme='light'] .ps {
  --ps-bg0: #f5f8fd;
  --ps-bg1: #edf2fa;
  --ps-panel: #ffffff;
  --ps-panel2: #f0f4fb;
  --ps-inset: #f6f9fd;
  --ps-line: rgba(28, 60, 110, 0.14);
  --ps-line2: rgba(28, 60, 110, 0.3);
  --ps-text: #17253d;
  --ps-muted: #52658a;
  --ps-cyan: #0d9488;
  --ps-cyan2: #0891b2;
  --ps-orange: #ea580c;
  --ps-rose: #e11d48;
  --ps-amber: #b45309;
  --ps-green: #047857;
  --ps-slate: #64748b;
  --ps-on-accent: #ffffff;
  --ps-on-tag: #ffffff;
  --ps-cat-remote: #b45309;
  --ps-cat-db: #be123c;
  --ps-cat-mail: #6d28d9;
  --ps-cat-file: #c2410c;
  --ps-cat-cache: #047857;
  --ps-cat-iot: #0f766e;
  --ps-cat-other: #475569;
}

.ps :is(button, input, select):focus-visible {
  outline: 2px solid var(--ps-cyan2);
  outline-offset: 2px;
}

/* ── 参数卡 ── */
.ps-ctrl {
  border: 1px solid var(--ps-line);
  background: var(--ps-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.ps-row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.ps-row label { display: flex; align-items: center; gap: 5px; font-size: 11px; color: var(--ps-muted); white-space: nowrap; }
.ps-inp {
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--ps-line2);
  border-radius: 7px;
  background: var(--ps-panel2);
  color: var(--ps-text);
  font-size: 12px;
  font-family: inherit;
  outline: none;
  min-width: 0;
}
.ps-inp:focus { border-color: var(--ps-cyan2); }
.ps-inp:disabled { opacity: .5; cursor: not-allowed; }
.ps-inp.host { width: 140px; }
.ps-inp.preset { width: 142px; }
.ps-inp.ports { width: 158px; }
.ps-inp.num { width: 64px; }
.ps-unit { font-size: 11px; color: var(--ps-muted); }
.ps-actions { display: inline-flex; gap: 6px; margin-left: auto; }
.ps-btn {
  height: 28px;
  padding: 0 14px;
  border: 1px solid var(--ps-line2);
  border-radius: 7px;
  background: transparent;
  color: var(--ps-text);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  transition: background-color .15s ease, border-color .15s ease, box-shadow .15s ease;
}
.ps-btn:hover:not(:disabled) { background: var(--ps-panel2); }
.ps-btn:disabled { opacity: .45; cursor: not-allowed; }
.ps-btn.primary {
  background: linear-gradient(135deg, var(--ps-cyan2), var(--ps-cyan));
  border-color: transparent;
  color: var(--ps-on-accent);
  font-weight: 700;
}
.ps-btn.primary:hover:not(:disabled) { box-shadow: 0 0 14px color-mix(in srgb, var(--ps-cyan2) 45%, transparent); }
.ps-btn.danger { color: var(--ps-rose); border-color: color-mix(in srgb, var(--ps-rose) 45%, transparent); }
.ps-btn.danger:hover:not(:disabled) { background: color-mix(in srgb, var(--ps-rose) 12%, transparent); }
.ps-hint { margin: 8px 0 0; font-size: 11px; color: var(--ps-muted); }
.ps-hint .full { color: var(--ps-amber); }
.ps-err {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin: 8px 0 0;
  padding: 7px 10px;
  border-radius: 8px;
  font-size: 12px;
  color: var(--ps-rose);
  background: color-mix(in srgb, var(--ps-rose) 10%, transparent);
  border: 1px solid color-mix(in srgb, var(--ps-rose) 35%, transparent);
}

/* ── 面板通用 ── */
.ps-panel {
  display: flex;
  flex-direction: column;
  min-width: 0;
  border: 1px solid var(--ps-line);
  background: var(--ps-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.ps-sec {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 8px;
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 1px;
  text-transform: uppercase;
  color: var(--ps-muted);
}
.ps-sec-note { margin-left: auto; font-size: 10px; font-weight: 400; letter-spacing: 0; text-transform: none; }
.ps-count {
  margin-left: auto;
  padding: 1px 7px;
  border-radius: 999px;
  font-family: var(--font-mono);
  font-size: 10px;
  color: var(--ps-cyan2);
  background: color-mix(in srgb, var(--ps-cyan2) 12%, transparent);
}
.ps-empty {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  min-height: 72px;
  padding: 16px;
  color: var(--ps-muted);
  font-size: 12px;
}

/* ── 空态 / 加载态 ── */
.ps-hero { align-items: center; justify-content: center; gap: 8px; padding: 36px 16px; text-align: center; }
.ps-hero svg { color: var(--ps-cyan2); opacity: .9; }
.ps-hero p { margin: 0; }
.ps-hero .t { font-size: 13px; font-weight: 600; color: var(--ps-text); }
.ps-hero .s { font-size: 11px; color: var(--ps-muted); }
.ps-spinner {
  width: 18px;
  height: 18px;
  border-radius: 50%;
  border: 2px solid var(--ps-line2);
  border-top-color: var(--ps-cyan2);
  animation: ps-spin .8s linear infinite;
}
@keyframes ps-spin { to { transform: rotate(360deg); } }

/* ── 进度 ── */
.ps-prog-sec { padding: 0 2px; }
.ps-prog-head { display: flex; align-items: center; gap: 8px; margin-bottom: 6px; }
.ps-meta { font-size: 11px; color: var(--ps-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ps-status {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 2px 9px;
  border-radius: 999px;
  border: 1px solid;
  font-size: 11px;
  white-space: nowrap;
}
.ps-status i { width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
.ps-status.live { color: var(--ps-cyan2); border-color: color-mix(in srgb, var(--ps-cyan2) 40%, transparent); background: color-mix(in srgb, var(--ps-cyan2) 10%, transparent); }
.ps-status.live i { animation: ps-pulse 1.2s ease-in-out infinite; }
.ps-status.done { color: var(--ps-green); border-color: color-mix(in srgb, var(--ps-green) 40%, transparent); background: color-mix(in srgb, var(--ps-green) 10%, transparent); }
.ps-status.stop { color: var(--ps-amber); border-color: color-mix(in srgb, var(--ps-amber) 40%, transparent); background: color-mix(in srgb, var(--ps-amber) 10%, transparent); }
@keyframes ps-pulse { 50% { opacity: .35; } }
.ps-pct { margin-left: auto; font-family: var(--font-mono); font-size: 12px; font-weight: 700; color: var(--ps-cyan2); }
.ps-prog { height: 8px; border-radius: 4px; background: var(--ps-panel2); border: 1px solid var(--ps-line); overflow: hidden; }
.ps-prog i {
  position: relative;
  display: block;
  height: 100%;
  border-radius: 4px;
  background: linear-gradient(90deg, var(--ps-cyan2), var(--ps-orange));
  transition: width .4s ease;
  overflow: hidden;
}
.ps-prog i.live::after {
  content: '';
  position: absolute;
  inset: 0;
  background: linear-gradient(90deg, transparent, rgba(255, 255, 255, .35), transparent);
  transform: translateX(-100%);
  animation: ps-sweep 1.6s ease-in-out infinite;
}
@keyframes ps-sweep { to { transform: translateX(100%); } }

/* ── KPI ── */
.ps-kpis { display: grid; grid-template-columns: repeat(5, 1fr); gap: 8px; }
.ps-kpi {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 10px;
  border: 1px solid var(--ps-line);
  border-radius: 10px;
  background: var(--ps-panel);
}
.ps-kpi span { font-size: 10px; letter-spacing: .5px; color: var(--ps-muted); }
.ps-kpi b { font-size: 17px; font-family: var(--font-mono); line-height: 1.2; }
.ps-kpi small { font-size: 10px; font-family: var(--font-mono); color: var(--ps-muted); }
.ps-kpi b.ok { color: var(--ps-green); }
.ps-kpi b.bad { color: var(--ps-rose); }
.ps-kpi b.warn { color: var(--ps-amber); }

/* ── 分类 chips ── */
.ps-filters { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.ps-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border: 1px solid var(--ps-line2);
  border-radius: 999px;
  background: var(--ps-panel);
  color: var(--ps-muted);
  font-size: 11px;
  cursor: pointer;
  transition: background-color .15s ease, border-color .15s ease, color .15s ease;
}
.ps-chip i { width: 8px; height: 8px; border-radius: 50%; background: var(--c, var(--ps-cyan2)); }
.ps-chip b { font-family: var(--font-mono); font-weight: 600; }
.ps-chip.on { color: var(--ps-text); border-color: var(--c, var(--ps-cyan2)); background: color-mix(in srgb, var(--c, var(--ps-cyan2)) 16%, transparent); }
.ps-chip:disabled { opacity: .4; cursor: not-allowed; }
.ps-shown { margin-left: auto; font-size: 11px; color: var(--ps-muted); }

/* ── 三列主体 ── */
.ps-body { display: grid; grid-template-columns: 1.35fr .95fr .95fr; gap: 10px; align-items: stretch; }
.ps-cards {
  flex: 1;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(132px, 1fr));
  gap: 8px;
  align-content: start;
  max-height: 352px;
  overflow-y: auto;
  padding: 4px;
}
.ps-svc {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 2px;
  text-align: left;
  padding: 9px 10px;
  border: 1px solid var(--ps-line);
  border-radius: 11px;
  background: linear-gradient(160deg, color-mix(in srgb, var(--accent) 20%, transparent), transparent 55%), var(--ps-panel2);
  color: var(--ps-text);
  font-size: 12px;
  cursor: pointer;
  overflow: hidden;
  transition: transform .12s ease, border-color .15s ease, box-shadow .15s ease;
}
.ps-svc:hover { transform: translateY(-2px); border-color: var(--ps-line2); }
.ps-svc.on { border-color: var(--accent); box-shadow: 0 6px 18px color-mix(in srgb, var(--accent) 26%, transparent); }
.ps-svc-top { display: flex; justify-content: space-between; align-items: center; gap: 4px; }
.ps-port { font-family: var(--font-mono); font-size: 19px; font-weight: 800; line-height: 1.1; color: var(--accent); }
.ps-risk { padding: 2px 6px; border-radius: 999px; font-size: 9px; white-space: nowrap; background: color-mix(in srgb, var(--ps-slate) 22%, transparent); color: var(--ps-muted); }
.ps-svc.high .ps-risk { background: color-mix(in srgb, var(--ps-rose) 20%, transparent); color: var(--ps-rose); }
.ps-svc.medium .ps-risk { background: color-mix(in srgb, var(--ps-amber) 20%, transparent); color: var(--ps-amber); }
.ps-svc-name { margin-top: 4px; font-size: 12.5px; font-weight: 700; }
.ps-svc-cat { font-size: 10.5px; color: var(--ps-muted); }
.ps-svc-ms { margin-top: 4px; font-family: var(--font-mono); font-size: 10.5px; color: var(--ps-cyan2); }
.ps-svc-ban { margin-top: 3px; font-family: var(--font-mono); font-size: 9.5px; color: var(--ps-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

/* ── 分类圆环 ── */
.ps-donut-wrap { flex: 1; display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 12px; }
.ps-donut { flex: none; width: 176px; height: 176px; }
.ps-donut-track { fill: none; stroke: color-mix(in srgb, var(--ps-slate) 25%, transparent); stroke-width: 18; }
.ps-donut-seg { fill: none; stroke-width: 18; }
.ps-donut-num { fill: var(--ps-text); font-family: var(--font-mono); font-size: 26px; font-weight: 700; }
.ps-donut-cap { fill: var(--ps-muted); font-size: 10px; }
.ps-legend { flex: 1; min-width: 118px; list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 5px; }
.ps-legend li { display: flex; align-items: center; gap: 6px; font-size: 11px; color: var(--ps-muted); }
.ps-legend li.none { justify-content: center; }
.ps-legend i { flex: none; width: 8px; height: 8px; border-radius: 2px; }
.ps-legend b { margin-left: auto; font-family: var(--font-mono); color: var(--ps-text); }
.ps-legend small { font-family: var(--font-mono); font-size: 10px; }

/* ── 端口详情 ── */
.ps-d-port { font-family: var(--font-mono); font-size: 34px; font-weight: 800; line-height: 1; }
.ps-d-port small { font-size: 13px; font-weight: 500; color: var(--ps-muted); }
.ps-d-svc { margin-top: 4px; font-size: 17px; font-weight: 700; }
.ps-d-tags { display: flex; flex-wrap: wrap; gap: 6px; margin: 10px 0; }
.ps-tag { padding: 3px 8px; border-radius: 999px; font-size: 10.5px; font-weight: 700; color: var(--ps-on-tag); }
.ps-tag.high { background: var(--ps-rose); }
.ps-tag.medium { background: var(--ps-amber); }
.ps-tag.low, .ps-tag.info { background: var(--ps-cyan); }
.ps-tag.mute { background: var(--ps-panel2); color: var(--ps-muted); border: 1px solid var(--ps-line2); font-weight: 500; font-family: var(--font-mono); }
.ps-d-block { margin-bottom: 10px; }
.ps-k { margin-bottom: 4px; font-size: 10px; letter-spacing: .5px; color: var(--ps-muted); }
.ps-v { font-size: 12px; line-height: 1.5; user-select: text; -webkit-user-select: text; }
.ps-banner {
  margin: 0;
  padding: 8px;
  border: 1px solid var(--ps-line);
  border-radius: 8px;
  background: var(--ps-inset);
  font-family: var(--font-mono);
  font-size: 10.5px;
  line-height: 1.45;
  white-space: pre-wrap;
  word-break: break-all;
  max-height: 84px;
  overflow: auto;
  color: var(--ps-text);
  user-select: text;
  -webkit-user-select: text;
}

/* ── 下方：时延 + 日志 ── */
.ps-bottom { display: grid; grid-template-columns: 1.25fr 1fr; gap: 10px; }
.ps-lat { display: block; width: 100%; height: auto; }
.ps-lat-grid { stroke: var(--ps-line2); stroke-width: 1; stroke-dasharray: 3 4; }
.ps-lat-lab { fill: var(--ps-muted); font-family: var(--font-mono); font-size: 9px; }
.ps-lat-val { fill: var(--ps-muted); font-family: var(--font-mono); font-size: 9px; }
.ps-log {
  flex: 1;
  margin: 0;
  padding: 8px;
  border: 1px solid var(--ps-line);
  border-radius: 8px;
  background: var(--ps-inset);
  font-family: var(--font-mono);
  font-size: 10.5px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-all;
  min-height: 140px;
  max-height: 220px;
  overflow-y: auto;
  color: var(--ps-text);
  user-select: text;
  -webkit-user-select: text;
}

/* ── 响应式 ── */
@media (max-width: 1100px) {
  .ps-body { grid-template-columns: 1fr 1fr; }
  .ps-wall { grid-column: 1 / -1; }
}
@media (max-width: 900px) {
  .ps-kpis { grid-template-columns: repeat(auto-fit, minmax(92px, 1fr)); }
  .ps-bottom { grid-template-columns: 1fr; }
  .ps-actions { margin-left: 0; }
}
@media (max-width: 720px) {
  .ps-body { grid-template-columns: 1fr; }
  .ps-wall { grid-column: auto; }
  .ps-meta { flex-basis: 100%; }
}

@media (prefers-reduced-motion: reduce) {
  .ps *, .ps *::before, .ps *::after {
    animation-duration: .01ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: .01ms !important;
  }
}
</style>