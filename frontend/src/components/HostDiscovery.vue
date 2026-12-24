<template>
  <div class="hd">
    <div class="hd-tabs">
      <button class="hd-tab" :class="{ active: hdTab === 'result' }" @click="hdTab = 'result'">扫描结果</button>
      <button class="hd-tab" :class="{ active: hdTab === 'topo' }" @click="hdTab = 'topo'">局域网拓扑</button>
      <button class="hd-tab" :class="{ active: hdTab === 'wol' }" @click="hdTab = 'wol'">远程唤醒</button>
    </div>

    <div v-if="hdTab === 'result'" class="hd-body">
    <div class="hd-form">
      <label>网段</label>
      <input v-model="cidr" class="inp grow" placeholder="192.168.0.0/24" />
      <label>方式</label>
      <select v-model="mode" class="inp">
        <option value="tcp">TCP（推荐）</option>
        <option value="ping">Ping</option>
        <option value="mixed">混合</option>
      </select>
      <label>线程</label>
      <input v-model.number="threads" type="number" class="inp num" />
      <label>超时</label>
      <input v-model.number="timeout" type="number" class="inp num" /><span class="unit">ms</span>
      <button class="btn ghost" @click="clear">清空</button>
      <button class="btn ghost" @click="exportCsv">导出</button>
      <button v-if="!state.running" class="btn" @click="start">开始扫描</button>
      <button v-else class="btn danger" @click="stop">停止</button>
    </div>

    <div class="hd-progress"><div class="hd-progress-bar" :style="{ width: pct + '%' }"></div></div>

    <div class="hd-kpis">
      <div class="kpi"><span>进度</span><b>{{ pct }}%</b><i>{{ state.done }}/{{ state.total || '—' }}</i></div>
      <div class="kpi"><span>存活</span><b class="ok">{{ state.alive }}</b><i>&nbsp;</i></div>
      <div class="kpi"><span>网关</span><b>{{ state.gateway || '—' }}</b><i>&nbsp;</i></div>
      <div class="kpi"><span>耗时</span><b>{{ state.elapsedMs ? (state.elapsedMs / 1000).toFixed(1) + 's' : '—' }}</b><i>&nbsp;</i></div>
    </div>

    <div class="hd-chips">
      <button v-for="c in chips" :key="c.key" class="chip" :class="{ active: filter === c.key }" @click="filter = c.key">
        <span class="dot" :style="{ background: c.color }"></span>{{ c.label }} {{ count(c.key) }}
      </button>
    </div>

    <div class="hd-grid">
      <div class="hd-hosts panel">
        <div class="panel-title">存活主机 · 点击查看详情</div>
        <div v-if="!filtered.length" class="empty">开始扫描后显示主机卡片</div>
        <div class="host-cards">
          <div v-for="h in filtered" :key="h.ip" class="host-card" :class="{ sel: selected === h.ip }" @click="selected = h.ip">
            <div class="hc-top"><b>{{ h.ip }}</b><span class="role" :style="{ color: roleColor(h.role) }">{{ h.role }}</span></div>
            <div class="hc-name">{{ h.hostname || '未知主机名' }}</div>
            <div class="hc-meta"><span>{{ h.rttMs }}ms</span><span>{{ h.method }}</span></div>
            <div class="hc-mac">{{ h.mac || '—' }}<template v-if="h.vendor"> · {{ h.vendor }}</template></div>
          </div>
        </div>
      </div>

      <div class="hd-right">
        <div class="panel donut-panel">
          <div class="panel-title">角色分布</div>
          <svg viewBox="0 0 100 100" class="donut">
            <circle cx="50" cy="50" r="34" fill="none" stroke="currentColor" stroke-opacity=".15" stroke-width="14" />
            <circle v-for="(seg, i) in donutSegs" :key="i" cx="50" cy="50" r="34" fill="none" :stroke="seg.color" stroke-width="14"
              :stroke-dasharray="seg.dash" :stroke-dashoffset="seg.off" transform="rotate(-90 50 50)" />
          </svg>
          <div class="donut-legend">{{ state.alive ? '' : '暂无' }}</div>
        </div>
        <div class="panel">
          <div class="panel-title">时延（当前筛选）</div>
          <svg viewBox="0 0 200 90" class="bars">
            <line x1="20" y1="80" x2="195" y2="80" stroke="currentColor" stroke-opacity=".3" />
            <g v-for="(b, i) in bars" :key="i">
              <rect :x="24 + i * 18" :y="80 - b.h" width="10" :height="b.h" fill="currentColor" fill-opacity=".6" />
              <text :x="29 + i * 18" y="88" font-size="6" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ b.label }}</text>
            </g>
          </svg>
        </div>
      </div>

      <div class="hd-detail panel">
        <div class="panel-title">主机详情</div>
        <template v-if="sel">
          <div class="d-ip">{{ sel.ip }}</div>
          <div class="d-name">{{ sel.hostname || '未知主机名' }}</div>
          <div class="d-tags"><span class="tag">{{ sel.role }}</span><span class="tag">{{ sel.method }}</span><span class="tag">{{ sel.rttMs }} ms</span></div>
          <div class="d-row"><span>MAC</span><b>{{ sel.mac || '—' }}</b></div>
          <div class="d-row"><span>厂商</span><b>{{ sel.vendor || '—' }}</b></div>
          <div class="d-row"><span>开放端口</span><b>{{ (sel.ports || []).join(', ') || '—' }}</b></div>
        </template>
        <div v-else class="empty">选择左侧主机卡片</div>
        <div class="panel-title log-title">实时日志</div>
        <pre class="log">{{ (state.log || []).join('\n') || '等待…' }}</pre>
      </div>
    </div>
    </div>

    <div v-else-if="hdTab === 'topo'" class="panel topo-panel">
      <div class="panel-title">局域网拓扑（网关 → 存活主机）</div>
      <svg viewBox="0 0 400 240" class="topo">
        <g v-for="(h, i) in topoHosts" :key="h.ip">
          <line x1="60" y1="120" :x2="topoX(i)" :y2="topoY(i)" stroke="currentColor" stroke-opacity=".3" />
          <circle :cx="topoX(i)" :cy="topoY(i)" r="10" :fill="roleColor(h.role)" fill-opacity=".8" />
          <text :x="topoX(i)" :y="topoY(i) + 20" font-size="8" text-anchor="middle" fill="currentColor" fill-opacity=".7">{{ h.ip.split('.').pop() }}</text>
        </g>
        <circle cx="60" cy="120" r="14" fill="#d4a017" />
        <text x="60" y="145" font-size="9" text-anchor="middle" fill="currentColor">{{ state.gateway || '网关' }}</text>
      </svg>
      <div v-if="!topoHosts.length" class="empty">先扫描后显示拓扑</div>
    </div>

    <div v-else class="panel wol-panel">
      <div class="panel-title">远程唤醒（WOL magic packet）</div>
      <div class="hd-form">
        <label>MAC</label><input v-model="wolMac" class="inp grow" placeholder="00-e0-4c-27-62-28" />
        <label>广播地址</label><input v-model="wolBcast" class="inp" placeholder="255.255.255.255" />
        <button class="btn" @click="sendWol">发送唤醒</button>
      </div>
      <div class="wol-msg">{{ wolMsg }}</div>
      <div class="hd-chips">
        <button v-for="h in state.hosts" :key="h.ip" class="chip" @click="wolMac = h.mac">{{ h.ip }} {{ h.mac }}</button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { NetopsHostScanStart, NetopsHostScanStatus, NetopsHostScanStop, NetopsWakeOnLan } from '../../bindings/github.com/junzhoublog/timdft/app'

