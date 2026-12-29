<template>
  <div class="sl">
    <!-- 参数卡：引擎选择 + 全局操作 -->
    <section class="sl-ctrl">
      <div class="sl-row">
        <span class="sl-lab">引擎</span>
        <label class="sl-radio"><input v-model="engine" type="radio" value="tcp" :disabled="srvRunning || running" />内置 TCP</label>
        <label class="sl-radio"><input v-model="engine" type="radio" value="udp" :disabled="srvRunning || running" />内置 UDP</label>
        <label class="sl-radio"><input v-model="engine" type="radio" value="iperf3" :disabled="srvRunning || running || !engines.iperf3" />iPerf3</label>
        <span class="sl-iperf" :class="engineTone">{{ engineStatus }}</span>
        <button type="button" class="sl-btn sm" @click="checkEngine">重检</button>
        <span class="sl-actions">
          <button type="button" class="sl-btn" :disabled="!state" @click="exportReport">导出</button>
          <button type="button" class="sl-btn primary" :disabled="running" @click="selfTest">本机一键自测</button>
        </span>
      </div>
      <p v-if="error" class="sl-err" role="alert"><span aria-hidden="true">⚠</span>{{ error }}</p>
    </section>

    <!-- 状态条 -->
    <div class="sl-verdict" :class="verdict.cls" aria-live="polite">
      <span class="sl-dot" :class="{ pulse: running }" aria-hidden="true"></span>
      <span>{{ verdict.text }}</span>
    </div>

    <!-- 服务端 / 客户端 -->
    <div class="sl-cols">
      <section class="sl-panel">
        <div class="sl-sec">服务端<span class="sl-badge" :class="{ on: srvRunning }">{{ srvRunning ? '运行中' : srvEver ? '已停止' : '未启动' }}</span></div>
        <div class="sl-row">
          <label class="sl-grow">绑定
            <select v-model="bind" class="sl-inp grow" :disabled="srvRunning">
              <option value="0.0.0.0">0.0.0.0（全部网卡）</option>
              <option value="127.0.0.1">127.0.0.1（仅本机）</option>
            </select>
          </label>
        </div>
        <div class="sl-row">
          <label>端口<input v-model.number="srvPort" type="number" min="1" max="65535" class="sl-inp num" :disabled="srvRunning" /></label>
          <button v-if="!srvRunning" type="button" class="sl-btn primary" @click="startServer">启动服务端</button>
          <button v-else type="button" class="sl-btn danger" @click="stopServer">停止</button>
          <span v-if="srv" class="sl-srv-meta">{{ srv.bind }}:{{ srv.port }} · 请求 {{ srv.requests }} 次</span>
        </div>
        <p v-if="srv?.error" class="sl-err" role="alert"><span aria-hidden="true">⚠</span>{{ srv.error }}</p>
        <div v-if="srvRunning && lanAddrs.length" class="sl-addrs">
          <span v-for="a in lanAddrs" :key="a.ip" class="sl-addr" :class="{ off: !a.up }">{{ a.ip }}<small>{{ a.name }}<i v-if="!a.up"> · 未连接</i></small></span>
        </div>
        <pre class="sl-log srv">{{ (srv?.lines || []).join('\n') || '服务端日志…' }}</pre>
      </section>

      <section class="sl-panel">
        <div class="sl-sec">客户端</div>
        <div class="sl-row">
          <label class="sl-grow">对端 IP<input v-model="target" class="sl-inp grow" placeholder="对端服务端 IP，例如 192.168.1.10" :disabled="running" /></label>
          <label>端口<input v-model.number="port" type="number" min="1" max="65535" class="sl-inp num" :disabled="running" /></label>
        </div>
        <p class="sl-hint">填另一台电脑上已启动的服务端 IP，不是选本机网卡。本机自测请点右上角。</p>
        <div class="sl-row">
          <label>时长<input v-model.number="duration" type="number" min="1" max="300" class="sl-inp num" :disabled="running" /><span class="sl-unit">s</span></label>
          <label>流数<input v-model.number="streams" type="number" min="1" max="8" class="sl-inp num" :disabled="running" /></label>
          <label>模式
            <select v-model="mode" class="sl-inp mode" :disabled="running">
              <option value="down">下载</option>
              <option value="up">上传</option>
              <option value="both">双向（同时）</option>
            </select>
          </label>
          <button v-if="running" type="button" class="sl-btn danger" @click="stop">停止</button>
          <button v-else type="button" class="sl-btn primary" @click="start">开始测速</button>
        </div>
        <div class="sl-live">
          <div class="sl-lv"><span>实时</span><b class="ok">{{ liveMbps.toFixed(1) }}</b><small>Mbps</small></div>
          <div class="sl-lv"><span>上传</span><b class="up">{{ state ? fmtM(state.uploadMbps) : '—' }}</b><small>Mbps</small></div>
          <div class="sl-lv"><span>下载</span><b>{{ state ? fmtM(state.downloadMbps) : '—' }}</b><small>Mbps</small></div>
          <div class="sl-lv"><span>耗时</span><b>{{ state ? state.elapsedS.toFixed(1) : '—' }}</b><small>s</small></div>
        </div>
        <pre ref="logEl" class="sl-log">{{ (state?.lines || []).join('\n') || '客户端日志…' }}</pre>
      </section>
    </div>

    <!-- 实时吞吐曲线 -->
    <section class="sl-panel sl-chart-panel">
      <div class="sl-sec">实时吞吐曲线<span class="sl-legend"><i class="dn" aria-hidden="true"></i>下载<i class="up" aria-hidden="true"></i>上传</span></div>
      <svg v-if="curve.length" class="sl-chart" :width="W" :height="H" :viewBox="`0 0 ${W} ${H}`" role="img" aria-label="上传与下载实时吞吐曲线，单位 Mbps">
        <defs>
          <linearGradient :id="areaGrad" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0" style="stop-color:var(--sl-cyan);stop-opacity:.22" />
            <stop offset="1" style="stop-color:var(--sl-cyan);stop-opacity:.02" />
          </linearGradient>
        </defs>
        <rect class="sl-plot" :x="L" :y="T" :width="R - L" :height="B - T" rx="4" />
        <g v-for="(t, i) in yTicks" :key="'y' + i">
          <line class="sl-split" :x1="L" :x2="R" :y1="t.y" :y2="t.y" />
          <text class="sl-tick" :x="L - 6" :y="t.y + 3" text-anchor="end">{{ t.label }}</text>
        </g>
        <line class="sl-axis" :x1="L" :x2="R" :y1="B" :y2="B" />
        <path v-if="downArea" :d="downArea" :fill="`url(#${areaGrad})`" />
        <polyline class="sl-line-dn" :points="downLine" />
        <polyline v-if="upLine" class="sl-line-up" :points="upLine" />
        <text v-for="(t, i) in xLabels" :key="'x' + i" class="sl-tick" :x="t.x" :y="B + 16" text-anchor="middle">{{ t.label }}</text>
        <text class="sl-tick" x="10" y="14">Mbps</text>
      </svg>
      <div v-else class="sl-empty">
        <span v-if="running" class="sl-spinner" aria-hidden="true"></span>
        {{ running ? '测试中，即将绘制吞吐曲线…' : '客户端测速时绘制上传/下载 Mbps' }}
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import {
  NetopsLanEngineReport, NetopsLanServerStart, NetopsLanServerStatus, NetopsLanServerStop,
  NetopsLanSpeedStart, NetopsLanSpeedStatus, NetopsLanSpeedStop,
  NetopsLocalSettings,
} from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'

