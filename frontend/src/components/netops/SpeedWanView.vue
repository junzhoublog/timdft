<template>
  <div class="sw">
    <!-- 参数卡 -->
    <section class="sw-ctrl">
      <div class="sw-row">
        <label>节点
          <select v-model="nodeKey" class="sw-inp node" :disabled="running">
            <option v-for="n in nodes" :key="n.key" :value="n.key">{{ n.name }}</option>
          </select>
        </label>
        <label>流数<input v-model.number="streams" type="number" min="1" max="8" class="sw-inp num" :disabled="running" /></label>
        <span class="sw-actions">
          <button type="button" class="sw-btn" :disabled="!state" @click="exportReport">导出</button>
          <button v-if="running" type="button" class="sw-btn danger" @click="stop">停止</button>
          <button v-else type="button" class="sw-btn primary" @click="start">开始测试</button>
        </span>
      </div>
      <div class="sw-row">
        <label class="sw-grow">上传地址
          <input v-model="uploadUrl" class="sw-inp grow" placeholder="留空跳过上传；填自建上传端点更准确" :disabled="running" />
        </label>
        <span class="sw-unit">{{ streams }} 流下载 · 区间吞吐 · TCP 延迟与抖动</span>
      </div>
      <p class="sw-hint">公共上传端点在国内常被限速，不代表宽带上行。</p>
      <p v-if="error" class="sw-err" role="alert"><span aria-hidden="true">⚠</span>{{ error }}</p>
    </section>

    <!-- 更多测速站点 -->
    <section class="sw-panel sw-ext">
      <div class="sw-sec">更多测速站点<span class="sw-sec-note">点击在浏览器中打开专业在线测速服务；不同运营商结果可能有差异，仅供参考</span></div>
      <div class="sw-ext-btns">
        <a v-for="s in moreSites" :key="s.url" class="sw-ext-btn" :class="s.tone" :href="s.url" target="_blank" rel="noreferrer">{{ s.name }}</a>
      </div>
    </section>

    <!-- 空态 / 启动加载态 -->
    <section v-if="!state && !running" class="sw-panel sw-hero">
      <svg width="44" height="44" viewBox="0 0 48 48" fill="none" aria-hidden="true">
        <path d="M8 34 A 18 18 0 1 1 40 34" stroke="currentColor" stroke-opacity=".3" stroke-width="3" stroke-linecap="round" />
        <path d="M8 34 A 18 18 0 0 1 24 16" stroke="currentColor" stroke-width="3" stroke-linecap="round" />
        <line x1="24" y1="30" x2="33" y2="19" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" />
        <circle cx="24" cy="30" r="3" fill="currentColor" />
      </svg>
      <p class="t">选择节点后点击「开始测试」</p>
      <p class="s">HTTP 下载/上传采样 · 带宽评估 · TCP 延迟与抖动</p>
    </section>
    <section v-else-if="!state && running" class="sw-panel sw-hero">
      <span class="sw-spinner" aria-hidden="true"></span>
      <p class="t">正在启动测速…</p>
    </section>

    <template v-if="state">
      <!-- 状态 + 进度 -->
      <section class="sw-prog-sec">
        <div class="sw-prog-head">
          <span class="sw-meta">节点 {{ state.server || '—' }} · {{ state.phase }}</span>
          <span class="sw-status" :class="statusInfo.cls"><i aria-hidden="true"></i>{{ statusInfo.text }}</span>
          <span class="sw-pct">{{ pct }}%</span>
        </div>
        <div class="sw-prog" role="progressbar" aria-label="测速进度" :aria-valuenow="pct" aria-valuemin="0" aria-valuemax="100">
          <i :class="{ live: running }" :style="{ width: pct + '%' }"></i>
        </div>
      </section>
      <p v-if="state.error" class="sw-err" role="alert"><span aria-hidden="true">⚠</span>{{ state.error }}</p>

      <!-- 三列主体：仪表 / 曲线 / 日志 -->
      <div class="sw-body">
        <section class="sw-panel sw-gauge-col">
          <div class="sw-sec">实时下载</div>
          <svg class="sw-gauge" width="200" height="170" viewBox="0 0 200 170" role="img" :aria-label="`实时下载 ${gaugeVal.toFixed(1)} Mbps`">
            <path class="sw-gauge-track" :d="gaugeArc" pathLength="100" />
            <path v-if="gaugePct > 0" class="sw-gauge-val" :d="gaugeArc" pathLength="100" :stroke-dasharray="`${gaugePct} 100`" :style="{ stroke: gaugeColor, color: gaugeColor }" />
            <text class="sw-gauge-lab" :x="gaugeStart.x - 4" :y="gaugeStart.y + 16" text-anchor="middle">0</text>
            <text class="sw-gauge-lab" :x="gaugeEnd.x + 4" :y="gaugeEnd.y + 16" text-anchor="middle">{{ gaugeMax }}</text>
            <text class="sw-gauge-num" x="100" y="94" text-anchor="middle">{{ gaugeVal.toFixed(1) }}</text>
            <text class="sw-gauge-cap" x="100" y="112" text-anchor="middle">Mbps</text>
          </svg>
          <div class="sw-meta-grid">
            <div class="sw-m"><span>延迟</span><b>{{ state.latencyMs.toFixed(1) }}<small> ms</small></b></div>
            <div class="sw-m"><span>抖动</span><b>{{ state.jitterMs.toFixed(1) }}<small> ms</small></b></div>
            <div class="sw-m"><span>峰值</span><b>{{ state.peakMbps.toFixed(1) }}<small> Mbps</small></b></div>
            <div class="sw-m"><span>上传</span><b>{{ state.uploadMbps ? state.uploadMbps.toFixed(1) : '—' }}<small> Mbps</small></b></div>
          </div>
          <p v-if="!state.running && !state.error" class="sw-tag">{{ state.server }} · {{ state.quality || '—' }} · {{ state.grade || '—' }}</p>
          <p class="sw-sub">已下 {{ state.downloadedMB.toFixed(1) }} MB · 耗时 {{ state.elapsedS.toFixed(1) }}s</p>
        </section>

        <section class="sw-panel sw-line-col">
          <div class="sw-sec">吞吐曲线<span class="sw-legend"><i class="dn" aria-hidden="true"></i>下载<i class="up" aria-hidden="true"></i>上传</span></div>
          <svg v-if="curve.length" class="sw-chart" :width="W" :height="H" :viewBox="`0 0 ${W} ${H}`" role="img" aria-label="下载与上传吞吐曲线，单位 Mbps">
            <defs>
              <linearGradient :id="areaGrad" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0" style="stop-color:var(--sw-cyan);stop-opacity:.26" />
                <stop offset="1" style="stop-color:var(--sw-cyan);stop-opacity:.02" />
              </linearGradient>
            </defs>
            <rect class="sw-plot" :x="L" :y="T" :width="R - L" :height="B - T" rx="4" />
            <g v-for="(t, i) in yTicks" :key="'y' + i">
              <line class="sw-split" :x1="L" :x2="R" :y1="t.y" :y2="t.y" />
              <text class="sw-tick" :x="L - 6" :y="t.y + 3" text-anchor="end">{{ t.label }}</text>
            </g>
            <line class="sw-axis" :x1="L" :x2="R" :y1="B" :y2="B" />
            <path v-if="downArea" :d="downArea" :fill="`url(#${areaGrad})`" />
            <polyline class="sw-line-dn" :points="downLine" />
            <polyline v-if="upLine" class="sw-line-up" :points="upLine" />
            <circle v-if="lastPt" class="sw-end-dot" :cx="lastPt.x" :cy="lastPt.y" r="3" />
            <text v-for="(t, i) in xLabels" :key="'x' + i" class="sw-tick" :x="t.x" :y="B + 16" text-anchor="middle">{{ t.label }}</text>
            <text class="sw-tick" x="10" y="14">Mbps</text>
          </svg>
          <div v-else class="sw-empty">{{ running ? '采样中，即将绘制实时 Mbps…' : '开始后绘制实时 Mbps' }}</div>
        </section>

        <section class="sw-panel sw-log-col">
          <div class="sw-sec">过程日志<span class="sw-count">{{ state.lines?.length || 0 }}</span></div>
          <pre ref="logEl" class="sw-log">{{ (state.lines || []).join('\n') || '等待开始…' }}</pre>
        </section>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { NetopsSpeedNodes, NetopsSpeedStart, NetopsSpeedStatus, NetopsSpeedStop } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'

