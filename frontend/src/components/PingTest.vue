<template>
  <div class="pt">
    <div class="pt-tabs">
      <button v-for="t in tabs" :key="t.key" class="pt-tab" :class="{ active: tab === t.key }" @click="tab = t.key">{{ t.label }}</button>
    </div>

    <div class="pt-form">
      <label>目标</label>
      <input v-model="target" class="inp grow" :placeholder="targetHint" />
      <template v-if="tab !== 'tcp'">
        <label>次数</label><input v-model.number="count" type="number" class="inp num" :disabled="tab === 'cont'" />
      </template>
      <template v-else>
        <label>端口</label><input v-model.number="tcpPort" type="number" class="inp num" />
      </template>
      <label>超时</label><input v-model.number="timeout" type="number" class="inp num" /><span class="unit">ms</span>
      <button class="btn ghost" @click="clear">清空</button>
      <button class="btn ghost" @click="exportCsv">导出</button>
      <button v-if="!st.running" class="btn" @click="start">{{ tab === 'cont' ? '开始持续' : '开始 Ping' }}</button>
      <button v-else class="btn danger" @click="stop">停止</button>
    </div>
    <div class="pt-form2">
      <template v-if="tab !== 'tcp'">
        <label>包大小</label><input v-model.number="size" type="number" class="inp num" /><span class="unit">B</span>
        <button v-for="p in [32, 1024, 4096, 8192]" :key="p" class="chip" :class="{ active: size === p }" @click="size = p">{{ p >= 1024 ? (p / 1024) + 'KB' : p + 'B' }}</button>
      </template>
      <span class="spacer"></span>
      <button v-for="q in quick" :key="q.ip" class="chip" @click="target = q.ip">{{ q.label }}</button>
    </div>

    <div v-if="isMulti" class="pt-hint">{{ tab === 'batch' ? '批量 Ping：多个目标用逗号 / 空格 / 分号分隔，最多 256 个。' : '网段 Ping：填写 CIDR（如 192.168.0.0/24），自动展开网段内主机，最多 256 个。' }}</div>

    <template v-if="!isMulti">
    <div class="pt-kpis">
      <div class="kpi"><span>发送</span><b>{{ st.sent }}</b></div>
      <div class="kpi"><span>接收</span><b class="ok">{{ st.received }}</b></div>
      <div class="kpi"><span>丢包</span><b class="ok">{{ fmt(st.lossPct, 0) }}%</b></div>
      <div class="kpi"><span>平均</span><b>{{ fmt(st.avgMs, 0) }}<i>ms</i></b></div>
      <div class="kpi"><span>最小 / 最大</span><b>{{ fmt(st.minMs, 0) }} / {{ fmt(st.maxMs, 0) }}<i>ms</i></b></div>
      <div class="kpi"><span>抖动</span><b>{{ fmt(st.jitterMs, 0) }}<i>ms</i></b></div>
    </div>

    <div class="pt-grid">
      <div class="panel gauge-panel">
        <div class="panel-title">链路质量</div>
        <svg viewBox="0 0 100 60" class="gauge">
          <path d="M10 55 A40 40 0 0 1 90 55" fill="none" stroke="currentColor" stroke-opacity=".15" stroke-width="8" stroke-linecap="round" />
          <path d="M10 55 A40 40 0 0 1 90 55" fill="none" :stroke="qualityColor" stroke-width="8" stroke-linecap="round" :stroke-dasharray="`${quality * 1.256} 200`" />
        </svg>
        <div class="gauge-num">{{ quality }}</div>
        <div class="gauge-label" :style="{ color: qualityColor }">{{ qualityText }}</div>
        <div class="gauge-note">{{ qualityNote }}</div>
      </div>

      <div class="panel chart-panel">
        <div class="panel-title">时延曲线 <span class="legend"><i style="background:#10b981"></i>&lt;30 <i style="background:#34d399"></i>&lt;80 <i style="background:#f59e0b"></i>&lt;150 <i style="background:#ef4444"></i>超时</span></div>
        <svg viewBox="0 0 300 120" class="line">
          <g v-for="(gy, i) in [0, 30, 60, 90]" :key="i">
            <line x1="20" :x2="295" :y1="110 - gy" :y2="110 - gy" stroke="currentColor" stroke-opacity=".12" />
            <text x="4" :y="113 - gy" font-size="7" fill="currentColor" fill-opacity=".5">{{ Math.round(maxY * gy / 90) }}</text>
          </g>
          <polyline :points="linePoints" fill="none" stroke="#38bdf8" stroke-width="1.5" />
          <circle v-for="(p, i) in lineDots" :key="i" :cx="p.x" :cy="p.y" r="2" :fill="p.color" />
          <line x1="20" x2="295" :y1="avgY" :y2="avgY" stroke="#38bdf8" stroke-opacity=".5" stroke-dasharray="3 3" />
        </svg>
      </div>

      <div class="panel gauge-panel">
        <div class="panel-title">成功率</div>
        <svg viewBox="0 0 100 60" class="gauge">
          <path d="M10 55 A40 40 0 0 1 90 55" fill="none" stroke="currentColor" stroke-opacity=".15" stroke-width="8" stroke-linecap="round" />
          <path d="M10 55 A40 40 0 0 1 90 55" fill="none" stroke="#10b981" stroke-width="8" stroke-linecap="round" :stroke-dasharray="`${successPct * 1.256} 200`" />
        </svg>
        <div class="gauge-num">{{ fmt(successPct, 0) }}%</div>
        <div class="gauge-label">{{ st.received ? '可达' : '—' }}</div>
        <div class="gauge-note">{{ st.received }}/{{ st.sent }}</div>
      </div>
    </div>

    <div class="pt-grid2">
      <div class="panel">
        <div class="panel-title">逐包时延 · 色阶质量</div>
        <svg viewBox="0 0 300 90" class="bars">
          <line x1="20" y1="80" x2="295" y2="80" stroke="currentColor" stroke-opacity=".3" />
          <g v-for="(b, i) in bars" :key="i">
            <rect :x="24 + i * 12" :y="80 - b.h" width="8" :height="b.h" :fill="b.color" fill-opacity=".8" />
            <text :x="28 + i * 12" y="88" font-size="6" text-anchor="middle" fill="currentColor" fill-opacity=".5">#{{ b.seq }}</text>
          </g>
        </svg>
      </div>
      <div class="panel">
        <div class="panel-title">原始输出</div>
        <pre class="log">{{ (st.log || []).join('\n') || '等待…' }}</pre>
      </div>
    </div>
    </template>

    <template v-else>
      <div v-if="loading2" class="muted">扫描中…</div>
      <div v-else-if="multiResults.length" class="pt-multi">
        <div class="pt-kpis">
          <div class="kpi"><span>总数</span><b>{{ multiResults.length }}</b></div>
          <div class="kpi"><span>在线</span><b class="ok">{{ onlineCount }}</b></div>
          <div class="kpi"><span>离线</span><b class="bad">{{ multiResults.length - onlineCount }}</b></div>
          <div class="kpi"><span>成功率</span><b>{{ fmt(100 * onlineCount / multiResults.length, 0) }}%</b></div>
          <div class="kpi"><span>平均延迟</span><b>{{ fmt(avgOnline, 0) }}<i>ms</i></b></div>
        </div>
        <div class="pt-grid">
          <div class="panel">
            <div class="panel-title">在线分布</div>
            <svg viewBox="0 0 120 120" class="donut">
              <circle cx="60" cy="60" r="48" fill="none" stroke="currentColor" stroke-opacity=".15" stroke-width="14" />
              <circle cx="60" cy="60" r="48" fill="none" stroke="#10b981" stroke-width="14" :stroke-dasharray="`${301.6 * onlineCount / multiResults.length} 301.6`" transform="rotate(-90 60 60)" />
              <text x="60" y="58" text-anchor="middle" font-size="18" font-weight="700" fill="currentColor">{{ onlineCount }}</text>
              <text x="60" y="74" text-anchor="middle" font-size="9" fill="currentColor" fill-opacity=".6">/ {{ multiResults.length }} 在线</text>
            </svg>
          </div>
          <div class="panel">
            <div class="panel-title">在线主机时延</div>
            <svg viewBox="0 0 300 110" class="bars">
              <line x1="20" y1="90" x2="295" y2="90" stroke="currentColor" stroke-opacity=".3" />
              <g v-for="(b, i) in multiBars" :key="i">
                <rect :x="24 + i * 18" :y="90 - b.h" width="12" :height="b.h" fill="#10b981" fill-opacity=".7" />
                <text :x="30 + i * 18" y="100" font-size="6" text-anchor="middle" fill="currentColor" fill-opacity=".5">{{ b.label }}</text>
              </g>
            </svg>
          </div>
        </div>
        <div v-if="tab === 'subnet'" class="panel">
          <div class="panel-title">主机地图 · 绿=在线 · 红=离线 · 点击查看详情</div>
          <div class="hostmap">
            <button v-for="h in hostMap" :key="h.n" class="hm" :class="h.alive ? 'on' : 'off'" :title="h.ip + ' · ' + (h.alive ? h.avg + ' ms' : '离线')" @click="selHost = h.ip">{{ h.n }}</button>
          </div>
          <div v-if="selHost" class="muted" style="margin-top:6px">{{ selHost }} · {{ selHostInfo }}</div>
        </div>
        <table class="tbl">
          <tr><th>序号</th><th>主机</th><th>在线</th><th>平均ms</th><th>最小ms</th><th>最大ms</th><th>丢失%</th><th>状态</th></tr>
          <tr v-for="(r, i) in multiResults" :key="r.target">
            <td>{{ i + 1 }}</td><td>{{ r.target }}</td>
            <td :class="r.alive ? 'ok' : 'bad'">{{ r.alive ? '是' : '否' }}</td>
            <td>{{ fmt(r.avgMs, 0) }}</td><td>{{ fmt(r.minMs, 0) }}</td><td>{{ fmt(r.maxMs, 0) }}</td>
            <td>{{ fmt(r.lossPct, 0) }}</td>
            <td :class="r.alive ? 'ok' : 'muted'">{{ r.alive ? '在线' : '离线' }}</td>
          </tr>
        </table>
      </div>
      <div v-else class="muted">输入目标后开始</div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { NetopsPingStart, NetopsPingStatus, NetopsPingStop, NetopsPingMulti } from '../../bindings/github.com/junzhoublog/timdft/app'