const engines = ref<any>({})
const engine = ref('tcp')
const bind = ref('0.0.0.0')
const srvPort = ref(9527)
const srvId = ref('')
const srv = ref<any>(null)
const srvRunning = ref(false)
const srvEver = ref(false)
const stopping = ref(false)
const target = ref('')
const port = ref(9527)
const duration = ref(8)
const streams = ref(4)
const mode = ref('down')
const running = ref(false)
const error = ref('')
const jobId = ref('')
const state = ref<any>(null)
const logEl = ref<HTMLElement | null>(null)
let timer: any = null
let srvTimer: any = null
let grace = 0

const engineStatus = computed(() => engine.value === 'iperf3'
  ? (engines.value.iperf3 ? 'iperf3 已安装' : 'iperf3 未安装')
  : '内置 TCP / UDP · 免安装')
const engineTone = computed(() => engine.value === 'iperf3' ? (engines.value.iperf3 ? 'ok' : 'miss') : 'builtin')
const modeText = (m: string) => (m === 'up' ? '上传' : m === 'both' ? '双向' : '下载')
const fmtM = (v: number) => (Number.isFinite(v) ? v.toFixed(1) : '—')

const curve = computed(() => state.value?.samples || [])
const maxMbps = computed(() => Math.max(1, ...curve.value.map((s: any) => Math.max(s.downMbps || 0, s.upMbps || 0))))
const lastDown = computed(() => {
  const l = curve.value.filter((s: any) => s.downMbps > 0)
  return l.length ? l[l.length - 1].downMbps : (state.value?.downloadMbps || 0)
})
const lastUp = computed(() => {
  const l = curve.value.filter((s: any) => s.upMbps > 0)
  return l.length ? l[l.length - 1].upMbps : (state.value?.uploadMbps || 0)
})
const liveMbps = computed(() => {
  if (!curve.value.length) return Math.max(lastDown.value, lastUp.value)
  const last = curve.value[curve.value.length - 1]
  return last.downMbps || last.upMbps || 0
})