const cidr = ref('192.168.0.0/24')
const mode = ref('tcp')
const threads = ref(50)
const timeout = ref(2000)
const jobId = ref('')
const state = ref<any>({ done: 0, total: 0, alive: 0, running: false, hosts: [], log: [] })
const filter = ref('all')
const selected = ref('')
const hdTab = ref('result')
const wolMac = ref('')
const wolBcast = ref('255.255.255.255')
const wolMsg = ref('')
const topoHosts = computed(() => (state.value.hosts || []).slice(0, 12))
const topoX = (i: number) => 140 + (i % 4) * 80
const topoY = (i: number) => 50 + Math.floor(i / 4) * 70
async function sendWol() {
  try {
    await NetopsWakeOnLan(wolMac.value.trim(), wolBcast.value.trim())
    wolMsg.value = '已发送 WOL magic packet → ' + wolMac.value
  } catch (e: any) {
    wolMsg.value = '发送失败: ' + (e?.message || e)
  }
}
let timer: any = null

const chips = [
  { key: 'all', label: '全部', color: '#8a8f98' },
  { key: '网关', label: '网关', color: '#d4a017' },
  { key: '存储', label: '存储', color: '#3b82f6' },
  { key: '打印机', label: '打印机', color: '#8b5cf6' },
  { key: '监控', label: '监控', color: '#ef4444' },
  { key: '网络设备', label: '网络设备', color: '#10b981' },
  { key: '主机', label: '主机', color: '#9ca3af' },
]
const roleColor = (r: string) => chips.find(c => c.key === r)?.color || '#9ca3af'
const count = (k: string) => k === 'all' ? (state.value.hosts || []).length : (state.value.hosts || []).filter((h: any) => h.role === k).length
const filtered = computed(() => filter.value === 'all' ? (state.value.hosts || []) : (state.value.hosts || []).filter((h: any) => h.role === filter.value))
const sel = computed(() => (state.value.hosts || []).find((h: any) => h.ip === selected.value))
const pct = computed(() => state.value.total ? Math.round(100 * state.value.done / state.value.total) : 0)

