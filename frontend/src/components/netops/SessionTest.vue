<template>
  <div class="st">
    <!-- 参数卡 -->
    <section class="st-ctrl">
      <div class="st-sec">测试配置</div>
      <div class="st-row">
        <span class="st-lab">测试服务器</span>
        <input v-model="target" class="st-inp grow" placeholder="网关或服务器，如 192.168.0.1:80" :disabled="loading" @keyup.enter="run" />
      </div>
      <div class="st-row">
        <span class="st-lab">最大连接</span>
        <input v-model.number="maxConn" type="number" min="1" class="st-inp num wide" :disabled="loading" />
        <span class="st-lab gap">步进</span>
        <input v-model.number="step" type="number" min="1" class="st-inp num" :disabled="loading" />
        <span class="st-lab gap">每档</span>
        <input v-model.number="stepSeconds" type="number" min="1" class="st-inp num" :disabled="loading" />
        <span class="st-unit">s</span>
      </div>
      <div class="st-row">
        <label class="st-check"><input v-model="randomPool" type="checkbox" :disabled="loading" />随机公网目标池</label>
        <label class="st-check"><input v-model="confirmLoad" type="checkbox" :disabled="loading" />已获授权（ConfirmLoad）</label>
        <span class="st-actions">
          <button type="button" class="st-btn" :disabled="!result" @click="exportReport">导出</button>
          <button v-if="loading" type="button" class="st-btn" @click="stop">停止</button>
          <button v-else type="button" class="st-btn primary" @click="run">开始测试</button>
        </span>
      </div>
      <p class="st-hint">最大并发 TCP 连接数压测。高并发可能耗尽本机临时端口/句柄并影响对端业务，建议分段提高（1000 → 5000 → 20000）；未勾选授权时脚本会拒绝执行。</p>
      <p v-if="error" class="st-err" role="alert"><span aria-hidden="true">⚠</span>{{ error }}</p>
    </section>

    <!-- 空态 / 加载态 -->
    <section v-if="!d && !loading" class="st-panel st-hero">
      <svg width="44" height="44" viewBox="0 0 48 48" fill="none" aria-hidden="true">
        <circle cx="10" cy="24" r="5" stroke="currentColor" stroke-width="2.5" />
        <circle cx="38" cy="10" r="4" stroke="currentColor" stroke-opacity=".6" stroke-width="2.5" />
        <circle cx="38" cy="38" r="4" stroke="currentColor" stroke-opacity=".6" stroke-width="2.5" />
        <path d="M15 22 L34 12 M15 26 L34 36" stroke="currentColor" stroke-opacity=".5" stroke-width="2" />
      </svg>
      <p class="t">设置参数后点击「开始测试」</p>
      <p class="s">阶梯加压至最大并发 TCP 连接数 · Top 远端/进程 · 需勾选授权</p>
    </section>
    <section v-else-if="loading && !d" class="st-panel st-hero">
      <span class="st-spinner" aria-hidden="true"></span>
      <p class="t">正在执行并发连接压测…</p>
      <p class="s">步进 {{ step }} · 每档 {{ stepSeconds }}s · 最高 {{ maxConn }} 连接 · 预计≤{{ estimate }}s · 已用时 {{ elapsed }}s</p>
    </section>

    <template v-if="d">
      <!-- 结论 -->
      <div class="st-verdict" :class="d.refused ? 'warn' : d.maxConn ? 'good' : 'neutral'" aria-live="polite">{{ d.verdict || '完成' }}</div>

      <!-- KPI 渐变卡 -->
      <section class="st-stats">
        <div class="st-stat green"><span>最大应用连接数</span><b>{{ d.maxConn || '—' }}</b></div>
        <div class="st-stat teal"><span>并发峰值</span><b>{{ d.peak || '—' }}</b></div>
        <div class="st-stat orange"><span>尝试次数</span><b>{{ d.attempts || '—' }}</b></div>
        <div class="st-stat rose"><span>失败次数</span><b>{{ d.fail }}</b></div>
        <div class="st-stat teal"><span>累计成功</span><b>{{ Math.max(0, (d.attempts || 0) - (d.fail || 0)) }}</b></div>
        <div class="st-stat orange"><span>运行时间</span><b>{{ elapsed ? elapsed + 's' : '—' }}</b></div>
      </section>
      <p class="st-meta-row">停止原因 {{ d.stopReason || '—' }} · 目标 {{ d.target || (randomPool ? '随机公网池' : '—') }}</p>

      <!-- 结果表 -->
      <div class="st-body">
        <section class="st-panel">
          <div class="st-sec">Top 远端<span class="st-count">{{ d.remotes.length }}</span></div>
          <svg v-if="remoteBars.length" class="st-bars" width="560" height="150" viewBox="0 0 560 150" role="img" aria-label="Top 远端 established 连接数柱状图">
            <g v-for="(f, i) in [0, 0.5, 1]" :key="'g' + i">
              <line class="st-split" :x1="BL" :x2="BR" :y1="BB - f * (BB - BT)" :y2="BB - f * (BB - BT)" />
              <text class="st-tick" :x="BL - 6" :y="BB - f * (BB - BT) + 3" text-anchor="end">{{ Math.round(remoteMax * f) }}</text>
            </g>
            <line class="st-axis" :x1="BL" :x2="BR" :y1="BB" :y2="BB" />
            <g v-for="b in remoteBars" :key="b.remote">
              <rect class="st-bar" :x="b.x" :y="b.y" :width="b.w" :height="b.h" rx="3">
                <title>{{ b.remote }} · established {{ b.established }}</title>
              </rect>
              <text class="st-bar-val" :x="b.cx" :y="b.y - 4" text-anchor="middle">{{ b.established }}</text>
              <text class="st-tick" :x="b.cx" :y="BB + 14" text-anchor="middle">{{ b.label }}</text>
            </g>
          </svg>
          <div class="st-tbl-wrap">
            <table class="st-tbl">
              <thead><tr><th>远端</th><th class="num">established</th></tr></thead>
              <tbody>
                <tr v-for="r in d.remotes.slice(0, 8)" :key="r.remote"><td class="mono">{{ r.remote }}</td><td class="mono num">{{ r.established }}</td></tr>
                <tr v-if="!d.remotes.length"><td colspan="2" class="st-none">暂无数据</td></tr>
              </tbody>
            </table>
          </div>
        </section>

        <section class="st-panel">
          <div class="st-sec">Top 进程<span class="st-count">{{ d.processes.length }}</span></div>
          <div class="st-tbl-wrap">
            <table class="st-tbl">
              <thead><tr><th>进程</th><th>PID</th><th class="num">established</th></tr></thead>
              <tbody>
                <tr v-for="p in d.processes.slice(0, 8)" :key="p.pid + p.name"><td>{{ p.name }}</td><td class="mono">{{ p.pid }}</td><td class="mono num">{{ p.established }}</td></tr>
                <tr v-if="!d.processes.length"><td colspan="3" class="st-none">暂无数据</td></tr>
              </tbody>
            </table>
          </div>
        </section>
      </div>

      <!-- 日志 + 口径说明 -->
      <div class="st-bottom">
        <section class="st-panel">
          <div class="st-sec">运行日志</div>
          <pre class="st-log">{{ result?.raw || '就绪，等待开始测试…' }}</pre>
        </section>
        <section class="st-panel">
          <div class="st-sec">口径说明</div>
          <ul class="st-notes">
            <li>max_app_connections 为「最后稳定达成的并发 TCP 连接数」，是应用层估计值，不等于 NAT 会话表/设备规格上限。</li>
            <li>随机公网池 = 本机 NAT/防火墙对大量不同公网目标的并发 TCP 连接容量（只建连不发数据）。</li>
            <li>失败阈值随超时/限速变化；需要精确规格请结合设备文档。</li>
          </ul>
        </section>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { NetopsPSStart, NetopsPSStatus, NetopsPSStop } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { parseSession } from './parse'