const nodes = ref<any[]>([{ key: 'auto', name: '自动（优先国内节点）' }])
const nodeKey = ref('auto')
const streams = ref(4)
const uploadUrl = ref('')
const stopping = ref(false)
const running = ref(false)
const error = ref('')
const jobId = ref('')
const state = ref<any>(null)
const logEl = ref<HTMLElement | null>(null)
let timer: any = null
let grace = 0
const moreSites = [
  { name: '中国科学技术大学测速', url: 'https://test.ustc.edu.cn/', tone: 'green' },
  { name: 'Speedtest.cn', url: 'https://www.speedtest.cn/', tone: 'blue' },
  { name: 'Speedtest.net 国际版', url: 'https://www.speedtest.net/', tone: 'purple' },
]

const curve = computed(() => state.value?.samples || [])
const maxMbps = computed(() => Math.max(1, ...curve.value.map((s: any) => Math.max(s.downMbps || 0, s.upMbps || 0))))
const lastDown = computed(() => {
  const list = curve.value.filter((s: any) => s.downMbps > 0)
  return list.length ? list[list.length - 1].downMbps : (state.value?.downloadMbps || 0)
})

// 仪表：完成后用平均下载，测试中用最近一次采样（与参考组件一致）
const gaugeVal = computed(() => (state.value?.downloadMbps > 0 ? state.value.downloadMbps : lastDown.value))
const gaugeMax = computed(() => Math.max(100, Math.ceil(gaugeVal.value / 50) * 50 || 100))
const gaugePct = computed(() => Math.min(100, (gaugeVal.value / gaugeMax.value) * 100))
const gaugeColor = computed(() => {
  const v = gaugeVal.value
  return v >= 100 ? 'var(--sw-green)' : v >= 50 ? 'var(--sw-cyan)' : v >= 20 ? 'var(--sw-amber)' : 'var(--sw-rose)'
})
// 240° 圆弧：210° → -30°，圆心 (100,96) 半径 74
const polar = (deg: number) => ({ x: 100 + 74 * Math.cos(deg * Math.PI / 180), y: 96 - 74 * Math.sin(deg * Math.PI / 180) })
const gaugeStart = polar(210)
const gaugeEnd = polar(-30)
const gaugeArc = `M ${gaugeStart.x.toFixed(2)} ${gaugeStart.y.toFixed(2)} A 74 74 0 1 1 ${gaugeEnd.x.toFixed(2)} ${gaugeEnd.y.toFixed(2)}`