const CIRC = 2 * Math.PI * 34
const donutSegs = computed(() => {
  const hosts = state.value.hosts || []
  if (!hosts.length) return []
  const groups: Record<string, number> = {}
  hosts.forEach((h: any) => { groups[h.role] = (groups[h.role] || 0) + 1 })
  let acc = 0
  return Object.entries(groups).map(([role, n]) => {
    const frac = n / hosts.length
    const seg = { color: roleColor(role), dash: `${frac * CIRC} ${CIRC}`, off: -acc * CIRC }
    acc += frac
    return seg
  })
})
const bars = computed(() => {
  const hs = filtered.value.slice(0, 9)
  const max = Math.max(1, ...hs.map((h: any) => h.rttMs))
  return hs.map((h: any) => ({ label: h.ip.split('.').pop(), h: Math.max(2, Math.round(70 * h.rttMs / max)) }))
})

async function poll() {
  if (!jobId.value) return
  state.value = await NetopsHostScanStatus(jobId.value)
  if (!state.value.running && timer) { clearInterval(timer); timer = null }
}
async function start() {
  clear()
  jobId.value = await NetopsHostScanStart(cidr.value.trim(), mode.value, threads.value, timeout.value)
  state.value.running = true
  timer = setInterval(poll, 500)
  poll()
}
function stop() { if (jobId.value) NetopsHostScanStop(jobId.value) }
function clear() {
  if (timer) { clearInterval(timer); timer = null }
  if (jobId.value) NetopsHostScanStop(jobId.value)
  jobId.value = ''
  state.value = { done: 0, total: 0, alive: 0, running: false, hosts: [], log: [] }
  selected.value = ''
}
function exportCsv() {
  const rows = [['ip', 'hostname', 'mac', 'vendor', 'role', 'rttMs', 'method', 'ports']]
  ;(state.value.hosts || []).forEach((h: any) => rows.push([h.ip, h.hostname || '', h.mac || '', h.vendor || '', h.role, String(h.rttMs), h.method, (h.ports || []).join('|')]))
  const blob = new Blob(['﻿' + rows.map(r => r.join(',')).join('\n')], { type: 'text/csv' })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = 'host-discovery.csv'
  a.click()
  URL.revokeObjectURL(a.href)
}
onUnmounted(() => { if (timer) clearInterval(timer) })
</script>

