<template>
  <div class="nop">
    <div class="nop-bar">
      <label>引擎
        <select v-model="engine" class="nop-inp" style="max-width:150px;flex:0 0 auto" :disabled="running">
          <option value="tcp">内置 TCP</option>
          <option value="udp">内置 UDP</option>
          <option value="iperf3">iPerf3</option>
        </select>
      </label>
      <button class="nop-btn ghost" @click="checkEngine">重检</button>
      <span class="nop-muted">{{ engine === 'iperf3' ? (engines.iperf3 ? 'iperf3 已安装' : 'iperf3 未安装') : '内置 TCP / UDP · 免安装' }}</span>
      <span style="flex:1"></span>
      <button class="nop-btn ghost" :disabled="running" @click="selfTest">本机一键自测</button>
    </div>

    <div class="nop-grid">
      <div class="nop-panel">
        <div class="nop-title">服务端</div>
        <div class="nop-bar">
          <label>绑定
            <select v-model="bind" class="nop-inp" style="max-width:170px;flex:0 0 auto">
              <option value="0.0.0.0">0.0.0.0（全部网卡）</option>
              <option value="127.0.0.1">127.0.0.1（仅本机）</option>
            </select>
          </label>
          <label>端口<input v-model.number="srvPort" type="number" class="nop-inp num" /></label>
          <button v-if="!srvRunning" class="nop-btn" @click="startServer">启动服务端</button>
          <button v-else class="nop-btn ghost" @click="stopServer">停止</button>
        </div>
        <div class="nop-verdict" :class="srvRunning ? 'good' : 'neutral'" style="margin-top:8px">
          {{ srvRunning ? '运行中' : '未启动' }}<span v-if="srv"> · {{ srv.bind }}:{{ srv.port }} · 请求 {{ srv.requests }} 次</span>
        </div>
        <div v-if="srv?.error" class="nop-err">{{ srv.error }}</div>
        <pre class="nop-log" style="margin-top:8px">{{ (srv?.lines || []).join('\n') || '服务端日志…' }}</pre>
      </div>

      <div class="nop-panel">
        <div class="nop-title">客户端</div>
        <div class="nop-bar">
          <label>对端 IP<input v-model="target" class="nop-inp" placeholder="对端服务端 IP，例如 192.168.1.10" :disabled="running" /></label>
          <label>端口<input v-model.number="port" type="number" class="nop-inp num" :disabled="running" /></label>
        </div>
        <div class="nop-bar" style="margin-top:8px">
          <label>时长(s)<input v-model.number="duration" type="number" class="nop-inp num" :disabled="running" /></label>
          <label>流数<input v-model.number="streams" type="number" class="nop-inp num" :disabled="running" /></label>
          <label>模式
            <select v-model="mode" class="nop-inp" style="max-width:130px;flex:0 0 auto" :disabled="running">
              <option value="down">下载</option>
              <option value="up">上传</option>
              <option value="both">双向（同时）</option>
            </select>
          </label>
        </div>
        <div class="nop-bar" style="margin-top:8px">
          <button class="nop-btn ghost" :disabled="!state" @click="exportReport">导出</button>
          <button v-if="running" class="nop-btn ghost" @click="stop">停止</button>
          <button v-else class="nop-btn" @click="start">开始测速</button>
        </div>
        <div class="nop-muted">填另一台电脑上已启动的服务端 IP，不是选本机网卡。本机自测请点右上角。</div>
      </div>
    </div>

    <div v-if="error" class="nop-err">{{ error }}</div>
    <template v-if="state">
      <div class="nop-verdict" :class="state.error ? 'bad' : state.running ? 'neutral' : 'good'">
        目标 {{ state.target || '—' }} · 端口 {{ state.port }} · 引擎 {{ state.engine }} · 模式 {{ state.mode }} · {{ state.running ? '测试中…' : state.stopped ? '已停止' : state.ok ? '完成' : '失败' }}
        <span v-if="!state.running && state.ok"> · 上 {{ state.uploadMbps.toFixed(1) }} / 下 {{ state.downloadMbps.toFixed(1) }} Mbps</span>
      </div>
      <div v-if="state.error" class="nop-err">{{ state.error }}</div>
      <div class="nop-kpis">
        <div class="nop-kpi"><span>实时下载</span><b class="ok">{{ lastDown.toFixed(1) }}<small style="font-size:10px"> Mbps</small></b></div>
        <div class="nop-kpi"><span>实时上传</span><b>{{ lastUp.toFixed(1) }}<small style="font-size:10px"> Mbps</small></b></div>
        <div class="nop-kpi"><span>耗时</span><b>{{ state.elapsedS.toFixed(1) }}<small style="font-size:10px"> s</small></b></div>
      </div>

      <div class="nop-panel">
        <div class="nop-title">实时吞吐曲线</div>
        <svg v-if="curve.length" viewBox="0 0 600 170" style="width:100%;height:180px;color:var(--el-color-primary,#10b981)">
          <line x1="34" y1="135" x2="590" y2="135" stroke="currentColor" stroke-opacity=".3" />
          <text x="6" y="26" font-size="9" fill="currentColor" fill-opacity=".6">{{ maxMbps.toFixed(0) }}</text>
          <text x="6" y="138" font-size="9" fill="currentColor" fill-opacity=".6">0</text>
          <polyline :points="downLine" fill="none" stroke="currentColor" stroke-width="2" stroke-opacity=".85" />
          <polyline v-if="upLine" :points="upLine" fill="none" stroke="currentColor" stroke-width="2" stroke-opacity=".4" stroke-dasharray="4 3" />
          <text x="500" y="16" font-size="9" fill="currentColor">— 下载</text>
          <text x="550" y="16" font-size="9" fill="currentColor" fill-opacity=".5">┄ 上传</text>
        </svg>
        <div v-else class="nop-muted">客户端测速时绘制上传/下载 Mbps</div>
      </div>
    </template>

    <div class="nop-panel">
      <div class="nop-title">客户端日志</div>
      <pre class="nop-log" ref="logEl">{{ (state?.lines || []).join('\n') || '客户端日志…' }}</pre>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import {
  NetopsLanEngineReport, NetopsLanServerStart, NetopsLanServerStatus, NetopsLanServerStop,
  NetopsLanSpeedStart, NetopsLanSpeedStatus, NetopsLanSpeedStop,
} from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'
import './netops.css'