// 服务端本机地址列表（参考界面：告诉对端可连哪个 IP），含未连接网卡标注
const lanAddrs = ref<{ ip: string; name: string; up: boolean }[]>([])
const parseJsonList = (s: string) => { try { const v = JSON.parse(s); return Array.isArray(v) ? v : v ? [v] : [] } catch { return [] } }
async function loadAddrs() {
  try {
    const s = await NetopsLocalSettings()
    const ad = parseJsonList(s.adapters)
    const ip = parseJsonList(s.ip)
    lanAddrs.value = ip.map((r: any) => {
      const a = ad.find((x: any) => x.Name === r.InterfaceAlias)
      return { ip: r.IPAddress, name: r.InterfaceAlias, up: a?.Status === 'Up' }
    }).filter((a: any) => a.ip).sort((a: any, b: any) => Number(b.up) - Number(a.up))
  } catch { /* 地址快照失败不影响测速 */ }
}
onMounted(loadAddrs)

const verdict = computed(() => {
  const st = state.value
  if (error.value && !st) return { cls: 'bad', text: `启动失败：${error.value}` }
  if (!st) return { cls: 'idle', text: '内置 TCP/UDP 打流 · 兼容 iPerf3 · 填对端 IP 开始测速，或本机一键自测' }
  const head = `目标 ${st.target || '—'}:${st.port} · 引擎 ${st.engine} · 模式 ${modeText(st.mode)}`
  if (st.running && stopping.value) return { cls: 'warn', text: `正在停止 · ${head}` }
  if (st.running) return { cls: 'run', text: `测试中 · ${head}` }
  if (st.error) return { cls: 'bad', text: `失败 · ${head} · ${st.error}` }
  const tail = `上 ${fmtM(st.uploadMbps)} / 下 ${fmtM(st.downloadMbps)} Mbps · 耗时 ${st.elapsedS.toFixed(1)}s`
  if (st.stopped) return { cls: 'warn', text: `已停止 · ${head} · ${tail}` }
  return { cls: 'good', text: `完成 · ${head} · ${tail}` }
})