<style scoped>
.hd-body { display: flex; flex-direction: column; gap: 12px; min-height: 0; }
.topo { width: 100%; max-height: 300px; color: var(--el-color-primary, #10b981); }
.wol-msg { font-size: 12px; opacity: .8; margin: 8px 0; }
.hd { display: flex; flex-direction: column; gap: 12px; height: 100%; min-height: 0; overflow-y: auto; }
.hd-tabs { display: flex; gap: 6px; }
.hd-tab { padding: 6px 14px; border-radius: 6px; border: 1px solid var(--el-border-color, rgba(127,127,127,.3)); background: transparent; color: inherit; cursor: pointer; }
.hd-tab.active { background: var(--el-color-primary-light-9, rgba(16,185,129,.15)); border-color: var(--el-color-primary, #10b981); font-weight: 600; }
.hd-tab:disabled { opacity: .45; cursor: default; }
.hd-form { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.hd-form label { font-size: 12px; opacity: .7; }
.inp { padding: 6px 10px; border: 1px solid var(--el-border-color, rgba(127,127,127,.35)); border-radius: 6px; background: var(--el-fill-color-blank, transparent); color: inherit; }
.inp.grow { flex: 1; min-width: 160px; }
.inp.num { width: 70px; }
.unit { font-size: 12px; opacity: .6; }
.btn { padding: 6px 16px; border-radius: 6px; border: 1px solid var(--el-color-primary, #10b981); background: var(--el-color-primary, #10b981); color: #fff; cursor: pointer; }
.btn.ghost { background: transparent; color: inherit; border-color: var(--el-border-color, rgba(127,127,127,.35)); }
.btn.danger { background: var(--el-color-danger, #ef4444); border-color: var(--el-color-danger, #ef4444); }
.hd-progress { height: 6px; border-radius: 3px; background: var(--el-fill-color, rgba(127,127,127,.15)); overflow: hidden; }
.hd-progress-bar { height: 100%; background: var(--el-color-primary, #10b981); transition: width .3s; }
.hd-kpis { display: grid; grid-template-columns: repeat(4, 1fr); gap: 12px; }
.kpi { border: 1px solid var(--el-border-color, rgba(127,127,127,.2)); border-radius: 8px; padding: 10px 14px; display: flex; flex-direction: column; }
.kpi span { font-size: 11px; opacity: .6; }
.kpi b { font-size: 20px; }
.kpi b.ok { color: var(--el-color-success, #10b981); }
.kpi i { font-size: 11px; opacity: .5; font-style: normal; }
.hd-chips { display: flex; gap: 8px; flex-wrap: wrap; }
.chip { display: flex; align-items: center; gap: 6px; padding: 4px 12px; border-radius: 999px; border: 1px solid var(--el-border-color, rgba(127,127,127,.3)); background: transparent; color: inherit; cursor: pointer; font-size: 12px; }
.chip.active { border-color: var(--el-color-primary, #10b981); }
.dot { width: 8px; height: 8px; border-radius: 50%; }
.hd-grid { display: grid; grid-template-columns: 1.4fr .8fr .9fr; gap: 12px; flex: 1; min-height: 0; }
.panel { border: 1px solid var(--el-border-color, rgba(127,127,127,.2)); border-radius: 8px; padding: 12px; min-height: 0; display: flex; flex-direction: column; }
.panel-title { font-size: 12px; font-weight: 600; opacity: .8; margin-bottom: 8px; }
.empty { opacity: .5; font-size: 12px; margin: auto; text-align: center; }
.host-cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 10px; overflow-y: auto; }
.host-card { border: 1px solid var(--el-border-color, rgba(127,127,127,.3)); border-left: 3px solid var(--el-color-primary, #10b981); border-radius: 6px; padding: 8px 10px; cursor: pointer; }
.host-card.sel { background: var(--el-color-primary-light-9, rgba(16,185,129,.12)); }
.hc-top { display: flex; justify-content: space-between; }
.hc-name { font-size: 12px; opacity: .8; }
.hc-meta { display: flex; justify-content: space-between; font-size: 11px; opacity: .6; }
.hc-mac { font-size: 10px; opacity: .55; word-break: break-all; }
.role { font-size: 11px; }
.hd-right { display: flex; flex-direction: column; gap: 12px; min-height: 0; }
.donut { width: 120px; margin: 0 auto; color: var(--el-color-primary, #10b981); }
.donut-legend { text-align: center; font-size: 11px; opacity: .6; }
.bars { width: 100%; color: var(--el-color-primary, #10b981); }
.d-ip { font-size: 18px; font-weight: 700; }
.d-name { font-size: 12px; opacity: .7; }
.d-tags { display: flex; gap: 6px; margin: 6px 0; }
.tag { font-size: 11px; padding: 2px 8px; border-radius: 4px; background: var(--el-fill-color, rgba(127,127,127,.15)); }
.d-row { display: flex; justify-content: space-between; font-size: 12px; padding: 3px 0; }
.d-row span { opacity: .6; }
.log-title { margin-top: 10px; }
.log { flex: 1; min-height: 80px; overflow-y: auto; font-size: 10px; opacity: .7; white-space: pre-wrap; background: var(--el-fill-color, rgba(127,127,127,.08)); border-radius: 6px; padding: 8px; }
</style>