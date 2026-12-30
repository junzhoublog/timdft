<template>
  <div class="st">
    <!-- 参数卡 -->
    <section class="st-ctrl">
      <div class="st-sec">测试配置</div>
      <div class="st-row">
        <span class="st-lab">服务器</span>
        <label class="st-check"><input v-model="server" type="radio" value="main" :disabled="running" />主服务器</label>
        <label class="st-check"><input v-model="server" type="radio" value="backup" :disabled="running" />备用服务器</label>
        <input v-model="mainAddr" class="st-inp grow" placeholder="主服务器 IP:端口，如 192.168.99.1:80" :disabled="running" />
        <input v-model="backupAddr" class="st-inp grow" placeholder="备用服务器 IP:端口（可选）" :disabled="running" />
      </div>
      <div class="st-row">
        <span class="st-lab">延迟(ms)</span>
        <input v-model.number="delayMs" type="number" min="1" class="st-inp num" :disabled="running" />
        <span class="st-lab gap">线程数</span>
        <input v-model.number="threads" type="number" min="1" max="64" class="st-inp num" :disabled="running" />
        <span class="st-lab gap">最大连接</span>
        <input v-model.number="maxConn" type="number" min="1" max="10000" class="st-inp num wide" :disabled="running" />
        <span class="st-lab gap">失败上限</span>
        <input v-model.number="failLimit" type="number" min="1" class="st-inp num" :disabled="running" />
        <span class="st-actions">
          <button type="button" class="st-btn" :disabled="!st" @click="exportReport">导出</button>
          <button v-if="running" type="button" class="st-btn" @click="stop">停止</button>
          <button v-else type="button" class="st-btn primary" @click="start">开始测试</button>
        </span>
      </div>
      <p class="st-hint">成功连接保持「存活」直到结束并计入并发峰值；失败达到上限自动停止并全部释放（已释放 N）。仅用于你有权测试的服务器。</p>
      <p v-if="error" class="st-err" role="alert"><span aria-hidden="true">⚠</span>{{ error }}</p>
    </section>

    <!-- 状态行（对齐参考：成功/失败/耗时/已释放） -->
    <div class="st-verdict" :class="running ? 'run' : st?.stopReason === '已达最大连接' ? 'good' : 'neutral'" aria-live="polite">
      最大并发 TCP 连接数压测 · {{ running ? '测试中' : '已停止' }} | 成功: {{ st?.success ?? 0 }} | 失败: {{ st?.fail ?? 0 }} | 耗时: {{ fmtT(st?.elapsedS) }} · 已释放 {{ st?.released ?? 0 }}
    </div>

    <!-- KPI 四卡 -->
    <section class="st-stats">
      <div class="st-stat green"><span>累计成功</span><b>{{ st?.success ?? '—' }}</b></div>
      <div class="st-stat teal"><span>并发峰值</span><b>{{ st?.peak ?? '—' }}</b></div>
      <div class="st-stat rose"><span>失败次数</span><b>{{ st?.fail ?? '—' }}</b></div>
      <div class="st-stat blue"><span>运行时间</span><b>{{ fmtT(st?.elapsedS) }}</b></div>
    </section>
    <p class="st-meta-row" v-if="st?.stopReason">停止原因 {{ st.stopReason }} · {{ st.server }} {{ st.target }} · 线程 {{ st.threads }} · 延迟 {{ st.delayMs }}ms</p>

    <!-- 实时曲线（累计成功 / 失败次数） -->
    <section class="st-panel">
      <div class="st-sec">实时曲线<span class="st-legend"><i class="lg green"></i>累计成功 <i class="lg rose"></i>失败次数</span></div>
      <svg v-if="curve.success.length" class="st-chart" viewBox="0 0 640 200" role="img" aria-label="累计成功与失败次数实时曲线">
        <line x1="46" y1="176" x2="624" y2="176" stroke="var(--st-line)" stroke-width="1" />
        <line x1="46" y1="14" x2="46" y2="176" stroke="var(--st-line)" stroke-width="1" />
        <text x="40" y="20" text-anchor="end" font-size="10" fill="var(--st-muted)">{{ curve.maxY }}</text>
        <text x="40" y="180" text-anchor="end" font-size="10" fill="var(--st-muted)">0</text>
        <text x="46" y="194" font-size="10" fill="var(--st-muted)">0s</text>
        <text x="624" y="194" text-anchor="end" font-size="10" fill="var(--st-muted)">{{ curve.maxXSec }}s</text>
        <polyline :points="curve.success" fill="none" stroke="var(--st-green)" stroke-width="2" stroke-linejoin="round" />
        <polyline :points="curve.fail" fill="none" stroke="var(--st-rose)" stroke-width="2" stroke-linejoin="round" stroke-dasharray="5 3" />
      </svg>
      <div v-else class="st-empty">开始测试后实时绘制累计成功/失败曲线</div>
    </section>

    <!-- 运行日志（逐连接 #n(存活 n)） -->
    <section class="st-panel">
      <div class="st-sec">运行日志<span class="st-count">{{ st?.lines.length || 0 }}</span></div>
      <pre class="st-log" aria-live="polite">{{ (st?.lines || []).join('\n') || '开始测试后逐条显示：开始测试 · 主服务器 · IPv4:端口 · 线程数 · 失败达到上限后停止；连接成功 #1 (存活 1)…' }}</pre>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { NetopsSessionStart, NetopsSessionStatus, NetopsSessionStop } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'