// SVG 曲线几何（显式 width/height，viewBox 等比缩放）
const W = 640, H = 220, L = 46, R = 624, T = 18, B = 184
let gradSeq = 0
const uid = ++gradSeq
const areaGrad = `sl-area-${uid}`
const xOf = (i: number) => (curve.value.length > 1 ? L + (i * (R - L)) / (curve.value.length - 1) : (L + R) / 2)
const yOf = (v: number) => B - (Math.max(0, v) / maxMbps.value) * (B - T)
const downLine = computed(() => curve.value.map((s: any, i: number) => `${xOf(i).toFixed(1)},${yOf(s.downMbps || 0).toFixed(1)}`).join(' '))
const upLine = computed(() => {
  if (!curve.value.some((s: any) => s.upMbps > 0)) return ''
  return curve.value.map((s: any, i: number) => `${xOf(i).toFixed(1)},${yOf(s.upMbps || 0).toFixed(1)}`).join(' ')
})
const downArea = computed(() => {
  if (curve.value.length < 2) return ''
  const pts = curve.value.map((s: any, i: number) => `${xOf(i).toFixed(1)},${yOf(s.downMbps || 0).toFixed(1)}`)
  return `M ${xOf(0).toFixed(1)},${B} L ${pts.join(' L')} L ${xOf(curve.value.length - 1).toFixed(1)},${B} Z`
})
const fmtMbps = (v: number) => (v >= 10 ? v.toFixed(0) : v.toFixed(1))
const yTicks = computed(() => [0, 0.5, 1].map(f => ({ y: B - f * (B - T), label: fmtMbps(maxMbps.value * f) })))
const xLabels = computed(() => {
  const n = curve.value.length
  if (!n) return []
  const step = Math.max(1, Math.ceil(n / 6))
  const out: { x: number; label: string }[] = []
  for (let i = 0; i < n; i++) {
    if (i % step === 0 || i === n - 1) out.push({ x: xOf(i), label: `${((curve.value[i].atMs ?? 0) / 1000).toFixed(1)}s` })
  }
  return out
})

async function checkEngine() { try { engines.value = await NetopsLanEngineReport() } catch { /* 忽略环境检测失败 */ } }
async function pollServer() {
  if (!srvId.value) return
  try {
    const st = await NetopsLanServerStatus(srvId.value)
    srv.value = st
    srvRunning.value = !!st.running
    if (!st.running && srvTimer) { clearInterval(srvTimer); srvTimer = null }
  } catch { /* 轮询失败下轮重试 */ }
}
async function startServer() {
  error.value = ''
  try {
    srvId.value = await NetopsLanServerStart(bind.value, srvPort.value, engine.value)
    srvRunning.value = true
    srvEver.value = true
    loadAddrs()
    if (srvTimer) clearInterval(srvTimer)
    srvTimer = setInterval(pollServer, 1000)
    pollServer()
  } catch (e: any) { error.value = e?.message || String(e) }
}
function stopServer() {
  if (srvId.value) NetopsLanServerStop(srvId.value)
  srvRunning.value = false
  if (srvTimer) { clearInterval(srvTimer); srvTimer = null }
  pollServer()
}
async function selfTest() {
  bind.value = '127.0.0.1'
  await startServer()
  target.value = '127.0.0.1'
  port.value = srvPort.value
  await new Promise(r => setTimeout(r, 600))
  start()
}
async function poll() {
  if (!jobId.value) return
  try {
    const st = await NetopsLanSpeedStatus(jobId.value)
    state.value = st
    running.value = !!st.running
    await nextTick()
    if (logEl.value) logEl.value.scrollTop = logEl.value.scrollHeight
    if (!st.running) { grace++; if (grace > 2) stopPolling() }
  } catch (e: any) { error.value = e?.message || String(e); stopPolling() }
}
function stopPolling() { if (timer) { clearInterval(timer); timer = null } running.value = false }
async function start() {
  if (!target.value.trim()) { error.value = '请输入对端服务端 IP'; return }
  stopping.value = false
  stopPolling()
  if (jobId.value) NetopsLanSpeedStop(jobId.value)
  jobId.value = ''
  state.value = null
  error.value = ''
  grace = 0
  try {
    jobId.value = await NetopsLanSpeedStart(target.value.trim(), port.value, duration.value, streams.value, mode.value, engine.value)
    running.value = true
    timer = setInterval(poll, 500)
    poll()
  } catch (e: any) { error.value = e?.message || String(e) }
}
function stop() { stopping.value = true; if (jobId.value) NetopsLanSpeedStop(jobId.value) }
function exportReport() {
  const st = state.value
  if (!st) return
  downloadText(`内网测速-${stamp()}.txt`, `目标 ${st.target}:${st.port} · 引擎 ${st.engine} · 模式 ${st.mode}\n上 ${st.uploadMbps.toFixed(1)} / 下 ${st.downloadMbps.toFixed(1)} Mbps · 耗时 ${st.elapsedS.toFixed(1)}s\n\n${(st.lines || []).join('\n')}`)
}
onMounted(checkEngine)
onUnmounted(() => {
  stopPolling()
  if (jobId.value) NetopsLanSpeedStop(jobId.value)
  if (srvTimer) clearInterval(srvTimer)
  if (srvId.value) NetopsLanServerStop(srvId.value)
})
</script>

