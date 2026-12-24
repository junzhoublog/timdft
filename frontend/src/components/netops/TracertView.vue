<template>
  <div class="nop">
    <div class="nop-bar">
      <label>目标<input v-model="target" class="nop-inp wide" placeholder="请输入目标主机" :disabled="running" @keyup.enter="start" /></label>
      <label>最大跳数<input v-model.number="maxHops" type="number" min="1" max="64" class="nop-inp num" :disabled="running" /></label>
      <label class="nop-chip" style="cursor:pointer"><input v-model="fast" type="checkbox" :disabled="running" /> 快速（tracert -d）</label>
      <button class="nop-btn ghost" :disabled="running" @click="clear">清空</button>
      <button class="nop-btn ghost" :disabled="!state" @click="exportReport">导出</button>
      <button v-if="running" class="nop-btn ghost" @click="stop">停止</button>
      <button v-else class="nop-btn" @click="start">开始追踪</button>
    </div>
    <div class="nop-bar">
      <button v-for="q in quick" :key="q.ip" class="nop-chip" :class="{ active: target === q.ip }" :disabled="running" @click="target = q.ip">{{ q.label }}</button>
    </div>
    <div class="nop-muted">目标：{{ target || '—' }} · 最大跳数 {{ maxHops }} · {{ fast ? '快速 tracert -d' : '解析主机名' }}</div>

    <div v-if="error" class="nop-err">{{ error }}</div>
    <template v-if="state">
      <div class="nop-verdict" :class="state.reached ? 'good' : state.running ? 'neutral' : state.stopped ? 'warn' : 'bad'">
        目标 IP {{ state.targetIp || '—' }} · 跳数 {{ state.hopCount }} · {{ state.stopped ? '已停止' : state.reached ? '已到达' : state.running ? '追踪中' : '未到达' }} · 末跳 {{ state.totalMs ? state.totalMs.toFixed(1) : '—' }} ms
      </div>
      <div class="nop-kpis">
        <div class="nop-kpi"><span>目标 IP</span><b style="font-size:13px">{{ state.targetIp || '—' }}</b></div>
        <div class="nop-kpi"><span>已发现跳数</span><b>{{ state.hopCount }}</b></div>
        <div class="nop-kpi"><span>是否到达</span><b :class="state.reached ? 'ok' : state.running ? '' : 'warn'" style="font-size:13px">{{ state.stopped ? '已停止' : state.reached ? '已到达' : state.running ? '追踪中' : '未到达' }}</b></div>
        <div class="nop-kpi"><span>末跳时延</span><b>{{ state.totalMs ? state.totalMs.toFixed(1) : '—' }}<small style="font-size:10px"> ms</small></b></div>
      </div>

      <div class="nop-panel">
        <div class="nop-title">路径时延曲线</div>
        <svg v-if="hops.length" viewBox="0 0 600 170" style="width:100%;height:180px;color:var(--el-color-primary,#10b981)">
          <line x1="34" y1="135" x2="590" y2="135" stroke="currentColor" stroke-opacity=".3" />
          <line x1="34" y1="20" x2="34" y2="135" stroke="currentColor" stroke-opacity=".3" />
          <text x="8" y="26" font-size="9" fill="currentColor" fill-opacity=".6">{{ maxRtt.toFixed(0) }}</text>
          <text x="8" y="138" font-size="9" fill="currentColor" fill-opacity=".6">0</text>
          <g v-for="(b, i) in timeoutBands" :key="'t' + i">
            <rect :x="b.x - 6" y="20" width="12" height="115" fill="currentColor" fill-opacity=".12" />
            <text :x="b.x" y="16" font-size="8" text-anchor="middle" fill="currentColor" fill-opacity=".7">超时</text>
          </g>
          <polyline v-for="(seg, i) in segments" :key="'s' + i" :points="seg" fill="none" stroke="currentColor" stroke-width="2" stroke-opacity=".8" />
          <g v-for="(p, i) in points" :key="'p' + i">
            <circle :cx="p.x" :cy="p.y" r="3.5" fill="currentColor" :fill-opacity="sel === p.ttl ? 1 : .7" style="cursor:pointer" @click="sel = p.ttl">
              <title>跳 {{ p.ttl }}&#10;{{ p.ip || '—' }}&#10;{{ p.avg }} ms</title>
            </circle>
            <text :x="p.x" y="150" font-size="8" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ p.ttl }}</text>
          </g>
        </svg>
        <div v-else class="nop-muted">开始后按跳绘制 RTT</div>
      </div>

      <div class="nop-panel">
        <div class="nop-title">跳点列表</div>
        <div class="nop-bar" v-if="hops.length">
          <button v-for="h in hops" :key="h.ttl" class="nop-chip" :class="{ active: sel === h.ttl }" @click="sel = h.ttl">
            跳 {{ h.ttl }}<span v-if="h.timeout"> · 超时</span>
          </button>
        </div>
        <div v-else class="nop-muted">等待跳点…</div>
        <template v-if="selected">
          <table class="nop-tbl" style="margin-top:10px">
            <tr><th>跳</th><th>主机名</th><th>IP</th><th>三次探测</th><th>平均 ms</th><th>归属地</th><th>运营商</th></tr>
            <tr>
              <td>{{ selected.ttl }}</td>
              <td>{{ selected.hostname || '—' }}</td>
              <td>{{ selected.ip || '—' }}</td>
              <td>{{ probeText(selected) }}</td>
              <td>{{ selected.timeout ? '超时' : fmt(selected.avgMs) }}</td>
              <td>{{ selected.geo || '—' }}</td>
              <td>{{ selected.isp || '—' }}<span v-if="selected.as" class="nop-muted"> · {{ selected.as }}</span></td>
            </tr>
          </table>
        </template>
      </div>

      <div class="nop-panel nop-scroll">
        <div class="nop-title">跳点明细 · {{ hops.length }}</div>
        <table class="nop-tbl">
          <tr><th>跳</th><th>主机名</th><th>IP</th><th>超时</th><th>平均 ms</th><th>三次探测 ms</th><th>归属地</th><th>运营商</th></tr>
          <tr v-for="h in hops" :key="h.ttl" :style="{ opacity: h.timeout ? .55 : 1 }">
            <td>{{ h.ttl }}</td>
            <td>{{ h.hostname || '—' }}</td>
            <td>{{ h.ip || '—' }}</td>
            <td>{{ h.timeout ? '是' : '否' }}</td>
            <td>{{ h.timeout ? '—' : fmt(h.avgMs) }}</td>
            <td>{{ probeText(h) }}</td>
            <td>{{ h.geo || '—' }}</td>
            <td class="nop-muted">{{ h.isp || '—' }}</td>
          </tr>
          <tr v-if="!hops.length"><td colspan="8" class="nop-muted">等待跳点…</td></tr>
        </table>
      </div>
    </template>
    <div v-else-if="!running" class="nop-muted">输入目标后点击开始追踪</div>

    <div class="nop-panel">
      <div class="nop-title">原始输出</div>
      <pre class="nop-log" ref="logEl">{{ (state?.lines || []).join('\n') || '等待开始…' }}</pre>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref } from 'vue'
