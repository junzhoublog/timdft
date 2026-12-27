<template>
  <div class="hd">
    <div class="hd-tabs" role="tablist" aria-label="主机发现视图">
      <button
        v-for="t in tabs"
        :key="t.key"
        :id="`hd-tab-${t.key}`"
        type="button"
        role="tab"
        class="hd-tab"
        :class="{ active: hdTab === t.key }"
        :aria-selected="hdTab === t.key"
        :aria-controls="`hd-panel-${t.key}`"
        @click="hdTab = t.key"
      >{{ t.label }}</button>
    </div>

    <!-- 扫描结果 -->
    <section v-show="hdTab === 'result'" id="hd-panel-result" class="hd-scan" role="tabpanel" aria-labelledby="hd-tab-result">
      <div class="panel ctrl">
        <div class="ctrl-row">
          <label for="hd-cidr">网段</label>
          <input id="hd-cidr" v-model="cidr" class="inp grow" placeholder="192.168.0.0/24" :disabled="state.running" @keyup.enter="start" />
          <label for="hd-mode">方式</label>
          <select id="hd-mode" v-model="mode" class="inp sel" :disabled="state.running">
            <option value="tcp">TCP（推荐）</option>
            <option value="ping">Ping</option>
            <option value="mixed">混合</option>
          </select>
          <label for="hd-threads">线程</label>
          <input id="hd-threads" v-model.number="threads" type="number" class="inp num" :disabled="state.running" />
          <label for="hd-timeout">超时</label>
          <input id="hd-timeout" v-model.number="timeout" type="number" class="inp num" :disabled="state.running" />
          <span class="unit">ms</span>
          <div class="actions">
            <button type="button" class="btn ghost" @click="clear">清空</button>
            <button type="button" class="btn ghost" @click="exportCsv">导出</button>
            <button v-if="state.running" type="button" class="btn stop" :disabled="stopRequested" @click="stop">{{ stopRequested ? '停止中…' : '停止' }}</button>
            <button v-else type="button" class="btn primary" @click="start">开始扫描</button>
          </div>
        </div>
        <p v-if="error" class="err" role="alert"><strong>扫描失败：</strong>{{ error }}</p>
      </div>

      <div class="prog" role="progressbar" :aria-valuenow="pct" aria-valuemin="0" aria-valuemax="100" :aria-valuetext="scanStateText" aria-label="扫描进度">
        <div class="prog-bar" :class="{ run: state.running }" :style="{ width: pct + '%' }"></div>
      </div>
      <div class="scan-caption" :class="{ failed: !!error, running: state.running }" role="status">
        <span class="scan-state"><i aria-hidden="true"></i>{{ scanStateText }}</span>
        <span>{{ scanSummary }}</span>
      </div>

      <div class="metrics">
        <div class="metric"><span>进度</span><b>{{ pct }}%</b><small>{{ state.done }}/{{ state.total || '—' }}</small></div>
        <div class="metric"><span>存活</span><b class="ok">{{ state.alive }}</b><small>&nbsp;</small></div>
        <div class="metric"><span>网关</span><b class="gw-val">{{ state.gateway || '—' }}</b><small>&nbsp;</small></div>
        <div class="metric"><span>耗时</span><b>{{ elapsedText }}</b><small>&nbsp;</small></div>
      </div>

      <div class="filters">
        <button
          v-for="c in chips"
          :key="c.key"
          type="button"
          class="fchip"
          :class="{ on: filter === c.key, dim: c.key !== 'all' && c.count === 0 }"
          :style="{ '--c': c.color }"
          :disabled="c.key !== 'all' && c.count === 0 && filter !== c.key"
          @click="filter = c.key"
        ><i :style="{ background: c.color }"></i>{{ c.label }} {{ c.count }}</button>
      </div>

      <div class="hd-body">
        <div class="hd-left">
          <section class="panel wall">
            <div class="sec">存活主机 · 点击查看详情</div>
            <div v-if="!filtered.length" class="empty">{{ wallEmptyText }}</div>
            <div v-else class="cards">
              <button
                v-for="h in filtered"
                :key="h.ip"
                type="button"
                class="host"
                :class="{ on: selected === h.ip, gw: h.role === '网关' }"
                :style="{ '--accent': roleColor(h.role) }"
                @click="selected = h.ip"
              >
                <span class="h-top"><b class="ip">{{ h.ip }}</b><span class="role-tag">{{ h.role }}</span></span>
                <span class="h-name">{{ h.hostname || '未知主机名' }}</span>
                <span class="h-meta"><span>{{ h.rttMs != null ? h.rttMs + 'ms' : '—' }}</span><span>{{ h.method || '—' }}</span></span>
                <span class="h-mac">{{ h.mac || '无 MAC' }} · {{ h.vendor || '未知厂商' }}</span>
              </button>
            </div>
          </section>

          <section class="panel table-panel">
            <div class="sec">主机结果 · {{ filtered.length }}</div>
            <div class="table-scroll">
              <table class="tbl">
                <thead>
                  <tr><th>存活</th><th>IP</th><th>时延ms</th><th>主机名</th><th>MAC</th><th>厂商</th><th>角色</th><th>网关</th><th>探测方式</th></tr>
                </thead>
                <tbody>
                  <tr v-for="h in filtered" :key="h.ip" :class="{ selrow: selected === h.ip }" @click="selected = h.ip">
                    <td class="ok">是</td>
                    <td class="ip-cell">{{ h.ip }}</td>
                    <td>{{ h.rttMs }}</td>
                    <td>{{ h.hostname || '未知主机名' }}</td>
                    <td>{{ h.mac || '无 MAC' }}</td>
                    <td>{{ h.vendor || '未知厂商' }}</td>
                    <td :style="{ color: roleColor(h.role) }">{{ h.role }}</td>
                    <td>{{ h.role === '网关' ? '是' : '否' }}</td>
                    <td class="muted">{{ h.method }}</td>
                  </tr>
                  <tr v-if="!filtered.length"><td colspan="9" class="muted">{{ wallEmptyText }}</td></tr>
                </tbody>
              </table>
            </div>
          </section>
        </div>

        <div class="hd-mid">
          <section class="panel chart-card">
            <div class="sec">角色分布</div>
            <svg class="donut" width="150" height="150" viewBox="0 0 100 100" role="img" aria-label="角色分布圆环">
              <circle cx="50" cy="50" r="38" fill="none" stroke="currentColor" stroke-opacity=".14" stroke-width="12" />
              <circle
                v-for="(seg, i) in donutSegs"
                :key="i"
                cx="50" cy="50" r="38" fill="none"
                :stroke="seg.color" stroke-width="12"
                :stroke-dasharray="seg.dash" :stroke-dashoffset="seg.off"
                transform="rotate(-90 50 50)"
              />
              <text x="50" y="49" text-anchor="middle" font-size="19" font-weight="700" fill="currentColor">{{ state.alive }}</text>
              <text x="50" y="62" text-anchor="middle" font-size="8" fill="currentColor" fill-opacity=".6">存活</text>
            </svg>
            <div class="donut-legend">
              <span v-for="l in donutLegend" :key="l.label"><i :style="{ background: l.color }"></i>{{ l.label }} {{ l.count }}</span>
              <span v-if="!donutLegend.length" class="muted">暂无数据</span>
            </div>
          </section>

          <section class="panel chart-card">
            <div class="sec">时延（当前筛选）</div>
            <svg v-if="bars.length" class="bars" width="100%" height="130" viewBox="0 0 280 120" preserveAspectRatio="xMidYMid meet" role="img" aria-label="主机时延柱状图">
              <g v-for="(gy, i) in [0, 42, 84]" :key="i">
                <line x1="34" x2="274" :y1="96 - gy" :y2="96 - gy" stroke="currentColor" stroke-opacity=".12" />
                <text x="30" :y="99 - gy" font-size="7" text-anchor="end" fill="currentColor" fill-opacity=".55">{{ Math.round(barMax * gy / 84) }}</text>
              </g>
              <g v-for="(b, i) in bars" :key="i">
                <rect :x="b.x" :y="96 - b.h" :width="b.w" :height="b.h" rx="2" :fill="b.color" fill-opacity=".85">
                  <title>{{ b.label }} · {{ b.rtt }}ms</title>
                </rect>
                <text :x="b.cx" y="108" font-size="7" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ b.label }}</text>
              </g>
            </svg>
            <div v-else class="empty">—</div>
          </section>
        </div>

        <section class="panel detail">
          <div class="sec">主机详情</div>
          <template v-if="sel">
            <div class="d-ip" :style="{ color: roleColor(sel.role) }">{{ sel.ip }}</div>
            <div class="d-name">{{ sel.hostname || '未知主机名' }}</div>
            <div class="d-tags">
              <span class="tag role" :style="{ background: roleColor(sel.role) }">{{ sel.role }}</span>
              <span v-if="sel.role === '网关'" class="tag warn">默认网关</span>
              <span class="tag mute">{{ sel.method || '—' }}</span>
              <span class="tag mute">{{ sel.rttMs != null ? sel.rttMs : '—' }} ms</span>
            </div>
            <div class="d-block"><div class="k">MAC</div><div class="v">{{ sel.mac || '—' }}</div></div>
            <div class="d-block"><div class="k">厂商</div><div class="v">{{ sel.vendor || '未知' }}</div></div>
            <div class="d-block"><div class="k">开放端口</div><div class="v">{{ (sel.ports || []).join(', ') || '—' }}</div></div>
            <div class="d-block"><div class="k">默认网关</div><div class="v">{{ state.gateway || '—' }}</div></div>
          </template>
          <div v-else class="empty">{{ error ? '扫描失败，请处理错误后重试' : hosts.length ? '选择左侧主机卡片' : '扫描后可查看主机详情' }}</div>
          <div class="sec log-sec">实时日志</div>
          <pre ref="logEl" class="log">{{ logText }}</pre>
        </section>
      </div>
    </section>

    <!-- 局域网拓扑 -->
    <section v-show="hdTab === 'topo'" id="hd-panel-topo" class="hd-topo" role="tabpanel" aria-labelledby="hd-tab-topo">
      <div class="topo-summary">{{ topoSummary }}</div>
      <div v-if="!topoNodes.length" class="topo-empty">完成扫描后自动生成局域网拓扑</div>
      <div v-else class="stage">
        <svg class="edges" width="100%" height="100%" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
          <line v-for="(e, i) in topoEdges" :key="i" :x1="e.x1" :y1="e.y1" :x2="e.x2" :y2="e.y2" class="link" />
        </svg>
        <div
          v-for="n in topoNodes"
          :key="n.h.ip"
          class="node"
          :class="{ gw: n.gw }"
          :style="{ left: n.x + '%', top: n.y + '%', '--c': roleColor(n.h.role) }"
        >
          <div class="dot"></div>
          <div class="label">
            <b>{{ n.h.ip }}</b>
            <span>{{ n.h.hostname || n.h.role }}</span>
            <em>{{ n.h.role }}</em>
          </div>
        </div>
      </div>
      <div class="legend">
        <span v-for="r in roles" :key="r.key"><i :style="{ background: r.color }"></i>{{ r.label }}</span>
      </div>
    </section>

    <!-- 远程唤醒 -->
    <section v-show="hdTab === 'wol'" id="hd-panel-wol" class="hd-wol" role="tabpanel" aria-labelledby="hd-tab-wol">
      <div class="panel wol-form">
        <div class="sec">远程唤醒（Wake-on-LAN）</div>
        <div class="ctrl-row">
          <label for="hd-wol-mac">MAC</label>
          <input id="hd-wol-mac" v-model="wolMac" class="inp grow" placeholder="AA-BB-CC-DD-EE-FF" @keyup.enter="sendWol" />
          <label for="hd-wol-bc">广播</label>
          <input id="hd-wol-bc" v-model="wolBcast" class="inp mid" placeholder="255.255.255.255" />
          <button type="button" class="btn primary" :disabled="wolBusy" @click="sendWol">{{ wolBusy ? '发送中…' : '发送唤醒' }}</button>
        </div>
        <p v-if="wolErr" class="err" role="alert">{{ wolErr }}</p>
        <p v-if="wolMsg" class="ok-msg">{{ wolMsg }}</p>
        <p class="hint">向广播地址发送 UDP 魔术包（端口 9）。目标需支持 WOL 且与本机同二层网络。</p>
      </div>
      <div class="panel wol-list">
        <div class="sec">来自最近扫描（含 MAC）</div>
        <div v-if="!wolHosts.length" class="empty">先扫描网段，带 MAC 的主机会出现在这里</div>
        <div v-else class="rows">
          <button v-for="h in wolHosts" :key="h.ip" type="button" class="row-item" @click="wolMac = h.mac">
            <span class="l"><b>{{ h.ip }}</b><span>{{ h.hostname || '未知' }}</span></span>
            <span class="r"><code>{{ h.mac }}</code><small>{{ h.vendor || '未知厂商' }}</small></span>
          </button>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import { NetopsHostScanStart, NetopsHostScanStatus, NetopsHostScanStop, NetopsWakeOnLan } from '../../bindings/github.com/junzhoublog/timdft/app'