const server = ref<'main' | 'backup'>('main')
const mainAddr = ref('183.2.172.177:80')
const backupAddr = ref('14.152.80.169:80')
const delayMs = ref(100)
const threads = ref(10)
const maxConn = ref(10000)
const failLimit = ref(100)
const running = ref(false)
const error = ref('')
const st = ref<any>(null)
let jobId = ''
let timer: ReturnType<typeof setInterval> | null = null

const target = computed(() => (server.value === 'backup' && backupAddr.value.trim() ? backupAddr.value.trim() : mainAddr.value.trim()))
const serverName = computed(() => (server.value === 'backup' ? '备用服务器' : '主服务器'))

function fmtT(s?: number) {
  if (s == null) return '—'
  return s >= 10 ? `${Math.round(s)}s` : `${s.toFixed(1)}s`
}
function stopTimer() { if (timer) { clearInterval(timer); timer = null } }

const curve = computed(() => {
  const samples = st.value?.samples || []
  const maxY = Math.max(1, ...samples.map((s: any) => Math.max(s.success, s.fail)))
  const lastMs = samples.length ? samples[samples.length - 1].atMs : 1
  const maxXSec = Math.max(1, Math.ceil(lastMs / 1000))
  const X = (ms: number) => 46 + (ms / 1000 / maxXSec) * (624 - 46)
  const Y = (v: number) => 176 - (v / maxY) * (176 - 14)
  const pts = (key: 'success' | 'fail') => samples.map((s: any) => `${X(s.atMs).toFixed(1)},${Y(s[key]).toFixed(1)}`).join(' ')
  return { success: pts('success'), fail: pts('fail'), maxY, maxXSec }
})

async function start() {
  if (!target.value) { error.value = '请填写主服务器地址（IP:端口）'; return }
  running.value = true
  error.value = ''
  st.value = null
  stopTimer()
  try {
    jobId = await NetopsSessionStart(target.value, serverName.value, delayMs.value, threads.value, maxConn.value, failLimit.value)
    timer = setInterval(poll, 500)
    await poll()
  } catch (e: any) {
    error.value = e?.message || String(e)
    running.value = false
    stopTimer()
  }
}

async function poll() {
  if (!jobId) return
  try {
    const s = await NetopsSessionStatus(jobId)
    st.value = s
    if (!s.running) stopTimer()
    running.value = !!s.running
  } catch (e: any) {
    error.value = e?.message || String(e)
    running.value = false
    stopTimer()
  }
}

function stop() { if (jobId) NetopsSessionStop(jobId).catch(() => {}) }
onUnmounted(() => { stopTimer(); if (jobId) NetopsSessionStop(jobId).catch(() => {}) })

function exportReport() {
  if (!st.value) return
  const s = st.value
  downloadText(`会话测试-${stamp()}.txt`,
    `最大并发 TCP 连接数压测 · ${s.stopReason || '已停止'} | 成功: ${s.success} | 失败: ${s.fail} | 耗时: ${fmtT(s.elapsedS)} · 已释放 ${s.released}\n` +
    `${s.server} ${s.target} · 线程 ${s.threads} · 延迟 ${s.delayMs}ms · 最大连接 ${s.maxConn} · 失败上限 ${s.failLimit}\n\n` +
    `累计成功 ${s.success}\n并发峰值 ${s.peak}\n失败次数 ${s.fail}\n运行时间 ${fmtT(s.elapsedS)}\n\n` + (s.lines || []).join('\n'))
}
</script>