const tabs = [
  { key: 'single', label: '单个 Ping' },
  { key: 'cont', label: '持续 Ping' },
  { key: 'batch', label: '批量 Ping' },
  { key: 'subnet', label: '网段 Ping' },
  { key: 'tcp', label: 'TCP Ping' },
]
const quick = [
  { label: '阿里 DNS', ip: '223.5.5.5' },
  { label: '腾讯 DNS', ip: '119.29.29.29' },
  { label: '百度', ip: 'www.baidu.com' },
  { label: '本机', ip: '127.0.0.1' },
]
const tab = ref('single')
const target = ref('223.5.5.5')
const count = ref(4)
const timeout = ref(3000)
const size = ref(32)
const tcpPort = ref(443)
const jobId = ref('')
const multiResults = ref<any[]>([])
const isMulti = computed(() => tab.value === 'batch' || tab.value === 'subnet')
const targetHint = computed(() => (tab.value === 'batch' ? '192.168.0.1,192.168.0.10,192.168.0.20' : tab.value === 'subnet' ? '192.168.0.0/24' : tab.value === 'tcp' ? '192.168.0.1' : '223.5.5.5'))
const st = ref<any>({ sent: 0, received: 0, lossPct: 0, minMs: 0, maxMs: 0, avgMs: 0, jitterMs: 0, running: false, samples: [], log: [] })
let timer: any = null