const tabs = [
  { key: 'result', label: '扫描结果' },
  { key: 'topo', label: '局域网拓扑' },
  { key: 'wol', label: '远程唤醒' },
]
const roles = [
  { key: '网关', label: '网关', color: '#fbbf24' },
  { key: '存储', label: '存储', color: '#38bdf8' },
  { key: '打印机', label: '打印机', color: '#a78bfa' },
  { key: '监控', label: '监控', color: '#fb7185' },
  { key: '网络设备', label: '网络设备', color: '#2dd4bf' },
  { key: '主机', label: '主机', color: '#94a3b8' },
]
const roleColor = (r: string) => roles.find(x => x.key === r)?.color || '#94a3b8'

const cidr = ref('192.168.0.0/24')
const mode = ref('tcp')
const threads = ref(50)
const timeout = ref(2000)
const jobId = ref('')
const state = ref<any>({ done: 0, total: 0, alive: 0, running: false, hosts: [], log: [] })
const error = ref('')
const hasScanned = ref(false)
const stopRequested = ref(false)
const filter = ref('all')
const selected = ref('')
const hdTab = ref('result')
const logEl = ref<HTMLPreElement | null>(null)
const wolMac = ref('')
const wolBcast = ref('255.255.255.255')
const wolMsg = ref('')
const wolErr = ref('')
const wolBusy = ref(false)
let timer: ReturnType<typeof setInterval> | null = null
let pollInFlight = ''