import { downloadText, stamp } from './export'

const target = ref('')
const maxConn = ref(20000)
const step = ref(10)
const stepSeconds = ref(2)
const randomPool = ref(false)
const confirmLoad = ref(false)
const loading = ref(false)
const elapsed = ref(0)
const estimate = computed(() => Math.max(1, Math.ceil((maxConn.value || 1) / Math.max(1, step.value)) * (stepSeconds.value || 1)))
let jobId = ''
let timer: ReturnType<typeof setInterval> | null = null
function stopTimer() { if (timer) { clearInterval(timer); timer = null } }
const error = ref('')
const result = ref<any>(null)
const d = computed(() => (result.value && !result.value.error ? parseSession(result.value) : null))

// Top 远端柱状图几何（显式 width/height，viewBox 等比缩放）
const BL = 36, BR = 548, BT = 16, BB = 118
const remoteMax = computed(() => Math.max(1, ...(d.value?.remotes || []).slice(0, 8).map((r: any) => r.established)))
const remoteBars = computed(() => {
  const list = (d.value?.remotes || []).slice(0, 8)
  const slot = (BR - BL) / Math.max(1, list.length)
  return list.map((r: any, i: number) => {
    const w = Math.min(40, slot * 0.6)
    const x = BL + i * slot + (slot - w) / 2
    const h = Math.max(2, Math.round((BB - BT) * r.established / remoteMax.value))
    return {
      remote: r.remote, established: r.established,
      label: r.remote.split(':')[0].split('.').slice(-1)[0],
      x, w, y: BB - h, h, cx: x + w / 2,
    }
  })
})