<style scoped>

/* 深色海军蓝 + 青绿/橙；浅色主题经 :root[data-theme='light'] 覆盖同一组变量 */
.sl {
  --sl-bg0: #0d1b31;
  --sl-bg1: #0a1424;
  --sl-panel: #10203a;
  --sl-panel2: #16294a;
  --sl-inset: #0b1830;
  --sl-line: rgba(126, 166, 222, 0.16);
  --sl-line2: rgba(126, 166, 222, 0.32);
  --sl-text: #e9f1fc;
  --sl-muted: #92a9ca;
  --sl-cyan: #2dd4bf;
  --sl-cyan2: #22d3ee;
  --sl-orange: #fb923c;
  --sl-rose: #fb7185;
  --sl-amber: #fbbf24;
  --sl-green: #34d399;
  --sl-on-accent: #05131f;

  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--sl-line);
  border-radius: 12px;
  background: linear-gradient(180deg, var(--sl-bg0), var(--sl-bg1));
  color: var(--sl-text);
  font-size: 12px;
  min-width: 0;
}
:root[data-theme='light'] .sl {
  --sl-bg0: #f5f8fd;
  --sl-bg1: #edf2fa;
  --sl-panel: #ffffff;
  --sl-panel2: #f0f4fb;
  --sl-inset: #f6f9fd;
  --sl-line: rgba(28, 60, 110, 0.14);
  --sl-line2: rgba(28, 60, 110, 0.3);
  --sl-text: #17253d;
  --sl-muted: #52658a;
  --sl-cyan: #0d9488;
  --sl-cyan2: #0891b2;
  --sl-orange: #ea580c;
  --sl-rose: #e11d48;
  --sl-amber: #b45309;
  --sl-green: #047857;
  --sl-on-accent: #ffffff;
}
.sl :is(button, input, select):focus-visible {
  outline: 2px solid var(--sl-cyan2);
  outline-offset: 2px;
}