const hosts = computed<any[]>(() => state.value.hosts || [])
const pct = computed(() => state.value.total ? Math.min(100, Math.max(0, Math.round(100 * state.value.done / state.value.total))) : 0)
const modeLabel = computed(() => ({ tcp: 'TCP（推荐）', ping: 'Ping', mixed: '混合' }[mode.value] || mode.value))
const elapsedText = computed(() => {
  if (!hasScanned.value && !state.value.running) return '—'
  const ms = Math.max(0, Number(state.value.elapsedMs) || 0)
  return ms < 1000 ? `${ms}ms` : `${(ms / 1000).toFixed(1)}s`
})
const scanStateText = computed(() => {
  if (error.value) return '扫描失败'
  if (stopRequested.value && state.value.running) return '正在停止'
  if (state.value.running) return '扫描中'
  if (stopRequested.value) return '已停止'
  return hasScanned.value ? '扫描完成' : '等待开始'
})
const scanSummary = computed(() => {
  const target = state.value.cidr || cidr.value || '未设置网段'
  const progress = state.value.total ? ` · 已探测 ${state.value.done}/${state.value.total}` : ''
  return `${target} · ${modeLabel.value}${progress}`
})
const filtered = computed(() => filter.value === 'all' ? hosts.value : hosts.value.filter((h: any) => h.role === filter.value))
const sel = computed(() => hosts.value.find((h: any) => h.ip === selected.value))
const logText = computed(() => {
  const lines = (state.value.log || []).slice(-40)
  if (error.value) lines.push(`错误：${error.value}`)
  return lines.join('\n') || (state.value.running ? '扫描进行中…' : '等待…')
})
const wallEmptyText = computed(() => {
  if (error.value) return '扫描失败，请检查网段、权限与网络连接后重试'
  if (stopRequested.value && state.value.running) return '正在停止扫描，已发现的主机会保留'
  if (state.value.running) return '扫描中，发现存活主机后实时展示…'
  if (hosts.value.length) return '当前筛选下没有主机'
  if (hasScanned.value) return stopRequested.value ? '扫描已停止，暂未发现存活主机' : '扫描完成，未发现存活主机'
  return '开始扫描后显示主机卡片'
})