const fmt = (v: any, d = 1) => (v === undefined || v === null || Number.isNaN(Number(v)) ? '-' : Number(v).toFixed(d))
const successPct = computed(() => st.value.sent ? 100 * st.value.received / st.value.sent : 0)
const quality = computed(() => {
  if (!st.value.sent) return 0
  let q = 100
  q -= st.value.lossPct * 1.2
  q -= Math.max(0, st.value.avgMs - 30) * 0.3
  q -= Math.max(0, st.value.jitterMs - 10) * 0.5
  return Math.max(0, Math.min(100, Math.round(q)))
})
const qualityColor = computed(() => quality.value >= 80 ? '#10b981' : quality.value >= 50 ? '#f59e0b' : '#ef4444')
const qualityText = computed(() => quality.value >= 80 ? '优秀' : quality.value >= 50 ? '一般' : '较差')
const qualityNote = computed(() => quality.value >= 80 ? '链路稳定，时延与丢包表现良好' : quality.value >= 50 ? '存在轻微异常，建议观察' : '丢包/时延偏高，建议排查')

const samples = computed(() => st.value.samples || [])
const maxY = computed(() => Math.max(30, ...samples.value.map((s: any) => s.ok ? s.rttMs : 0)) * 1.2)
const rttColor = (ms: number, ok: boolean) => !ok ? '#ef4444' : ms < 30 ? '#10b981' : ms < 80 ? '#34d399' : ms < 150 ? '#f59e0b' : '#ef4444'
const lineDots = computed(() => samples.value.slice(-60).map((s: any, i: number, arr: any[]) => ({
  x: 20 + (275 * i / Math.max(1, arr.length - 1)),
  y: 110 - Math.min(90, 90 * (s.ok ? s.rttMs : maxY.value) / maxY.value),
  color: rttColor(s.rttMs, s.ok),
})))
const linePoints = computed(() => lineDots.value.map(p => `${p.x},${p.y}`).join(' '))
const avgY = computed(() => 110 - Math.min(90, 90 * st.value.avgMs / maxY.value))
const bars = computed(() => samples.value.slice(-22).map((s: any) => ({
  seq: s.seq,
  h: s.ok ? Math.max(2, Math.round(70 * s.rttMs / maxY.value)) : 70,
  color: rttColor(s.rttMs, s.ok),
})))