/* ── 参数卡（引擎栏） ── */
.sl-ctrl {
  border: 1px solid var(--sl-line);
  background: var(--sl-panel);
  border-radius: 10px;
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.sl-row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px;
}
.sl-row label { display: flex; align-items: center; gap: 5px; font-size: 11px; color: var(--sl-muted); white-space: nowrap;
}
.sl-lab { font-size: 11px; color: var(--sl-muted); white-space: nowrap;
}
.sl-grow { flex: 1; min-width: 200px;
}
.sl-radio { display: inline-flex; align-items: center; gap: 4px; font-size: 12px; color: var(--sl-text); cursor: pointer; user-select: none;
}
.sl-radio input { accent-color: var(--sl-cyan); cursor: pointer;
}
.sl-radio:has(input:disabled) { opacity: .5; cursor: not-allowed;
}
.sl-iperf { font-size: 11px; color: var(--sl-muted);
}
.sl-iperf.ok { color: var(--sl-green);
}
.sl-iperf.miss { color: var(--sl-rose);
}
.sl-inp {
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--sl-line2);
  border-radius: 7px;
  background: var(--sl-panel2);
  color: var(--sl-text);
  font-size: 12px;
  font-family: inherit;
  outline: none;
  min-width: 0;
}
.sl-inp:focus { border-color: var(--sl-cyan2);
}
.sl-inp:disabled { opacity: .5; cursor: not-allowed;
}
.sl-inp.grow { flex: 1; min-width: 140px;
}
.sl-inp.num { width: 72px;
}
.sl-inp.mode { width: 120px;
}
.sl-unit { font-size: 11px; color: var(--sl-muted);
}
.sl-actions { display: inline-flex; gap: 6px; margin-left: auto;
}
.sl-btn {
  height: 28px;
  padding: 0 14px;
  border: 1px solid var(--sl-line2);
  border-radius: 7px;
  background: transparent;
  color: var(--sl-text);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  transition: background-color .15s ease, border-color .15s ease, box-shadow .15s ease;
}
.sl-btn:hover:not(:disabled) { background: var(--sl-panel2);
}
.sl-btn:disabled { opacity: .45; cursor: not-allowed;
}
.sl-btn.sm { height: 26px; padding: 0 8px; font-size: 11px;
}
.sl-btn.primary {
  background: linear-gradient(135deg, var(--sl-cyan2), var(--sl-cyan));
  border-color: transparent;
  color: var(--sl-on-accent);
  font-weight: 700;
}
.sl-btn.primary:hover:not(:disabled) { box-shadow: 0 0 14px color-mix(in srgb, var(--sl-cyan2) 45%, transparent);
}
.sl-btn.danger { color: var(--sl-rose); border-color: color-mix(in srgb, var(--sl-rose) 45%, transparent);
}
.sl-btn.danger:hover:not(:disabled) { background: color-mix(in srgb, var(--sl-rose) 12%, transparent);
}
.sl-hint { margin: 0; font-size: 11px; color: var(--sl-muted); line-height: 1.4;
}
.sl-err {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin: 0;
  padding: 7px 10px;
  border-radius: 8px;
  font-size: 12px;
  color: var(--sl-rose);
  background: color-mix(in srgb, var(--sl-rose) 10%, transparent);
  border: 1px solid color-mix(in srgb, var(--sl-rose) 35%, transparent);
}

/* ── 状态条 ── */
.sl-verdict {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 12px;
  border-radius: 8px;
  border: 1px solid var(--sl-line);
  border-left: 3px solid var(--sl-muted);
  background: var(--sl-panel);
  font-size: 12px;
  color: var(--sl-muted);
}
.sl-verdict.good { border-left-color: var(--sl-green); color: var(--sl-green);
}
.sl-verdict.bad { border-left-color: var(--sl-rose); color: var(--sl-rose);
}
.sl-verdict.warn { border-left-color: var(--sl-amber); color: var(--sl-amber);
}
.sl-verdict.run { border-left-color: var(--sl-cyan2); color: var(--sl-cyan2);
}
.sl-dot { width: 7px; height: 7px; border-radius: 50%; background: currentColor; flex: none;
}
.sl-dot.pulse { animation: sl-pulse-speedlanview 1.2s ease-in-out infinite;
}
@keyframes sl-pulse-speedlanview {
0%, 100% { opacity: 1;
}
50% { opacity: .3;
}
}