const roleCounts = computed(() => {
  const m: Record<string, number> = {}
  hosts.value.forEach((h: any) => { m[h.role] = (m[h.role] || 0) + 1 })
  return m
})
const chips = computed(() => [
  { key: 'all', label: '全部', color: '#8b9bb4', count: hosts.value.length },
  ...roles.map(r => ({ ...r, count: roleCounts.value[r.key] || 0 })),
])

const CIRC = 2 * Math.PI * 38
const donutSegs = computed(() => {
  const total = hosts.value.length
  if (!total) return []
  let acc = 0
  return roles.filter(r => roleCounts.value[r.key]).map(r => {
    const frac = roleCounts.value[r.key] / total
    const seg = { color: r.color, dash: `${frac * CIRC} ${CIRC}`, off: -acc * CIRC }
    acc += frac
    return seg
  })
})
const donutLegend = computed(() => roles.filter(r => roleCounts.value[r.key]).map(r => ({ label: r.label, color: r.color, count: roleCounts.value[r.key] })))

const barData = computed(() => [...filtered.value].filter((h: any) => h.rttMs != null).sort((a: any, b: any) => b.rttMs - a.rttMs).slice(0, 14))
const barMax = computed(() => Math.max(1, ...barData.value.map((h: any) => h.rttMs)))
const bars = computed(() => {
  const n = barData.value.length
  if (!n) return []
  const step = 240 / n
  const w = Math.min(18, step * 0.62)
  return barData.value.map((h: any, i: number) => ({
    x: 34 + i * step + (step - w) / 2,
    cx: 34 + i * step + step / 2,
    w,
    h: Math.max(2, Math.round(84 * h.rttMs / barMax.value)),
    color: roleColor(h.role),
    label: h.ip.split('.').pop(),
    rtt: h.rttMs,
  }))
})

const topoNodes = computed(() => {
  const hs = [...hosts.value]
  const gw = state.value.gateway
  if (gw && !hs.some((h: any) => h.ip === gw)) {
    hs.unshift({ ip: gw, hostname: '默认网关', mac: '', vendor: '', role: '网关', rttMs: null, method: '', ports: [] })
  }
  if (!hs.length) return []
  hs.sort((a: any, b: any) => Number(b.role === '网关') - Number(a.role === '网关') || a.ip.localeCompare(b.ip, undefined, { numeric: true }))
  const center = hs[0]
  const rest = hs.slice(1)
  const nodes = [{ h: center, x: 50, y: 48, gw: center.role === '网关' }]
  const n = rest.length || 1
  const radius = n <= 6 ? 34 : n <= 14 ? 38 : 42
  rest.forEach((h: any, i: number) => {
    const a = Math.PI * 2 * i / n - Math.PI / 2
    nodes.push({ h, x: 50 + Math.cos(a) * radius, y: 48 + Math.sin(a) * radius * 0.92, gw: false })
  })
  return nodes
})
const topoEdges = computed(() => {
  const c = topoNodes.value[0]
  return c ? topoNodes.value.slice(1).map(n => ({ x1: c.x, y1: c.y, x2: n.x, y2: n.y })) : []
})
const topoSummary = computed(() => hosts.value.length
  ? `${state.value.cidr || cidr.value} · 存活 ${hosts.value.length} 台`
  : '请先在「扫描结果」完成主机发现')
const wolHosts = computed(() => hosts.value.filter((h: any) => h.mac))

watch(() => (state.value.log || []).length, async () => {
  await nextTick()
  if (logEl.value) logEl.value.scrollTop = logEl.value.scrollHeight
})
watch(hosts, (hs: any[]) => {
  if (!hs.length) { selected.value = ''; return }
  if (!selected.value || !hs.some((h: any) => h.ip === selected.value)) selected.value = hs[0].ip
})

