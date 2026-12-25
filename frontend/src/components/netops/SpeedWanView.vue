<template>
  <div class="nop">
    <div class="nop-bar">
      <label>节点
        <select v-model="nodeKey" class="nop-inp" style="max-width:230px;flex:0 0 auto" :disabled="running">
          <option v-for="n in nodes" :key="n.key" :value="n.key">{{ n.name }}</option>
        </select>
      </label>
      <label>流数<input v-model.number="streams" type="number" class="nop-inp num" :disabled="running" /></label>
      <label>上传地址<input v-model="uploadUrl" class="nop-inp wide" placeholder="留空跳过上传；填自建上传端点更准确" :disabled="running" /></label>
      <button class="nop-btn ghost" :disabled="!state" @click="exportReport">导出</button>
      <button v-if="running" class="nop-btn ghost" @click="stop">停止</button>
      <button v-else class="nop-btn" @click="start">开始测试</button>
    </div>
    <div class="nop-muted">HTTP 下载/上传采样 · 带宽评估 · TCP 延迟与抖动。{{ streams }} 流下载 · 区间吞吐。公共上传端点在国内常被限速，不代表宽带上行。</div>

    <div v-if="error" class="nop-err">{{ error }}</div>
    <template v-if="state">
      <div class="nop-verdict" :class="state.error ? 'bad' : state.running ? 'neutral' : 'good'">
        节点 {{ state.server || '—' }} · {{ state.phase }}<span v-if="!state.running && !state.error"> · 下载 {{ state.downloadMbps.toFixed(1) }} Mbps · {{ state.grade }}</span>
      </div>
      <div v-if="state.error" class="nop-err">{{ state.error }}</div>
      <div class="nop-kpis">
        <div class="nop-kpi"><span>实时下载</span><b class="ok">{{ lastDown.toFixed(1) }}<small style="font-size:10px"> Mbps</small></b></div>
        <div class="nop-kpi"><span>峰值</span><b>{{ state.peakMbps.toFixed(1) }}<small style="font-size:10px"> Mbps</small></b></div>
        <div class="nop-kpi"><span>上传</span><b>{{ state.uploadMbps ? state.uploadMbps.toFixed(1) : '—' }}<small style="font-size:10px"> Mbps</small></b></div>
        <div class="nop-kpi"><span>延迟</span><b>{{ state.latencyMs.toFixed(1) }}<small style="font-size:10px"> ms</small></b></div>
        <div class="nop-kpi"><span>抖动</span><b>{{ state.jitterMs.toFixed(1) }}<small style="font-size:10px"> ms</small></b></div>
        <div class="nop-kpi"><span>质量 / 等级</span><b style="font-size:13px">{{ state.quality || '—' }} / {{ state.grade || '—' }}</b></div>
      </div>
      <div class="nop-muted">已下 {{ state.downloadedMB.toFixed(1) }} MB · 耗时 {{ state.elapsedS.toFixed(1) }}s</div>

      <div class="nop-panel">
        <div class="nop-title">吞吐曲线</div>
        <svg v-if="curve.length" viewBox="0 0 600 170" style="width:100%;height:180px;color:var(--el-color-primary,#10b981)">
          <line x1="34" y1="135" x2="590" y2="135" stroke="currentColor" stroke-opacity=".3" />
          <text x="6" y="26" font-size="9" fill="currentColor" fill-opacity=".6">{{ maxMbps.toFixed(0) }}</text>
          <text x="6" y="138" font-size="9" fill="currentColor" fill-opacity=".6">0</text>
          <polyline :points="downLine" fill="none" stroke="currentColor" stroke-width="2" stroke-opacity=".85" />
          <polyline v-if="upLine" :points="upLine" fill="none" stroke="currentColor" stroke-width="2" stroke-opacity=".4" stroke-dasharray="4 3" />
          <text x="500" y="16" font-size="9" fill="currentColor">— 下载</text>
          <text x="550" y="16" font-size="9" fill="currentColor" fill-opacity=".5">┄ 上传</text>
        </svg>
        <div v-else class="nop-muted">开始后绘制实时 Mbps</div>
      </div>

      <div class="nop-panel">
        <div class="nop-title">更多测速站点</div>
        <div class="nop-bar">
          <a v-for="s in moreSites" :key="s.url" class="nop-chip" :href="s.url" target="_blank" rel="noreferrer" style="text-decoration:none">{{ s.name }}</a>
        </div>
        <div class="nop-muted">点击在浏览器中打开专业在线测速服务；不同运营商结果可能有差异，仅供参考。</div>
      </div>
    </template>
    <div v-else-if="!running" class="nop-muted">待命 · {{ streams }} 流下载 · 区间吞吐 · TCP 延迟</div>

    <div class="nop-panel">
      <div class="nop-title">过程日志</div>
      <pre class="nop-log" ref="logEl">{{ (state?.lines || []).join('\n') || '等待开始…' }}</pre>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { NetopsSpeedNodes, NetopsSpeedStart, NetopsSpeedStatus, NetopsSpeedStop } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'