async function run() {
  loading.value = true
  error.value = ''
  result.value = null
  elapsed.value = 0
  stopTimer()
  let extra = `-MaxConnections ${maxConn.value} -Step ${step.value} -StepSeconds ${stepSeconds.value}`
  if (randomPool.value) extra += ' -RandomPool'
  if (confirmLoad.value) extra += ' -ConfirmLoad'
  try {
    jobId = await NetopsPSStart('session', target.value.trim(), extra)
    timer = setInterval(poll, 800)
    await poll()
  } catch (e: any) {
    error.value = e?.message || String(e)
    loading.value = false
    stopTimer()
  }
}

async function poll() {
  if (!jobId) return
  try {
    const st = await NetopsPSStatus(jobId)
    elapsed.value++
    if (!st.done) return
    stopTimer()
    result.value = st.result
    if (st.result?.error) error.value = st.result.error
    loading.value = false
  } catch (e: any) {
    error.value = e?.message || String(e)
    loading.value = false
    stopTimer()
  }
}

function stop() {
  if (jobId) NetopsPSStop(jobId).catch(() => {})
}

onUnmounted(() => { stopTimer(); if (jobId) NetopsPSStop(jobId).catch(() => {}) })

function exportReport() {
  if (!d.value) return
  downloadText(`会话测试-${stamp()}.txt`,
    `${d.value.verdict}\n最大应用连接数=${d.value.maxConn} 并发峰值=${d.value.peak} 尝试=${d.value.attempts} 失败=${d.value.fail} 停止原因=${d.value.stopReason}\n\n${result.value?.raw || ''}`)
}
</script>

<style scoped>
/* 深色海军蓝 + 青绿/橙；浅色主题经 :root[data-theme='light'] 覆盖同一组变量 */
.st {
  --st-bg0: #0d1b31;
  --st-bg1: #0a1424;
  --st-panel: #10203a;
  --st-panel2: #16294a;
  --st-inset: #0b1830;
  --st-line: rgba(126, 166, 222, 0.16);
  --st-line2: rgba(126, 166, 222, 0.32);
  --st-text: #e9f1fc;
  --st-muted: #92a9ca;
  --st-cyan: #2dd4bf;
  --st-cyan2: #22d3ee;
  --st-orange: #fb923c;
  --st-rose: #fb7185;
  --st-amber: #fbbf24;
  --st-green: #34d399;
  --st-on-accent: #05131f;

  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--st-line);
  border-radius: 12px;
  background: linear-gradient(180deg, var(--st-bg0), var(--st-bg1));
  color: var(--st-text);
  font-size: 12px;
  min-width: 0;
}
:root[data-theme='light'] .st {
  --st-bg0: #f5f8fd;
  --st-bg1: #edf2fa;
  --st-panel: #ffffff;
  --st-panel2: #f0f4fb;
  --st-inset: #f6f9fd;
  --st-line: rgba(28, 60, 110, 0.14);
  --st-line2: rgba(28, 60, 110, 0.3);
  --st-text: #17253d;
  --st-muted: #52658a;
  --st-cyan: #0d9488;
  --st-cyan2: #0891b2;
  --st-orange: #ea580c;
  --st-rose: #e11d48;
  --st-amber: #b45309;
  --st-green: #047857;
  --st-on-accent: #ffffff;
}