async function poll() {
  if (!jobId.value) return
  st.value = await NetopsPingStatus(jobId.value)
  if (!st.value.running && timer) { clearInterval(timer); timer = null }
}
async function start() {
  clear()
  if (isMulti.value) {
    loading2.value = true
    multiResults.value = await NetopsPingMulti(target.value.trim(), count.value, timeout.value, size.value)
    loading2.value = false
    return
  }
  const c = tab.value === 'cont' ? 0 : count.value
  const port = tab.value === 'tcp' ? tcpPort.value : 0
  jobId.value = await NetopsPingStart(target.value.trim(), c, 1000, timeout.value, size.value, port)
  st.value.running = true
  timer = setInterval(poll, 500)
  poll()
}
const loading2 = ref(false)
const selHost = ref('')
const onlineCount = computed(() => multiResults.value.filter((r: any) => r.alive).length)
const avgOnline = computed(() => {
  const on = multiResults.value.filter((r: any) => r.alive)
  return on.length ? on.reduce((a: number, r: any) => a + r.avgMs, 0) / on.length : 0
})
const multiBars = computed(() => {
  const on = multiResults.value.filter((r: any) => r.alive).slice(0, 15)
  const max = Math.max(1, ...on.map((r: any) => r.avgMs))
  return on.map((r: any) => ({ label: String(r.target).split('.').pop(), h: Math.max(2, Math.round(70 * r.avgMs / max)) }))
})
const hostMap = computed(() => multiResults.value.map((r: any) => ({
  n: String(r.target).split('.').pop(), ip: r.target, alive: r.alive, avg: Math.round(r.avgMs),
})))
const selHostInfo = computed(() => {
  const r = multiResults.value.find((x: any) => x.target === selHost.value)
  return r ? (r.alive ? `在线 · 平均 ${Math.round(r.avgMs)} ms · 丢包 ${Math.round(r.lossPct)}%` : '离线') : ''
})
function stop() { if (jobId.value) NetopsPingStop(jobId.value) }
function clear() {
  if (timer) { clearInterval(timer); timer = null }
  if (jobId.value) NetopsPingStop(jobId.value)
  jobId.value = ''
  multiResults.value = []
  st.value = { sent: 0, received: 0, lossPct: 0, minMs: 0, maxMs: 0, avgMs: 0, jitterMs: 0, running: false, samples: [], log: [] }
}
function exportCsv() {
  const rows = [['seq', 'rttMs', 'ok']]
  samples.value.forEach((s: any) => rows.push([String(s.seq), String(s.rttMs), String(s.ok)]))
  const blob = new Blob(['﻿' + rows.map(r => r.join(',')).join('\n')], { type: 'text/csv' })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = 'ping.csv'
  a.click()
  URL.revokeObjectURL(a.href)
}
onUnmounted(() => { if (timer) clearInterval(timer) })
</script>