function stopPolling() {
  if (timer) clearInterval(timer)
  timer = null
}
async function poll() {
  const id = jobId.value
  if (!id || pollInFlight === id) return
  pollInFlight = id
  try {
    const snapshot = await NetopsHostScanStatus(id)
    if (id !== jobId.value) return
    // 非法 CIDR（F1）：后端直接出错误态，前端展示而不再当成功。
    if (snapshot.error) { error.value = snapshot.error; stopPolling(); return }
    state.value = {
      done: 0,
      total: 0,
      alive: 0,
      running: false,
      ...snapshot,
      hosts: snapshot.hosts || [],
      log: snapshot.log || [],
    }
    if (!state.value.running) stopPolling()
  } catch (e: any) {
    if (id !== jobId.value) return
    error.value = e?.message || String(e)
    state.value.running = false
    stopPolling()
  } finally {
    if (pollInFlight === id) pollInFlight = ''
  }
}
async function start() {
  if (state.value.running) return
  await clear()
  error.value = ''
  const t = cidr.value.trim()
  if (!t) { error.value = '请输入网络范围（IP 或网段）'; return }
  if (t.includes('/') && !/^(\d{1,3}\.){3}\d{1,3}\/\d{1,2}$/.test(t)) { error.value = 'CIDR 格式无效（应为 a.b.c.d/prefix）'; return }
  try {
    const id = await NetopsHostScanStart(t, mode.value, threads.value, timeout.value)
    jobId.value = id
    hasScanned.value = true
    stopRequested.value = false
    state.value.running = true
    timer = setInterval(() => { void poll() }, 500)
    await poll()
  } catch (e: any) {
    error.value = e?.message || String(e)
    state.value.running = false
    stopPolling()
  }
}
async function stop() {
  const id = jobId.value
  if (!id || stopRequested.value) return
  error.value = ''
  stopRequested.value = true
  try {
    await NetopsHostScanStop(id)
    await poll()
  } catch (e: any) {
    stopRequested.value = false
    error.value = '停止扫描失败：' + (e?.message || String(e))
  }
}
async function clear() {
  const id = jobId.value
  stopPolling()
  jobId.value = ''
  error.value = ''
  hasScanned.value = false
  stopRequested.value = false
  filter.value = 'all'
  selected.value = ''
  state.value = { done: 0, total: 0, alive: 0, running: false, hosts: [], log: [] }
  if (!id) return
  try {
    await NetopsHostScanStop(id)
  } catch (e: any) {
    if (!jobId.value) error.value = '清理扫描任务失败：' + (e?.message || String(e))
  }
}
function exportCsv() {
  try {
    const rows = [['ip', 'hostname', 'mac', 'vendor', 'role', 'rttMs', 'method', 'ports']]
    hosts.value.forEach((h: any) => rows.push([h.ip, h.hostname || '', h.mac || '', h.vendor || '', h.role || '', String(h.rttMs ?? ''), h.method || '', (h.ports || []).join('|')]))
    const cell = (value: string) => `"${value.replace(/"/g, '""')}"`
    const blob = new Blob(['\ufeff' + rows.map(row => row.map(cell).join(',')).join('\r\n')], { type: 'text/csv;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = 'host-discovery.csv'
    document.body.appendChild(a)
    a.click()
    a.remove()
    setTimeout(() => URL.revokeObjectURL(url), 0)
  } catch (e: any) {
    error.value = '导出失败：' + (e?.message || String(e))
  }
}
async function sendWol() {
  wolErr.value = ''
  wolMsg.value = ''
  const mac = wolMac.value.trim()
  if (!mac) { wolErr.value = '请填写 MAC 地址'; return }
  wolBusy.value = true
  try {
    const bc = wolBcast.value.trim() || '255.255.255.255'
    await NetopsWakeOnLan(mac, bc)
    wolMsg.value = `已发送魔术包 → ${mac} @ ${bc}:9`
  } catch (e: any) {
    wolErr.value = e?.message || String(e)
  } finally {
    wolBusy.value = false
  }
}
onUnmounted(() => {
  stopPolling()
  const id = jobId.value
  jobId.value = ''
  if (id) {
    try { void NetopsHostScanStop(id).catch(() => undefined) } catch { /* 页面卸载时无需再展示错误 */ }
  }
})
</script>

<style scoped>
/* 深色海军蓝 + 青绿；浅色主题单独覆写令牌 */
.hd {
  --hd-panel: #111827;
  --hd-panel-2: #162033;
  --hd-bg2: #121a2b;
  --hd-line: rgba(94, 234, 212, .14);
  --hd-text: #e8eef9;
  --hd-muted: #8b9bb4;
  --hd-teal: #2dd4bf;
  --hd-on-teal: #04211b;
  --hd-green: #34d399;
  --hd-rose: #fb7185;
  --hd-amber: #fbbf24;
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 100%;
  color: var(--hd-text);
}
:global([data-theme="light"] .hd) {
  --hd-panel: #ffffff;
  --hd-panel-2: #f8fafc;
  --hd-bg2: #e2e8f0;
  --hd-line: rgba(15, 23, 42, .1);
  --hd-text: #0f172a;
  --hd-muted: #64748b;
  --hd-teal: #0d9488;
  --hd-on-teal: #ffffff;
  --hd-green: #059669;
  --hd-rose: #e11d48;
  --hd-amber: #d97706;
}

.hd :is(button, input, select):focus-visible {
  outline: 2px solid var(--hd-teal);
  outline-offset: 2px;
}

/* 选项卡 */
.hd-tabs { display: flex; gap: 4px; padding: 3px; border-radius: 10px; background: var(--hd-panel); border: 1px solid var(--hd-line); overflow-x: auto; flex: 0 0 auto; }
.hd-tab { appearance: none; border: 0; background: transparent; color: var(--hd-muted); font-size: 12px; font-weight: 600; padding: 7px 14px; border-radius: 8px; cursor: pointer; white-space: nowrap; transition: background .15s, color .15s; }
.hd-tab:hover { color: var(--hd-text); background: var(--hd-panel-2); }
.hd-tab.active { color: var(--hd-text); background: color-mix(in srgb, var(--hd-teal) 14%, transparent); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--hd-teal) 35%, transparent); }