import { NetopsTracertStart, NetopsTracertStatus, NetopsTracertStop } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'
import './netops.css'

const quick = [
  { label: '阿里 DNS', ip: '223.5.5.5' },
  { label: '腾讯 DNS', ip: '119.29.29.29' },
  { label: '百度', ip: 'www.baidu.com' },
]
const target = ref('223.5.5.5')
const maxHops = ref(30)
const fast = ref(true)
const running = ref(false)
const error = ref('')
const jobId = ref('')
const state = ref<any>(null)
const sel = ref<number | null>(null)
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
const maxRtt = computed(() => Math.max(1, ...hops.value.map((h: any) => Number(h.avgMs) || 0)))
const xOf = (i: number) => 40 + (hops.value.length > 1 ? i * (545 / (hops.value.length - 1)) : 0)
const yOf = (v: number) => 135 - (Math.max(0, v) / maxRtt.value) * 110
const points = computed(() => hops.value.map((h: any, i: number) => ({
  ttl: h.ttl, ip: h.ip, avg: h.timeout ? '超时' : fmt(h.avgMs),
  x: xOf(i), y: yOf(Number(h.avgMs) || 0), timeout: !!h.timeout,
})).filter((p: any) => !p.timeout))
const timeoutBands = computed(() => hops.value.map((h: any, i: number) => ({ h, i })).filter((x: any) => x.h.timeout).map((x: any) => ({ x: xOf(x.i) })))
const segments = computed(() => {
  const out: string[] = []
  let cur: string[] = []
  hops.value.forEach((h: any, i: number) => {
    if (h.timeout || !(Number(h.avgMs) > 0)) {
      if (cur.length > 1) out.push(cur.join(' '))
      cur = []
      return
    }
    cur.push(`${xOf(i).toFixed(1)},${yOf(Number(h.avgMs)).toFixed(1)}`)
  })
  if (cur.length > 1) out.push(cur.join(' '))
  return out
})

async function poll() {
  if (!jobId.value) return
  try {
    const st = await NetopsTracertStatus(jobId.value)
    state.value = st
    running.value = !!st.running
    if (sel.value === null && st.hops?.length) sel.value = st.hops[st.hops.length - 1].ttl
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
  try {
    jobId.value = await NetopsTracertStart(target.value.trim(), maxHops.value, 800, fast.value, true)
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
  grace = 0
}
function exportReport() {
  const st = state.value
  if (!st) return
  const rows = (st.hops || []).map((h: any) => `${h.ttl}\t${h.hostname || ''}\t${h.ip || ''}\t${h.timeout ? '超时' : fmt(h.avgMs)}\t${probeText(h)}\t${h.geo || ''}\t${h.isp || ''}`).join('\n')
  downloadText(`路由追踪-${stamp()}.txt`,
    `目标：${st.target} · 最大跳数 ${st.maxHops} · ${st.fast ? '快速 tracert -d' : '解析主机名'}\n目标 IP ${st.targetIp || '—'} · 跳数 ${st.hopCount} · ${st.stopped ? '已停止' : st.reached ? '已到达' : '未到达'} · 末跳 ${fmt(st.totalMs)} ms\n\n跳\t主机名\tIP\t平均ms\t三次探测\t归属地\t运营商\n${rows}\n\n${(st.lines || []).join('\n')}`)
}
onUnmounted(() => { stopPolling(); if (jobId.value) NetopsTracertStop(jobId.value) })
</script>