<style scoped>
.st {
  --st-bg0: #0d1b31; --st-bg1: #0a1424; --st-panel: #10203a; --st-panel2: #16294a;
  --st-line: rgba(126, 166, 222, .16); --st-line2: rgba(126, 166, 222, .32);
  --st-text: #e9f1fc; --st-muted: #92a9ca; --st-cyan: #2dd4bf; --st-cyan2: #22d3ee;
  --st-orange: #fb923c; --st-blue: #38bdf8; --st-rose: #fb7185; --st-amber: #fbbf24; --st-green: #34d399;
  display: flex; flex-direction: column; gap: 10px; color: var(--st-text); font-size: 12px;
}
:root[data-theme='light'] .st {
  --st-bg0: #f5f8fd; --st-bg1: #edf2fa; --st-panel: #ffffff; --st-panel2: #f0f4fb;
  --st-line: rgba(28, 60, 110, .14); --st-line2: rgba(28, 60, 110, .3);
  --st-text: #17253d; --st-muted: #52658a; --st-cyan: #0d9488; --st-cyan2: #0891b2;
  --st-orange: #ea580c; --st-blue: #0284c7; --st-rose: #e11d48; --st-amber: #b45309; --st-green: #047857;
}
.st-ctrl { display: flex; flex-direction: column; gap: 8px; border: 1px solid var(--st-line); background: var(--st-panel); border-radius: 12px; padding: 12px 14px; }
.st-sec { font-size: 10px; font-weight: 600; letter-spacing: 1px; text-transform: uppercase; color: var(--st-muted); display: flex; align-items: center; justify-content: space-between; }
.st-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.st-lab { color: var(--st-muted); font-size: 11px; white-space: nowrap; }
.st-lab.gap { margin-left: 6px; }
.st-inp { height: 30px; border: 1px solid var(--st-line2); border-radius: 8px; background: var(--st-panel2); color: var(--st-text); padding: 0 9px; font-size: 12px; font-family: inherit; min-width: 0; }
.st-inp.grow { flex: 1; min-width: 170px; }
.st-inp.num { width: 86px; }
.st-inp.num.wide { width: 108px; }
.st-check { display: inline-flex; align-items: center; gap: 4px; font-size: 11px; color: var(--st-muted); white-space: nowrap; }
.st-actions { margin-left: auto; display: flex; gap: 6px; }
.st-btn { height: 28px; padding: 0 14px; border: 1px solid var(--st-line2); border-radius: 7px; background: transparent; color: var(--st-text); font-size: 12px; cursor: pointer; }
.st-btn:hover:not(:disabled) { background: var(--st-panel2); }
.st-btn.primary { background: linear-gradient(135deg, var(--st-cyan2), var(--st-cyan)); border-color: transparent; color: #05131f; font-weight: 700; }
.st-hint, .st-meta-row { margin: 0; font-size: 11px; color: var(--st-muted); line-height: 1.5; }
.st-err { margin: 0; font-size: 12px; color: var(--st-rose); }
.st-verdict { padding: 9px 13px; border-radius: 9px; font-size: 12px; font-weight: 600; border: 1px solid currentColor; }
.st-verdict.run { color: var(--st-cyan); }
.st-verdict.good { color: var(--st-green); }
.st-verdict.neutral { color: var(--st-muted); }
.st-stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(140px, 1fr)); gap: 8px; }
.st-stat { border-radius: 10px; padding: 10px 12px; display: flex; flex-direction: column; gap: 4px; border: 1px solid var(--st-line); background: var(--st-panel); }
.st-stat span { font-size: 11px; color: var(--st-muted); }
.st-stat b { font-size: 22px; font-family: var(--font-mono, 'JetBrains Mono Variable', monospace); }
.st-stat.green b { color: var(--st-green); }
.st-stat.teal b { color: var(--st-cyan); }
.st-stat.rose b { color: var(--st-rose); }
.st-stat.blue b { color: var(--st-blue); }
.st-panel { border: 1px solid var(--st-line); background: var(--st-panel); border-radius: 12px; padding: 10px 12px; display: flex; flex-direction: column; gap: 8px; }
.st-count, .st-legend { font-size: 10px; color: var(--st-muted); font-weight: 400; }
.st-legend i.lg { display: inline-block; width: 8px; height: 8px; border-radius: 2px; margin: 0 4px 0 10px; }
.lg.green { background: var(--st-green); }
.lg.rose { background: var(--st-rose); }
.st-chart { width: 100%; height: auto; display: block; }
.st-empty { color: var(--st-muted); font-size: 12px; text-align: center; padding: 26px 12px; }
.st-log { max-height: 300px; overflow: auto; margin: 0; font-family: var(--font-mono, 'JetBrains Mono Variable', monospace); font-size: 11px; line-height: 1.55; white-space: pre-wrap; word-break: break-all; color: var(--st-text); background: var(--st-panel2); border-radius: 8px; padding: 10px; }
@media (prefers-reduced-motion: reduce) { .st-btn { transition: none; } }
</style>