<style scoped>
.pt-multi { display: flex; flex-direction: column; gap: 12px; }
.donut { width: 130px; height: 130px; display: block; margin: 0 auto; }
.hostmap { display: grid; grid-template-columns: repeat(auto-fill, minmax(30px, 1fr)); gap: 3px; }
.hm { padding: 3px 0; font-size: 10px; border: none; border-radius: 3px; cursor: pointer; color: #fff; }
.hm.on { background: #10b981; }
.hm.off { background: #ef4444; opacity: .55; }
.kpi b.bad { color: var(--el-color-danger, #ef4444); }
.pt-hint { font-size: 11px; opacity: .65; margin-top: -4px; }
.tbl { border-collapse: collapse; width: 100%; font-size: 12px; }
.tbl th, .tbl td { padding: 4px 10px; border-bottom: 1px solid var(--el-border-color, rgba(127,127,127,.15)); text-align: left; }
.ok { color: var(--el-color-success, #10b981); }
.pt { display: flex; flex-direction: column; gap: 12px; height: 100%; min-height: 0; overflow-y: auto; }
.pt-tabs { display: flex; gap: 6px; }
.pt-tab { padding: 6px 14px; border-radius: 6px; border: 1px solid var(--el-border-color, rgba(127,127,127,.3)); background: transparent; color: inherit; cursor: pointer; }
.pt-tab.active { background: var(--el-color-primary-light-9, rgba(16,185,129,.15)); border-color: var(--el-color-primary, #10b981); font-weight: 600; }
.pt-form, .pt-form2 { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.pt-form label, .pt-form2 label { font-size: 12px; opacity: .7; }
.inp { padding: 6px 10px; border: 1px solid var(--el-border-color, rgba(127,127,127,.35)); border-radius: 6px; background: var(--el-fill-color-blank, transparent); color: inherit; }
.inp.grow { flex: 1; min-width: 160px; }
.inp.num { width: 76px; }
.unit { font-size: 12px; opacity: .6; }
.spacer { flex: 1; }
.btn { padding: 6px 16px; border-radius: 6px; border: 1px solid var(--el-color-primary, #10b981); background: var(--el-color-primary, #10b981); color: #fff; cursor: pointer; }
.btn.ghost { background: transparent; color: inherit; border-color: var(--el-border-color, rgba(127,127,127,.35)); }
.btn.danger { background: var(--el-color-danger, #ef4444); border-color: var(--el-color-danger, #ef4444); }
.chip { padding: 3px 10px; border-radius: 999px; border: 1px solid var(--el-border-color, rgba(127,127,127,.3)); background: transparent; color: inherit; cursor: pointer; font-size: 11px; }
.chip.active { border-color: var(--el-color-primary, #10b981); }
.pt-kpis { display: grid; grid-template-columns: repeat(6, 1fr); gap: 10px; }
.kpi { border: 1px solid var(--el-border-color, rgba(127,127,127,.2)); border-radius: 8px; padding: 8px 12px; display: flex; flex-direction: column; }
.kpi span { font-size: 11px; opacity: .6; }
.kpi b { font-size: 18px; }
.kpi b.ok { color: var(--el-color-success, #10b981); }
.kpi i { font-size: 11px; opacity: .6; font-style: normal; margin-left: 2px; }
.pt-grid { display: grid; grid-template-columns: .7fr 1.6fr .7fr; gap: 12px; }
.pt-grid2 { display: grid; grid-template-columns: 1.4fr 1fr; gap: 12px; }
.panel { border: 1px solid var(--el-border-color, rgba(127,127,127,.2)); border-radius: 8px; padding: 12px; display: flex; flex-direction: column; min-height: 0; }
.panel-title { font-size: 12px; font-weight: 600; opacity: .8; margin-bottom: 8px; display: flex; justify-content: space-between; }
.legend { font-weight: 400; font-size: 10px; opacity: .7; display: flex; gap: 6px; align-items: center; }
.legend i { width: 8px; height: 8px; border-radius: 2px; display: inline-block; }
.gauge { width: 120px; margin: 0 auto; color: var(--el-color-primary, #10b981); }
.gauge-num { text-align: center; font-size: 26px; font-weight: 700; margin-top: -34px; }
.gauge-label { text-align: center; font-size: 13px; font-weight: 600; }
.gauge-note { text-align: center; font-size: 11px; opacity: .6; margin-top: 14px; }
.line, .bars { width: 100%; color: var(--el-color-primary, #10b981); }
.log { flex: 1; min-height: 120px; max-height: 220px; overflow-y: auto; font-size: 11px; opacity: .8; white-space: pre-wrap; background: var(--el-fill-color, rgba(127,127,127,.08)); border-radius: 6px; padding: 8px; }
</style>