.st :is(button, input, select):focus-visible {
  outline: 2px solid var(--st-cyan2);
  outline-offset: 2px;
}

/* ── 参数卡 ── */
.st-ctrl {
  border: 1px solid var(--st-line);
  background: var(--st-panel);
  border-radius: 10px;
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.st-row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.st-lab { font-size: 12px; color: var(--st-muted); min-width: 64px; white-space: nowrap; }
.st-lab.gap { margin-left: 12px; min-width: auto; }
.st-inp {
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--st-line2);
  border-radius: 7px;
  background: var(--st-panel2);
  color: var(--st-text);
  font-size: 12px;
  font-family: inherit;
  outline: none;
  min-width: 0;
}
.st-inp:focus { border-color: var(--st-cyan2); }
.st-inp:disabled { opacity: .5; cursor: not-allowed; }
.st-inp.grow { flex: 1; min-width: 200px; }
.st-inp.num { width: 88px; }
.st-inp.num.wide { width: 110px; }
.st-unit { font-size: 11px; color: var(--st-muted); }
.st-check { display: inline-flex; align-items: center; gap: 5px; font-size: 12px; color: var(--st-text); cursor: pointer; user-select: none; margin-right: 10px; }
.st-check input { accent-color: var(--st-cyan); cursor: pointer; }
.st-check:has(input:disabled) { opacity: .5; cursor: not-allowed; }
.st-actions { display: inline-flex; gap: 6px; margin-left: auto; }
.st-btn {
  height: 28px;
  padding: 0 14px;
  border: 1px solid var(--st-line2);
  border-radius: 7px;
  background: transparent;
  color: var(--st-text);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  transition: background-color .15s ease, border-color .15s ease, box-shadow .15s ease;
}
.st-btn:hover:not(:disabled) { background: var(--st-panel2); }
.st-btn:disabled { opacity: .45; cursor: not-allowed; }
.st-btn.primary {
  background: linear-gradient(135deg, var(--st-cyan2), var(--st-cyan));
  border-color: transparent;
  color: var(--st-on-accent);
  font-weight: 700;
}
.st-btn.primary:hover:not(:disabled) { box-shadow: 0 0 14px color-mix(in srgb, var(--st-cyan2) 45%, transparent); }
.st-hint { margin: 0; font-size: 11px; color: var(--st-muted); line-height: 1.5; }
.st-err {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin: 0;
  padding: 7px 10px;
  border-radius: 8px;
  font-size: 12px;
  color: var(--st-rose);
  background: color-mix(in srgb, var(--st-rose) 10%, transparent);
  border: 1px solid color-mix(in srgb, var(--st-rose) 35%, transparent);
}