/* ── 面板通用 ── */
.sl-cols { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; align-items: stretch;
}
.sl-panel {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
  border: 1px solid var(--sl-line);
  background: var(--sl-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.sl-sec {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 1px;
  text-transform: uppercase;
  color: var(--sl-muted);
}
.sl-badge {
  margin-left: auto;
  font-size: 11px;
  font-weight: 500;
  letter-spacing: 0;
  text-transform: none;
  padding: 2px 9px;
  border-radius: 999px;
  background: var(--sl-panel2);
  color: var(--sl-muted);
}
.sl-badge.on { background: color-mix(in srgb, var(--sl-green) 16%, transparent); color: var(--sl-green);
}
.sl-srv-meta { font-size: 11px; color: var(--sl-muted); font-family: var(--font-mono, monospace);
}
.sl-empty {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  text-align: center;
  min-height: 140px;
  padding: 16px;
  color: var(--sl-muted);
  font-size: 12px;
}
.sl-spinner {
  width: 16px;
  height: 16px;
  border-radius: 50%;
  border: 2px solid var(--sl-line2);
  border-top-color: var(--sl-cyan2);
  animation: sl-spin-speedlanview .8s linear infinite;
}
@keyframes sl-spin-speedlanview {
to { transform: rotate(360deg);
}
}

/* ── 客户端实时 KPI ── */
.sl-live { display: grid; grid-template-columns: repeat(4, 1fr); gap: 6px;
}
.sl-lv {
  background: var(--sl-panel2);
  border-radius: 8px;
  padding: 6px 8px;
  display: flex;
  align-items: baseline;
  gap: 4px;
  min-width: 0;
}
.sl-lv span { font-size: 10px; color: var(--sl-muted); white-space: nowrap;
}
.sl-lv b { font-size: 16px; font-family: var(--font-mono, monospace); overflow: hidden; text-overflow: ellipsis;
}
.sl-lv b.ok { color: var(--sl-cyan);
}
.sl-lv b.up { color: var(--sl-orange);
}
.sl-lv small { font-size: 10px; color: var(--sl-muted);
}

/* ── 日志 ── */
.sl-log {
  flex: 1;
  margin: 0;
  padding: 8px;
  border: 1px solid var(--sl-line);
  border-radius: 8px;
  background: var(--sl-inset);
  font-family: var(--font-mono, monospace);
  font-size: 10.5px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-all;
  min-height: 110px;
  max-height: 200px;
  overflow-y: auto;
  color: var(--sl-text);
  user-select: text;
  -webkit-user-select: text;
}
.sl-log.srv { max-height: 160px;
}

/* ── 曲线 ── */
.sl-legend { margin-left: auto; display: inline-flex; align-items: center; gap: 5px; font-size: 10px; font-weight: 400; letter-spacing: 0; text-transform: none;
}
.sl-legend i { display: inline-block; width: 14px; height: 0; margin-left: 6px;
}
.sl-legend i.dn { border-top: 2px solid var(--sl-cyan);
}
.sl-legend i.up { border-top: 2px solid var(--sl-orange);
}
.sl-chart { display: block; width: 100%; height: auto; min-height: 160px;
}
.sl-plot { fill: var(--sl-inset); fill-opacity: .55;
}
.sl-axis { stroke: var(--sl-line2); stroke-width: 1;
}
.sl-split { stroke: var(--sl-line); stroke-dasharray: 3 3;
}
.sl-tick { fill: var(--sl-muted); font-size: 9px; font-family: var(--font-mono, monospace);
}
.sl-line-dn { fill: none; stroke: var(--sl-cyan); stroke-width: 2.5; stroke-linecap: round; stroke-linejoin: round;
}
.sl-line-up { fill: none; stroke: var(--sl-orange); stroke-width: 2; stroke-linecap: round; stroke-linejoin: round;
}

/* ── 响应式 ── */
@media (max-width: 980px) {
.sl-cols { grid-template-columns: 1fr;
}
.sl-actions { margin-left: 0;
}
}
@media (max-width: 700px) {
.sl-live { grid-template-columns: repeat(2, 1fr);
}
.sl-grow { min-width: 100%;
}
.sl-log, .sl-log.srv { max-height: 180px;
}
}
@media (prefers-reduced-motion: reduce) {
.sl *, .sl *::before, .sl *::after {
    animation-duration: .01ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: .01ms !important;
}
}
</style>