.hd-scan, .hd-topo, .hd-wol { display: flex; flex: 1; flex-direction: column; gap: 10px; min-height: 0; }

/* 面板与参数卡 */
.panel { background: var(--hd-panel); border: 1px solid var(--hd-line); border-radius: 12px; }
.ctrl { padding: 8px 10px; flex: 0 0 auto; }
.ctrl-row { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; }
.ctrl-row label { font-size: 12px; color: var(--hd-muted); white-space: nowrap; }
.inp { border: 1px solid var(--hd-line); background: var(--hd-panel-2); color: var(--hd-text); border-radius: 8px; padding: 6px 10px; font: inherit; font-size: 12px; outline: none; min-width: 0; }
.inp:focus { border-color: var(--hd-teal); }
.inp:disabled { opacity: .55; }
.inp.grow { flex: 1 1 160px; min-width: 140px; }
.inp.num { width: 72px; }
.inp.sel { width: 120px; }
.inp.mid { width: 150px; }
.unit { font-size: 12px; color: var(--hd-muted); }
.actions { display: flex; gap: 6px; margin-left: auto; }
.btn { appearance: none; border: 1px solid transparent; border-radius: 8px; padding: 6px 14px; font: inherit; font-size: 12px; font-weight: 600; cursor: pointer; white-space: nowrap; transition: background .15s, color .15s, border-color .15s, box-shadow .15s; }
.btn:disabled { opacity: .5; cursor: not-allowed; }
.btn.primary { background: var(--hd-teal); border-color: var(--hd-teal); color: var(--hd-on-teal); }
.btn.primary:hover:not(:disabled) { box-shadow: 0 0 10px color-mix(in srgb, var(--hd-teal) 45%, transparent); }
.btn.ghost { background: transparent; border-color: var(--hd-line); color: var(--hd-muted); }
.btn.ghost:hover:not(:disabled) { color: var(--hd-text); background: var(--hd-panel-2); }
.btn.stop { background: color-mix(in srgb, var(--hd-rose) 14%, transparent); border-color: color-mix(in srgb, var(--hd-rose) 55%, transparent); color: var(--hd-rose); }
.btn.stop:hover { background: color-mix(in srgb, var(--hd-rose) 24%, transparent); }
.err { margin: 6px 0 0; color: var(--hd-rose); font-size: 12px; }
.ok-msg { margin: 6px 0 0; color: var(--hd-green); font-size: 12px; }
.hint { margin: 8px 0 0; font-size: 11px; color: var(--hd-muted); line-height: 1.5; }