/* ── 面板通用 ── */
.st-panel {
  display: flex;
  flex-direction: column;
  min-width: 0;
  border: 1px solid var(--st-line);
  background: var(--st-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.st-sec {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 8px;
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 1px;
  text-transform: uppercase;
  color: var(--st-muted);
}
.st-count {
  margin-left: auto;
  padding: 1px 7px;
  border-radius: 999px;
  font-family: var(--font-mono, monospace);
  font-size: 10px;
  color: var(--st-cyan2);
  background: color-mix(in srgb, var(--st-cyan2) 12%, transparent);
}

/* ── 空态 / 加载态 ── */
.st-hero { align-items: center; justify-content: center; gap: 8px; padding: 36px 16px; text-align: center; }
.st-hero svg { color: var(--st-cyan2); opacity: .9; }
.st-hero p { margin: 0; }
.st-hero .t { font-size: 13px; font-weight: 600; color: var(--st-text); }
.st-hero .s { font-size: 11px; color: var(--st-muted); }
.st-spinner {
  width: 18px;
  height: 18px;
  border-radius: 50%;
  border: 2px solid var(--st-line2);
  border-top-color: var(--st-cyan2);
  animation: st-spin .8s linear infinite;
}
@keyframes st-spin { to { transform: rotate(360deg); } }

/* ── 结论 ── */
.st-verdict {
  padding: 7px 12px;
  border-radius: 8px;
  border: 1px solid var(--st-line);
  border-left: 3px solid var(--st-muted);
  background: var(--st-panel);
  font-size: 12px;
  font-weight: 600;
  color: var(--st-muted);
}
.st-verdict.good { border-left-color: var(--st-green); color: var(--st-green); }
.st-verdict.warn { border-left-color: var(--st-amber); color: var(--st-amber); }

/* ── KPI 渐变卡 ── */
.st-stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(140px, 1fr)); gap: 8px; }
.st-stat {
  border-radius: 10px;
  padding: 12px;
  color: #fff;
  display: flex;
  flex-direction: column;
  gap: 2px;
  align-items: center;
  text-align: center;
  min-width: 0;
}
.st-stat span { font-size: 11px; opacity: .9; }
.st-stat b { font-size: 26px; font-family: var(--font-mono, monospace); line-height: 1.2; overflow: hidden; text-overflow: ellipsis; max-width: 100%; }
.st-stat.green { background: linear-gradient(135deg, #16a34a, #15803d); }
.st-stat.teal { background: linear-gradient(135deg, #0d9488, #0f766e); }
.st-stat.orange { background: linear-gradient(135deg, #ea580c, #c2410c); }
.st-stat.rose { background: linear-gradient(135deg, #e11d48, #be123c); }
.st-meta-row { margin: 0; font-size: 11px; color: var(--st-muted); }

/* ── 结果表 + 柱状图 ── */
.st-body { display: grid; grid-template-columns: 1.2fr 1fr; gap: 10px; align-items: stretch; }
.st-bars { display: block; width: 100%; height: auto; margin-bottom: 8px; }
.st-axis { stroke: var(--st-line2); stroke-width: 1; }
.st-split { stroke: var(--st-line); stroke-dasharray: 3 3; }
.st-tick { fill: var(--st-muted); font-size: 9px; font-family: var(--font-mono, monospace); }
.st-bar { fill: var(--st-cyan); fill-opacity: .75; }
.st-bar-val { fill: var(--st-muted); font-size: 9px; font-family: var(--font-mono, monospace); }
.st-tbl-wrap { overflow-x: auto; }
.st-tbl { border-collapse: collapse; width: 100%; font-size: 12px; }
.st-tbl th, .st-tbl td { padding: 5px 10px; border-bottom: 1px solid var(--st-line); text-align: left; vertical-align: top; }
.st-tbl th { font-size: 10px; letter-spacing: .5px; text-transform: uppercase; color: var(--st-muted); font-weight: 600; }
.st-tbl td.num, .st-tbl th.num { text-align: right; }
.st-tbl .mono { font-family: var(--font-mono, monospace); }
.st-tbl tbody tr:hover { background: color-mix(in srgb, var(--st-cyan2) 6%, transparent); }
.st-none { color: var(--st-muted); text-align: center; padding: 14px 10px; }

/* ── 日志 + 口径说明 ── */
.st-bottom { display: grid; grid-template-columns: 1.2fr 1fr; gap: 10px; align-items: stretch; }
.st-log {
  flex: 1;
  margin: 0;
  padding: 8px;
  border: 1px solid var(--st-line);
  border-radius: 8px;
  background: var(--st-inset);
  font-family: var(--font-mono, monospace);
  font-size: 10.5px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-all;
  min-height: 140px;
  max-height: 260px;
  overflow-y: auto;
  color: var(--st-text);
  user-select: text;
  -webkit-user-select: text;
}
.st-notes { margin: 0; padding-left: 18px; font-size: 11.5px; line-height: 1.6; color: var(--st-muted); }
.st-notes li { margin-bottom: 6px; }
.st-notes li::marker { color: var(--st-cyan); }

/* ── 响应式 ── */
@media (max-width: 980px) {
  .st-body, .st-bottom { grid-template-columns: 1fr; }
  .st-stats { grid-template-columns: repeat(2, 1fr); }
  .st-actions { margin-left: 0; }
}
@media (max-width: 700px) {
  .st-lab { min-width: 100%; }
  .st-lab.gap { margin-left: 0; }
  .st-inp.grow { min-width: 100%; }
  .st-stat b { font-size: 22px; }
}

@media (prefers-reduced-motion: reduce) {
  .st *, .st *::before, .st *::after {
    animation-duration: .01ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: .01ms !important;
  }
}
</style>