const engines = ref<any>({})
const engine = ref('tcp')
const bind = ref('0.0.0.0')
const srvPort = ref(9527)
const srvId = ref('')
const srv = ref<any>(null)
const srvRunning = ref(false)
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
const xOf = (i: number) => 40 + (curve.value.length > 1 ? i * (545 / (curve.value.length - 1)) : 0)
const yOf = (v: number) => 135 - (Math.max(0, v) / maxMbps.value) * 110
const downLine = computed(() => curve.value.map((s: any, i: number) => `${xOf(i).toFixed(1)},${yOf(s.downMbps || 0).toFixed(1)}`).join(' '))
const upLine = computed(() => {
  if (!curve.value.some((s: any) => s.upMbps > 0)) return ''
  return curve.value.map((s: any, i: number) => `${xOf(i).toFixed(1)},${yOf(s.upMbps || 0).toFixed(1)}`).join(' ')
})

async function checkEngine() { try { engines.value = await NetopsLanEngineReport() } catch { /* ignore */ } }
async function pollServer() {
  if (!srvId.value) return
  try {
    const st = await NetopsLanServerStatus(srvId.value)
    srv.value = st
    srvRunning.value = !!st.running
    if (!st.running && srvTimer) { clearInterval(srvTimer); srvTimer = null }
  } catch { /* ignore */ }
}
async function startServer() {
  error.value = ''
  try {
    srvId.value = await NetopsLanServerStart(bind.value, srvPort.value, engine.value)
    srvRunning.value = true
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
function stop() { if (jobId.value) NetopsLanSpeedStop(jobId.value) }
function exportReport() {
  const st = state.value
  if (!st) return
  downloadText(`内网测速-${stamp()}.txt`,
    `目标 ${st.target}:${st.port} · 引擎 ${st.engine} · 模式 ${st.mode}\n上 ${st.uploadMbps.toFixed(1)} / 下 ${st.downloadMbps.toFixed(1)} Mbps · 耗时 ${st.elapsedS.toFixed(1)}s\n\n${(st.lines || []).join('\n')}`)
}
onMounted(checkEngine)
onUnmounted(() => {
  stopPolling()
  if (jobId.value) NetopsLanSpeedStop(jobId.value)
  if (srvTimer) clearInterval(srvTimer)
  if (srvId.value) NetopsLanServerStop(srvId.value)
})
</script>