/* 进度条 */
.prog { height: 8px; border-radius: 4px; background: var(--hd-panel-2); border: 1px solid var(--hd-line); overflow: hidden; flex: 0 0 auto; }
.prog-bar { height: 100%; border-radius: 4px; background: linear-gradient(90deg, color-mix(in srgb, var(--hd-teal) 70%, #38bdf8), var(--hd-teal)); transition: width .3s ease; }
.prog-bar.run { animation: hd-pulse 1.2s ease-in-out infinite; }
@keyframes hd-pulse { 0%, 100% { opacity: 1; } 50% { opacity: .6; } }
.scan-caption { display: flex; align-items: center; gap: 10px; margin-top: -4px; color: var(--hd-muted); font-size: 11px; }
.scan-caption > span:last-child { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.scan-state { display: inline-flex; align-items: center; gap: 6px; flex: 0 0 auto; color: var(--hd-muted); }
.scan-state i { width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
.scan-caption.running .scan-state { color: var(--hd-teal); }
.scan-caption.failed .scan-state { color: var(--hd-rose); }

/* KPI */
.metrics { display: grid; grid-template-columns: repeat(4, 1fr); gap: 8px; flex: 0 0 auto; }
.metric { background: var(--hd-panel); border: 1px solid var(--hd-line); border-radius: 10px; padding: 8px 10px; display: flex; flex-direction: column; gap: 2px; min-width: 0; }
.metric span { font-size: 11px; color: var(--hd-muted); }
.metric b { font-size: 18px; font-weight: 700; color: var(--hd-text); font-variant-numeric: tabular-nums; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.metric small { font-size: 11px; color: var(--hd-muted); }
.metric .ok { color: var(--hd-green); }
.metric .gw-val { font-size: 15px; }

/* 角色筛选 chips */
.filters { display: flex; flex-wrap: wrap; gap: 6px; flex: 0 0 auto; }
.fchip { appearance: none; border: 1px solid var(--hd-line); background: var(--hd-panel); color: var(--hd-muted); border-radius: 999px; padding: 4px 10px; font-size: 11px; cursor: pointer; display: inline-flex; align-items: center; gap: 6px; transition: background .15s, color .15s, border-color .15s; }
.fchip i { width: 7px; height: 7px; border-radius: 50%; flex: none; }
.fchip.on { color: var(--hd-text); border-color: color-mix(in srgb, var(--c, var(--hd-teal)) 55%, var(--hd-line)); background: color-mix(in srgb, var(--c, var(--hd-teal)) 14%, transparent); }
.fchip.dim { opacity: .45; }
.fchip:disabled { cursor: default; }

/* 三列主体 */
.hd-body { display: grid; grid-template-columns: 1.35fr .85fr .95fr; gap: 10px; flex: 1; min-height: 520px; }
.hd-left { display: flex; flex-direction: column; gap: 10px; min-width: 0; min-height: 0; }
.hd-mid { display: flex; flex-direction: column; gap: 10px; min-width: 0; min-height: 0; }
.sec { font-size: 11px; font-weight: 700; color: var(--hd-muted); margin-bottom: 6px; flex: 0 0 auto; }
.empty { flex: 1; display: grid; place-items: center; color: var(--hd-muted); font-size: 12px; min-height: 80px; text-align: center; padding: 8px; }
.muted { color: var(--hd-muted); }
.ok { color: var(--hd-green); }

/* 主机卡片墙 */
.wall { padding: 8px 10px; display: flex; flex: 1; flex-direction: column; min-height: 220px; overflow: hidden; }
.cards { flex: 1; min-height: 0; max-height: 420px; overflow: auto; display: grid; grid-template-columns: repeat(auto-fill, minmax(168px, 1fr)); gap: 8px; align-content: start; }
.host { appearance: none; text-align: left; border: 1px solid var(--hd-line); background: var(--hd-panel-2); border-radius: 10px; padding: 8px 10px; cursor: pointer; border-left: 3px solid var(--accent, var(--hd-teal)); color: var(--hd-text); font: inherit; display: flex; flex-direction: column; transition: border-color .15s, background .15s; }
.host:hover, .host.on { border-color: color-mix(in srgb, var(--accent) 50%, var(--hd-line)); background: color-mix(in srgb, var(--accent) 10%, var(--hd-panel-2)); }
.host.gw { box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--hd-amber) 40%, transparent); }
.h-top { display: flex; justify-content: space-between; gap: 6px; margin-bottom: 4px; }
.ip { font-weight: 700; font-size: 13px; font-variant-numeric: tabular-nums; }
.role-tag { font-size: 10px; color: var(--accent); font-weight: 700; white-space: nowrap; }
.h-name { font-size: 12px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.h-meta { display: flex; justify-content: space-between; margin-top: 4px; font-size: 11px; color: var(--hd-muted); }
.h-mac { margin-top: 4px; font-size: 10px; color: var(--hd-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

/* 结果表 */
.table-panel { padding: 8px 10px; display: flex; flex: 0 1 250px; flex-direction: column; min-height: 150px; }
.table-scroll { max-height: 240px; overflow: auto; border-radius: 8px; }
.tbl { border-collapse: collapse; width: 100%; font-size: 12px; }
.tbl th, .tbl td { padding: 4px 10px; border-bottom: 1px solid var(--hd-line); text-align: left; white-space: nowrap; }
.tbl th { position: sticky; top: 0; z-index: 1; background: var(--hd-panel); color: var(--hd-muted); font-weight: 600; }
.tbl tbody tr { cursor: pointer; }
.tbl tbody tr:hover td { background: var(--hd-panel-2); }
.tbl tr.selrow td { background: color-mix(in srgb, var(--hd-teal) 12%, transparent); }
.ip-cell { font-variant-numeric: tabular-nums; }

/* 图表卡 */
.chart-card { padding: 8px 10px; display: flex; flex-direction: column; min-height: 0; flex: 1; }
.donut { display: block; margin: 0 auto; color: var(--hd-text); flex: none; }
.donut-legend { display: flex; flex-wrap: wrap; justify-content: center; gap: 4px 10px; margin-top: 6px; font-size: 11px; color: var(--hd-muted); }
.donut-legend span { display: inline-flex; align-items: center; gap: 5px; }
.donut-legend i { width: 8px; height: 8px; border-radius: 50%; flex: none; }
.bars { display: block; width: 100%; height: 130px; color: var(--hd-text); }

/* 详情 + 日志 */
.detail { padding: 8px 10px; display: flex; flex-direction: column; min-height: 0; overflow: hidden; }
.d-ip { font-size: 22px; font-weight: 800; font-variant-numeric: tabular-nums; }
.d-name { font-size: 13px; margin: 2px 0 8px; color: var(--hd-text); word-break: break-all; }
.d-tags { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 10px; }
.tag { font-size: 10px; font-weight: 700; color: #0f172a; padding: 2px 8px; border-radius: 999px; }
.tag.mute { background: var(--hd-bg2); color: var(--hd-muted); }
.tag.warn { background: var(--hd-amber); }
.d-block { margin-bottom: 8px; }
.d-block .k { font-size: 10px; color: var(--hd-muted); margin-bottom: 2px; }
.d-block .v { font-size: 12px; word-break: break-all; }
.log-sec { margin-top: 8px; }
.log { flex: 1; min-height: 96px; margin: 0; overflow: auto; font-size: 11px; line-height: 1.45; color: var(--hd-muted); background: var(--hd-panel-2); border-radius: 8px; padding: 8px; white-space: pre-wrap; }

/* 拓扑 */
.topo-summary { flex: 0 0 auto; font-size: 12px; color: var(--hd-muted); }
.topo-empty { flex: 1; display: grid; place-items: center; border: 1px dashed var(--hd-line); border-radius: 12px; color: var(--hd-muted); font-size: 13px; background: var(--hd-panel); min-height: 280px; }
.stage { position: relative; flex: 1; min-height: 320px; border: 1px solid var(--hd-line); border-radius: 14px; background: radial-gradient(circle at 50% 48%, color-mix(in srgb, var(--hd-teal) 12%, transparent), transparent 42%), var(--hd-panel); overflow: hidden; }
.edges { position: absolute; inset: 0; width: 100%; height: 100%; }
.link { stroke: color-mix(in srgb, var(--hd-teal) 35%, transparent); stroke-width: .35; stroke-dasharray: 1.2 .8; }
.node { position: absolute; transform: translate(-50%, -50%); display: flex; flex-direction: column; align-items: center; gap: 4px; z-index: 1; }
.dot { width: 16px; height: 16px; border-radius: 50%; background: var(--c); box-shadow: 0 0 0 4px color-mix(in srgb, var(--c) 22%, transparent); }
.node.gw .dot { width: 22px; height: 22px; box-shadow: 0 0 0 6px color-mix(in srgb, var(--c) 28%, transparent); }
.label { display: flex; flex-direction: column; align-items: center; gap: 1px; padding: 4px 8px; border-radius: 8px; background: color-mix(in srgb, var(--hd-panel) 88%, transparent); border: 1px solid var(--hd-line); max-width: 140px; pointer-events: none; }
.label b { font-size: 11px; font-variant-numeric: tabular-nums; color: var(--hd-text); }
.label span { font-size: 10px; color: var(--hd-muted); max-width: 120px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.label em { font-style: normal; font-size: 10px; font-weight: 700; color: var(--c); }
.legend { display: flex; flex-wrap: wrap; gap: 10px; font-size: 11px; color: var(--hd-muted); flex: 0 0 auto; }
.legend span { display: inline-flex; align-items: center; gap: 5px; }
.legend i { width: 8px; height: 8px; border-radius: 50%; flex: none; }

/* WOL */
.wol-form { padding: 12px; flex: 0 0 auto; }
.wol-form .sec, .wol-list .sec { font-size: 12px; margin-bottom: 10px; }
.wol-list { padding: 12px; flex: 1; min-height: 0; display: flex; flex-direction: column; }
.rows { flex: 1; min-height: 0; max-height: 360px; overflow: auto; display: flex; flex-direction: column; gap: 6px; }
.row-item { appearance: none; border: 1px solid var(--hd-line); background: var(--hd-panel-2); border-radius: 10px; padding: 10px 12px; display: flex; justify-content: space-between; gap: 12px; cursor: pointer; text-align: left; color: var(--hd-text); font: inherit; transition: border-color .15s; }
.row-item:hover { border-color: var(--hd-teal); }
.row-item .l { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
.row-item .l b { font-size: 13px; font-variant-numeric: tabular-nums; }
.row-item .l span { font-size: 11px; color: var(--hd-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.row-item .r { display: flex; flex-direction: column; align-items: flex-end; gap: 2px; flex: none; }
.row-item .r code { font-size: 12px; color: var(--hd-teal); }
.row-item .r small { font-size: 10px; color: var(--hd-muted); }

/* 响应式 */
@media (max-width: 1100px) {
  .hd-body { grid-template-columns: 1fr; flex: none; min-height: 0; }
  .detail { min-height: 340px; }
  .metrics { grid-template-columns: repeat(2, 1fr); }
  .hd-mid { display: grid; grid-template-columns: 1fr 1fr; }
  .cards { max-height: 360px; }
}
@media (max-width: 640px) {
  .hd-mid { grid-template-columns: 1fr; }
  .actions { margin-left: 0; width: 100%; justify-content: flex-end; }
  .inp.sel { width: 100%; }
}
@media (prefers-reduced-motion: reduce) {
  .hd *, .hd *::before, .hd *::after { transition: none !important; animation: none !important; }
}
</style>