import './netops.css'

const nodes = ref<any[]>([{ key: 'auto', name: '自动（优先国内节点）' }])
const nodeKey = ref('auto')
const streams = ref(4)
const uploadUrl = ref('')
const running = ref(false)
const error = ref('')
const jobId = ref('')
const state = ref<any>(null)
const logEl = ref<HTMLElement | null>(null)
let timer: any = null
let grace = 0
const moreSites = [
  { name: '中国科学技术大学测速', url: 'https://test.ustc.edu.cn/' },
  { name: 'Speedtest.net 国际版', url: 'https://www.speedtest.net/' },
]

const curve = computed(() => state.value?.samples || [])
const maxMbps = computed(() => Math.max(1, ...curve.value.map((s: any) => Math.max(s.downMbps || 0, s.upMbps || 0))))
const lastDown = computed(() => {
  const list = curve.value.filter((s: any) => s.downMbps > 0)
  return list.length ? list[list.length - 1].downMbps : (state.value?.downloadMbps || 0)
})
const xOf = (i: number) => 40 + (curve.value.length > 1 ? i * (545 / (curve.value.length - 1)) : 0)
const yOf = (v: number) => 135 - (Math.max(0, v) / maxMbps.value) * 110
const downLine = computed(() => curve.value.map((s: any, i: number) => `${xOf(i).toFixed(1)},${yOf(s.downMbps || 0).toFixed(1)}`).join(' '))
const upLine = computed(() => {
  if (!curve.value.some((s: any) => s.upMbps > 0)) return ''
  return curve.value.map((s: any, i: number) => `${xOf(i).toFixed(1)},${yOf(s.upMbps || 0).toFixed(1)}`).join(' ')
})

async function poll() {
  if (!jobId.value) return
  try {
    const st = await NetopsSpeedStatus(jobId.value)
    state.value = st
    running.value = !!st.running
    await nextTick()
    if (logEl.value) logEl.value.scrollTop = logEl.value.scrollHeight
    if (!st.running) { grace++; if (grace > 2) stopPolling() }
  } catch (e: any) { error.value = e?.message || String(e); stopPolling() }
}
function stopPolling() { if (timer) { clearInterval(timer); timer = null } running.value = false }
async function start() {
  clear()
  error.value = ''
  grace = 0
  try {
    jobId.value = await NetopsSpeedStart(nodeKey.value, uploadUrl.value.trim(), streams.value)
    running.value = true
    timer = setInterval(poll, 500)
    poll()
  } catch (e: any) { error.value = e?.message || String(e) }
}
function stop() { if (jobId.value) NetopsSpeedStop(jobId.value) }
function clear() {
  stopPolling()
  if (jobId.value) NetopsSpeedStop(jobId.value)
  jobId.value = ''
  state.value = null
  grace = 0
}
function exportReport() {
  const st = state.value
  if (!st) return
  downloadText(`外网测速-${stamp()}.txt`,
    `节点 ${st.server} · 下载 ${st.downloadMbps.toFixed(2)} Mbps · 峰值 ${st.peakMbps.toFixed(2)} Mbps · 上传 ${st.uploadMbps.toFixed(2)} Mbps\n延迟 ${st.latencyMs.toFixed(1)} ms · 抖动 ${st.jitterMs.toFixed(1)} ms · 质量 ${st.quality} · ${st.grade}\n已下 ${st.downloadedMB.toFixed(1)} MB · 耗时 ${st.elapsedS.toFixed(1)}s\n\n${(st.lines || []).join('\n')}`)
}
onMounted(async () => { try { nodes.value = await NetopsSpeedNodes() } catch { /* keep default */ } })
onUnmounted(() => { stopPolling(); if (jobId.value) NetopsSpeedStop(jobId.value) })
</script>