// 状态与进度（后端按阶段推进，无百分比事件，按阶段映射）
const statusInfo = computed(() => {
  const st = state.value
  if (!st) return { cls: 'live', text: '初始化' }
  if (st.running && stopping.value) return { cls: 'stop', text: '正在停止' }
  if (st.running) return { cls: 'live', text: '测试中' }
  if (st.error) return { cls: 'bad', text: '失败' }
  if (st.stopped) return { cls: 'stop', text: '已停止' }
  return { cls: 'done', text: '完成' }
})
const pct = computed(() => {
  const st = state.value
  if (!st) return 0
  if (!st.running) return 100
  const ph = st.phase || ''
  if (ph.startsWith('延迟')) return 15
  if (ph.startsWith('下载')) return Math.min(75, 25 + curve.value.length * 2)
  if (ph.startsWith('上传')) return 85
  return 8
})

// SVG 曲线几何（显式 width/height，viewBox 等比缩放）
const W = 640, H = 230, L = 46, R = 624, T = 18, B = 192
let gradSeq = 0
const uid = ++gradSeq
const areaGrad = `sw-area-${uid}`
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
const lastPt = computed(() => {
  if (!curve.value.length) return null
  const i = curve.value.length - 1
  return { x: xOf(i), y: yOf(curve.value[i].downMbps || 0) }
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
  stopping.value = false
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
function stop() { stopping.value = true; if (jobId.value) NetopsSpeedStop(jobId.value) }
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

<style scoped>
/* 深色海军蓝 + 青绿/橙；浅色主题经 :root[data-theme='light'] 覆盖同一组变量 */
.sw {
  --sw-bg0: #0d1b31;
  --sw-bg1: #0a1424;
  --sw-panel: #10203a;
  --sw-panel2: #16294a;
  --sw-inset: #0b1830;
  --sw-line: rgba(126, 166, 222, 0.16);
  --sw-line2: rgba(126, 166, 222, 0.32);
  --sw-text: #e9f1fc;
  --sw-muted: #92a9ca;
  --sw-cyan: #2dd4bf;
  --sw-cyan2: #22d3ee;
  --sw-orange: #fb923c;
  --sw-rose: #fb7185;
  --sw-amber: #fbbf24;
  --sw-green: #34d399;
  --sw-on-accent: #05131f;

  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--sw-line);
  border-radius: 12px;
  background: linear-gradient(180deg, var(--sw-bg0), var(--sw-bg1));
  color: var(--sw-text);
  font-size: 12px;
  min-width: 0;
}
:root[data-theme='light'] .sw {
  --sw-bg0: #f5f8fd;
  --sw-bg1: #edf2fa;
  --sw-panel: #ffffff;
  --sw-panel2: #f0f4fb;
  --sw-inset: #f6f9fd;
  --sw-line: rgba(28, 60, 110, 0.14);
  --sw-line2: rgba(28, 60, 110, 0.3);
  --sw-text: #17253d;
  --sw-muted: #52658a;
  --sw-cyan: #0d9488;
  --sw-cyan2: #0891b2;
  --sw-orange: #ea580c;
  --sw-rose: #e11d48;
  --sw-amber: #b45309;
  --sw-green: #047857;
  --sw-on-accent: #ffffff;
}

.sw :is(button, input, select, a):focus-visible {
  outline: 2px solid var(--sw-cyan2);
  outline-offset: 2px;
}

/* ── 参数卡 ── */
.sw-ctrl {
  border: 1px solid var(--sw-line);
  background: var(--sw-panel);
  border-radius: 10px;
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.sw-row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.sw-row label { display: flex; align-items: center; gap: 5px; font-size: 11px; color: var(--sw-muted); white-space: nowrap; }
.sw-grow { flex: 1; min-width: 220px; }
.sw-inp {
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--sw-line2);
  border-radius: 7px;
  background: var(--sw-panel2);
  color: var(--sw-text);
  font-size: 12px;
  font-family: inherit;
  outline: none;
  min-width: 0;
}
.sw-inp:focus { border-color: var(--sw-cyan2); }
.sw-inp:disabled { opacity: .5; cursor: not-allowed; }
.sw-inp.node { width: 210px; }
.sw-inp.num { width: 64px; }
.sw-inp.grow { flex: 1; min-width: 160px; }
.sw-unit { font-size: 11px; color: var(--sw-muted); white-space: nowrap; }
.sw-actions { display: inline-flex; gap: 6px; margin-left: auto; }
.sw-btn {
  height: 28px;
  padding: 0 14px;
  border: 1px solid var(--sw-line2);
  border-radius: 7px;
  background: transparent;
  color: var(--sw-text);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  transition: background-color .15s ease, border-color .15s ease, box-shadow .15s ease;
}
.sw-btn:hover:not(:disabled) { background: var(--sw-panel2); }
.sw-btn:disabled { opacity: .45; cursor: not-allowed; }
.sw-btn.primary {
  background: linear-gradient(135deg, var(--sw-cyan2), var(--sw-cyan));
  border-color: transparent;
  color: var(--sw-on-accent);
  font-weight: 700;
}
.sw-btn.primary:hover:not(:disabled) { box-shadow: 0 0 14px color-mix(in srgb, var(--sw-cyan2) 45%, transparent); }
.sw-btn.danger { color: var(--sw-rose); border-color: color-mix(in srgb, var(--sw-rose) 45%, transparent); }
.sw-btn.danger:hover:not(:disabled) { background: color-mix(in srgb, var(--sw-rose) 12%, transparent); }
.sw-hint { margin: 0; font-size: 11px; color: var(--sw-muted); }
.sw-err {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin: 0;
  padding: 7px 10px;
  border-radius: 8px;
  font-size: 12px;
  color: var(--sw-rose);
  background: color-mix(in srgb, var(--sw-rose) 10%, transparent);
  border: 1px solid color-mix(in srgb, var(--sw-rose) 35%, transparent);
}

/* ── 面板通用 ── */
.sw-panel {
  display: flex;
  flex-direction: column;
  min-width: 0;
  border: 1px solid var(--sw-line);
  background: var(--sw-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.sw-sec {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 8px;
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 1px;
  text-transform: uppercase;
  color: var(--sw-muted);
}
.sw-sec-note { margin-left: auto; font-size: 10px; font-weight: 400; letter-spacing: 0; text-transform: none; }
.sw-count {
  margin-left: auto;
  padding: 1px 7px;
  border-radius: 999px;
  font-family: var(--font-mono, monospace);
  font-size: 10px;
  color: var(--sw-cyan2);
  background: color-mix(in srgb, var(--sw-cyan2) 12%, transparent);
}
.sw-empty {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  min-height: 120px;
  padding: 16px;
  color: var(--sw-muted);
  font-size: 12px;
}

/* ── 更多测速站点 ── */
.sw-ext-btns { display: flex; flex-wrap: wrap; gap: 8px; }
.sw-ext-btn {
  display: inline-flex;
  align-items: center;
  height: 28px;
  padding: 0 12px;
  border-radius: 7px;
  color: #fff;
  font-size: 12px;
  font-weight: 600;
  text-decoration: none;
  transition: filter .15s ease;
}
.sw-ext-btn:hover { filter: brightness(1.12); }
.sw-ext-btn.green { background: #16a34a; }
.sw-ext-btn.blue { background: #2563eb; }
.sw-ext-btn.purple { background: #7c3aed; }
:root[data-theme='light'] .sw-ext-btn.green { background: #15803d; }
:root[data-theme='light'] .sw-ext-btn.blue { background: #1d4ed8; }
:root[data-theme='light'] .sw-ext-btn.purple { background: #6d28d9; }

/* ── 空态 / 加载态 ── */
.sw-hero { align-items: center; justify-content: center; gap: 8px; padding: 36px 16px; text-align: center; }
.sw-hero svg { color: var(--sw-cyan2); opacity: .9; }
.sw-hero p { margin: 0; }
.sw-hero .t { font-size: 13px; font-weight: 600; color: var(--sw-text); }
.sw-hero .s { font-size: 11px; color: var(--sw-muted); }
.sw-spinner {
  width: 18px;
  height: 18px;
  border-radius: 50%;
  border: 2px solid var(--sw-line2);
  border-top-color: var(--sw-cyan2);
  animation: sw-spin .8s linear infinite;
}
@keyframes sw-spin { to { transform: rotate(360deg); } }

/* ── 状态 + 进度 ── */
.sw-prog-sec { padding: 0 2px; }
.sw-prog-head { display: flex; align-items: center; gap: 8px; margin-bottom: 6px; }
.sw-meta { font-size: 11px; color: var(--sw-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.sw-status {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 2px 9px;
  border-radius: 999px;
  border: 1px solid;
  font-size: 11px;
  white-space: nowrap;
}
.sw-status i { width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
.sw-status.live { color: var(--sw-cyan2); border-color: color-mix(in srgb, var(--sw-cyan2) 40%, transparent); background: color-mix(in srgb, var(--sw-cyan2) 10%, transparent); }
.sw-status.live i { animation: sw-pulse 1.2s ease-in-out infinite; }
.sw-status.done { color: var(--sw-green); border-color: color-mix(in srgb, var(--sw-green) 40%, transparent); background: color-mix(in srgb, var(--sw-green) 10%, transparent); }
.sw-status.stop { color: var(--sw-amber); border-color: color-mix(in srgb, var(--sw-amber) 40%, transparent); background: color-mix(in srgb, var(--sw-amber) 10%, transparent); }
.sw-status.bad { color: var(--sw-rose); border-color: color-mix(in srgb, var(--sw-rose) 40%, transparent); background: color-mix(in srgb, var(--sw-rose) 10%, transparent); }
@keyframes sw-pulse { 50% { opacity: .35; } }
.sw-pct { margin-left: auto; font-family: var(--font-mono, monospace); font-size: 12px; font-weight: 700; color: var(--sw-cyan2); }
.sw-prog { height: 8px; border-radius: 4px; background: var(--sw-panel2); border: 1px solid var(--sw-line); overflow: hidden; }
.sw-prog i {
  position: relative;
  display: block;
  height: 100%;
  border-radius: 4px;
  background: linear-gradient(90deg, var(--sw-cyan2), var(--sw-orange));
  transition: width .4s ease;
  overflow: hidden;
}
.sw-prog i.live::after {
  content: '';
  position: absolute;
  inset: 0;
  background: linear-gradient(90deg, transparent, rgba(255, 255, 255, .35), transparent);
  transform: translateX(-100%);
  animation: sw-sweep 1.6s ease-in-out infinite;
}
@keyframes sw-sweep { to { transform: translateX(100%); } }

/* ── 三列主体 ── */
.sw-body { display: grid; grid-template-columns: 240px 1.3fr 1fr; gap: 10px; align-items: stretch; }

/* 仪表 */
.sw-gauge-col { align-items: center; }
.sw-gauge-col .sw-sec { align-self: flex-start; }
.sw-gauge { display: block; width: 200px; max-width: 100%; height: auto; }
.sw-gauge-track { fill: none; stroke: color-mix(in srgb, var(--sw-muted) 25%, transparent); stroke-width: 14; stroke-linecap: round; }
.sw-gauge-val {
  fill: none;
  stroke-width: 14;
  stroke-linecap: round;
  filter: drop-shadow(0 0 6px color-mix(in srgb, currentColor 40%, transparent));
  transition: stroke-dasharray .4s ease;
}
.sw-gauge-lab { fill: var(--sw-muted); font-family: var(--font-mono, monospace); font-size: 9px; }
.sw-gauge-num { fill: var(--sw-text); font-family: var(--font-mono, monospace); font-size: 26px; font-weight: 700; }
.sw-gauge-cap { fill: var(--sw-muted); font-size: 10px; }
.sw-meta-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 6px; width: 100%; margin-top: 4px; }
.sw-m {
  background: var(--sw-panel2);
  border-radius: 8px;
  padding: 8px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.sw-m span { font-size: 10px; color: var(--sw-muted); }
.sw-m b { font-size: 15px; font-family: var(--font-mono, monospace); }
.sw-m small { font-size: 10px; color: var(--sw-muted); font-weight: 400; }
.sw-tag { margin: 8px 0 0; font-size: 11px; color: var(--sw-cyan); text-align: center; }
.sw-sub { margin: 6px 0 0; font-size: 10.5px; color: var(--sw-muted); text-align: center; }

/* 曲线 */
.sw-legend { margin-left: auto; display: inline-flex; align-items: center; gap: 5px; font-size: 10px; font-weight: 400; letter-spacing: 0; text-transform: none; }
.sw-legend i { display: inline-block; width: 14px; height: 0; margin-left: 6px; }
.sw-legend i.dn { border-top: 2px solid var(--sw-cyan); }
.sw-legend i.up { border-top: 2px dashed var(--sw-orange); }
.sw-chart { display: block; width: 100%; height: auto; min-height: 170px; }
.sw-plot { fill: var(--sw-inset); fill-opacity: .55; }
.sw-axis { stroke: var(--sw-line2); stroke-width: 1; }
.sw-split { stroke: var(--sw-line); stroke-dasharray: 3 3; }
.sw-tick { fill: var(--sw-muted); font-size: 9px; font-family: var(--font-mono, monospace); }
.sw-line-dn { fill: none; stroke: var(--sw-cyan); stroke-width: 2.5; stroke-linecap: round; stroke-linejoin: round; }
.sw-line-up { fill: none; stroke: var(--sw-orange); stroke-width: 2; stroke-dasharray: 5 4; stroke-linecap: round; stroke-linejoin: round; }
.sw-end-dot { fill: var(--sw-cyan); stroke: var(--sw-panel); stroke-width: 1.5; }

/* 日志 */
.sw-log {
  flex: 1;
  margin: 0;
  padding: 8px;
  border: 1px solid var(--sw-line);
  border-radius: 8px;
  background: var(--sw-inset);
  font-family: var(--font-mono, monospace);
  font-size: 10.5px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-all;
  min-height: 180px;
  max-height: 320px;
  overflow-y: auto;
  color: var(--sw-text);
  user-select: text;
  -webkit-user-select: text;
}

/* ── 响应式 ── */
@media (max-width: 1100px) {
  .sw-body { grid-template-columns: 220px 1fr; }
  .sw-log-col { grid-column: 1 / -1; }
}
@media (max-width: 760px) {
  .sw-body { grid-template-columns: 1fr; }
  .sw-log-col { grid-column: auto; }
  .sw-actions { margin-left: 0; }
  .sw-grow { min-width: 100%; }
  .sw-sec-note { display: none; }
}

@media (prefers-reduced-motion: reduce) {
  .sw *, .sw *::before, .sw *::after {
    animation-duration: .01ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: .01ms !important;
  }
}
</style>