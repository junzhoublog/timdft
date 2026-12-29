<template>
  <div class="ld">
    <!-- 工具条 -->
    <div class="ld-bar">
      <span class="ld-pill" :class="statePill.tone">{{ statePill.text }}</span>
      <span v-if="d" class="ld-pill cyan">评分 {{ d.total }}/{{ d.max }}</span>
      <span class="ld-acts">
        <button type="button" class="ld-ghost" @click="iface = ''; duration = 6">清空</button>
        <button type="button" class="ld-ghost" :disabled="!result" @click="exportReport">导出</button>
        <button type="button" class="ld-run" :disabled="loading" @click="run">{{ loading ? '检测中…' : '开始环路检测' }}</button>
      </span>
    </div>

    <!-- 参数卡 -->
    <div class="ld-panel ld-ctrl">
      <div class="ld-iface">
        <label class="ld-field">检测网卡
          <select v-model="iface" class="ld-inp" :disabled="loading">
            <option value="">全部物理网卡</option>
            <option v-for="n in ifaces" :key="n.name" :value="n.name">{{ n.label }}</option>
          </select>
        </label>
        <button type="button" class="ld-ghost ld-refresh" :disabled="loading" @click="refresh">刷新</button>
      </div>
      <label class="ld-field sm">时长(s)
        <input v-model.number="duration" type="number" min="2" max="120" class="ld-inp" :disabled="loading" />
      </label>
      <div class="ld-msg">
        <p v-if="error" class="ld-err">{{ error }}</p>
        <p v-else-if="loading" class="ld-ok">正在采样本机可见流量…</p>
        <p v-else class="ld-hint">已识别 {{ ifaces.length }} 张物理网卡。仅列已连接且有 IPv4 的有线/Wi-Fi，VPN/虚拟网卡不参与判定。阈值：~1000pps 注意 / ~5000pps 环路 / ~10000pps 强风暴。</p>
      </div>
    </div>

    <div v-if="loading && !d" class="ld-loading"><i></i>检测中，正在统计非单播速率、广播组播与重复帧…</div>

    <template v-if="d">
      <div class="ld-verdict" :class="d.bad ? 'bad' : d.warn ? 'warn' : 'good'">{{ d.verdict || '检测完成' }}</div>

      <!-- 评分 + KPI -->
      <section class="ld-panel ld-score">
        <div class="ld-gauge">
          <svg width="150" height="150" viewBox="0 0 120 120" role="img" :aria-label="`环路评分 ${d.total} / ${d.max}`">
            <circle cx="60" cy="60" r="52" fill="none" stroke="var(--line)" stroke-width="10" />
            <circle cx="60" cy="60" r="52" fill="none" :stroke="scoreColor" stroke-width="10" stroke-linecap="round"
              :stroke-dasharray="`${ringDash} ${CIRC}`" transform="rotate(-90 60 60)" />
            <text x="60" y="57" text-anchor="middle" font-size="26" font-weight="800" fill="var(--text)">{{ d.total }}</text>
            <text x="60" y="76" text-anchor="middle" font-size="10" fill="var(--muted)">/ {{ d.max }} 分</text>
          </svg>
          <div class="ld-gauge-label" :style="{ color: scoreColor }">风险 {{ d.risk }}</div>
        </div>
        <div class="ld-kpis">
          <div class="ld-kpi"><span>状态</span><b :class="d.bad ? 'bad' : d.warn ? 'warn' : 'ok'">{{ d.bad ? '异常' : d.warn ? '注意' : '正常' }}</b></div>
          <div class="ld-kpi"><span>风险</span><b :class="d.risk === '高' ? 'bad' : d.risk === '中' ? 'warn' : 'ok'">{{ d.risk }}</b></div>
          <div class="ld-kpi"><span>非单播 pps</span><b>{{ maxPps }}</b></div>
          <div class="ld-kpi"><span>广播组播 pps</span><b>{{ num(kv['bcast_mcast_pps']) }}</b></div>
          <div class="ld-kpi"><span>重复帧</span><b>{{ num(kv['max_same_frame']) }}</b></div>
          <div class="ld-kpi"><span>检测网卡</span><b class="small">{{ d.iface || '自动' }}</b></div>
        </div>
      </section>

      <!-- 分项结果 -->
      <section class="ld-panel">
        <div class="ld-sec">分项结果</div>
        <div class="ld-scroll">
          <table class="ld-tbl">
            <thead><tr><th>项目</th><th>得分</th><th>满分</th><th>状态</th><th>详情</th></tr></thead>
            <tbody>
              <tr v-for="it in d.items" :key="it.name">
                <td>{{ it.name }}</td>
                <td class="mono">{{ it.score }}</td>
                <td class="mono muted">{{ it.max }}</td>
                <td><span class="ld-badge" :class="it.state === '正常' ? 'ok' : it.state === '异常' ? 'bad' : 'warn'">{{ it.state }}</span></td>
                <td class="muted">{{ it.detail }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <!-- 流量 + Top Talkers -->
      <div class="ld-grid">
        <section class="ld-panel">
          <div class="ld-sec">以太网流量检测结果</div>
          <table class="ld-tbl">
            <thead><tr><th>网卡</th><th>非单播 pps</th><th>占比 %</th></tr></thead>
            <tbody>
              <tr v-for="a in d.adapters" :key="a.name">
                <td>{{ a.name }}</td>
                <td class="mono">{{ a.pps }}</td>
                <td>
                  <span class="ld-minibar"><i :style="{ width: Math.min(100, a.pct) + '%' }"></i></span>
                  <span class="mono">{{ a.pct }}</span>
                </td>
              </tr>
              <tr v-if="!d.adapters.length"><td colspan="3" class="muted">无网卡统计（可能未取到计数器）</td></tr>
            </tbody>
          </table>
        </section>
        <section class="ld-panel">
          <div class="ld-sec">Top Talkers（抓包）</div>
          <table class="ld-tbl">
            <thead><tr><th>MAC</th><th>帧数</th></tr></thead>
            <tbody>
              <tr v-for="t in d.talkers.slice(0, 10)" :key="t.mac"><td class="mono">{{ t.mac }}</td><td class="mono">{{ t.frames }}</td></tr>
              <tr v-if="!d.talkers.length"><td colspan="2" class="muted">无抓包数据（需 Npcap）</td></tr>
            </tbody>
          </table>
        </section>
      </div>

      <!-- 建议 -->
      <section class="ld-panel">
        <div class="ld-sec">建议</div>
        <ul class="ld-sugs">
          <li>{{ d.suggestion }}</li>
          <li>收广播+组播 ≥256KiB 注意 / ≥1MiB 环路；发送组播与单播下载不参与判定。</li>
          <li>本检测为本机可见流量的启发式，未见异常不代表网络无环路。</li>
        </ul>
      </section>
    </template>

    <div v-else-if="!loading && !error" class="ld-idle">
      <section class="ld-panel">
        <div class="ld-sec">综合评估</div>
        <div class="ld-empty">开始检测后显示评分</div>
      </section>
      <section class="ld-panel">
        <div class="ld-sec">分项结果</div>
        <div class="ld-empty">开始检测后显示以太网流量检测结果与分项得分</div>
      </section>
    </div>

    <section class="ld-panel">
      <div class="ld-sec">检测报告</div>
      <p class="ld-hint">检测方法：</p>
      <ol class="ld-sugs">
        <li>GetIfTable2 采集「接收非单播」速率（pps）。</li>
        <li>阈值：~1000pps 注意 / ~5000pps 环路 / ~10000pps 强风暴。</li>
        <li>字节：收广播+组播 ≥256KiB 注意 / ≥1MiB 环路。</li>
        <li>发送组播与单播下载不参与判定。</li>
      </ol>
      <pre class="ld-log">{{ result?.raw || '就绪，等待开始…' }}</pre>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { NetopsPSStart, NetopsPSStatus, NetopsPSStop, NetopsLocalSettings } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { parseLoop, num } from './parse'
import { downloadText, stamp } from './export'

const iface = ref('')
const duration = ref(6)
const loading = ref(false)
const error = ref('')
const result = ref<any>(null)
const d = computed(() => (result.value && !result.value.error ? parseLoop(result.value) : null))
const kv = computed(() => result.value?.kv || {})

const CIRC = 2 * Math.PI * 52
const ringDash = computed(() => (d.value ? (d.value.total / d.value.max) * CIRC : 0))
const scoreColor = computed(() => {
  const pct = d.value ? (d.value.total / d.value.max) * 100 : 0
  return pct >= 90 ? 'var(--green)' : pct >= 70 ? 'var(--teal)' : pct >= 50 ? 'var(--amber)' : 'var(--rose)'
})
const maxPps = computed(() => (d.value?.adapters.length ? Math.max(...d.value.adapters.map(a => a.pps)) : 0))
const statePill = computed(() => {
  if (loading.value) return { text: '检测中', tone: 'run' }
  if (d.value?.bad) return { text: '异常', tone: 'bad' }
  if (d.value?.warn) return { text: '注意', tone: 'warn' }
  if (d.value) return { text: '正常', tone: 'ok' }
  return { text: '待检测', tone: '' }
})

// 物理网卡下拉：仅已连接且有 IPv4 的有线/Wi-Fi，VPN/虚拟网卡不参与（对应 list_loop_interfaces）
const ifaces = ref<{ name: string; label: string }[]>([])
const parseJson = (s: string) => { try { const v = JSON.parse(s); return Array.isArray(v) ? v : v ? [v] : [] } catch { return [] } }
const VIRTUAL_RE = /(vpn|tap|tun|virtual|vmware|virtualbox|hyper-v|loopback|zerotier|tailscale|wireguard|ppp|bluetooth|蓝牙|虚拟)/i
const WIRELESS_RE = /(wi-?fi|wlan|wireless|无线)/i
async function refresh() {
  try {
    const s = await NetopsLocalSettings()
    const ad = parseJson(s.adapters)
    const ip = parseJson(s.ip)
    const rows = ad.map((a: any) => {
      const r = ip.find((x: any) => x.InterfaceAlias === a.Name)
      const desc = String(a.InterfaceDescription || '')
      const name = String(a.Name || '')
      return { name, ip: r?.IPAddress || '', up: a.Status === 'Up', virt: VIRTUAL_RE.test(desc) || VIRTUAL_RE.test(name), wifi: WIRELESS_RE.test(desc) || WIRELESS_RE.test(name) }
    }).filter((a: any) => a.name && !a.virt && a.up && a.ip)
    ifaces.value = rows.map((a: any) => ({ name: a.name, label: `${a.wifi ? '[无线]' : '[有线]'} ${a.name} (${a.ip})` }))
    if (iface.value && !ifaces.value.some(a => a.name === iface.value)) iface.value = ''
  } catch { /* 网卡快照失败时保留「全部物理网卡」自动模式 */ }
}

// 异步检测作业（对应 start_loop_detection），轮询而非阻塞等待
const jobId = ref('')
let pollTimer: ReturnType<typeof setInterval> | null = null
async function poll() {
  if (!jobId.value) return
  try {
    const st = await NetopsPSStatus(jobId.value)
    if (!st.done) return
    if (pollTimer) { clearInterval(pollTimer); pollTimer = null }
    result.value = st.result
    if (st.result?.error) error.value = st.result.error
    loading.value = false
  } catch (e: any) {
    error.value = e?.message || String(e)
    if (pollTimer) { clearInterval(pollTimer); pollTimer = null }
    loading.value = false
  }
}
async function run() {
  if (loading.value) return
  loading.value = true
  error.value = ''
  result.value = null
  try {
    const name = iface.value.trim().replace(/"/g, '')
    const seconds = Math.max(2, Math.min(120, duration.value || 6))
    const extra = `-Duration ${seconds}` + (name ? ` -Iface "${name}"` : '')
    jobId.value = await NetopsPSStart('loop', '', extra)
    pollTimer = setInterval(poll, 1000)
    await poll()
  } catch (e: any) {
    error.value = e?.message || String(e)
    loading.value = false
  }
}
onMounted(refresh)
onUnmounted(() => {
  if (pollTimer) clearInterval(pollTimer)
  if (jobId.value) NetopsPSStop(jobId.value).catch(() => {})
})

function exportReport() {
  if (!d.value) return
  const head = `单独环路检测 · 评分 ${d.value.total}/${d.value.max} · 风险 ${d.value.risk}\n${d.value.verdict}\n\n`
  const items = d.value.items.map(i => `${i.name}: ${i.score}/${i.max} ${i.state} — ${i.detail}`).join('\n')
  downloadText(`环路检测-${stamp()}.txt`, head + items + '\n\n建议：' + d.value.suggestion + '\n\n' + (result.value?.raw || ''))
}
</script>

<style scoped>
.ld {
  --panel: #111827; --panel2: #162033; --line: rgba(94, 234, 212, .14); --line-soft: rgba(148, 163, 184, .12);
  --text: #e8eef9; --muted: #8b9bb4; --teal: #2dd4bf; --teal-dim: rgba(45, 212, 191, .15);
  --blue: #38bdf8; --amber: #fbbf24; --orange: #fb923c; --rose: #fb7185; --green: #34d399;
  --shadow: 0 12px 40px rgba(0, 0, 0, .45);
  --mono: 'JetBrains Mono Variable', 'Cascadia Mono', Consolas, monospace;
  display: flex; flex-direction: column; gap: 10px; color: var(--text); font-size: 13px;
}
:root[data-theme='light'] .ld {
  --panel: #ffffff; --panel2: #f8fafc; --line: rgba(15, 23, 42, .1); --line-soft: rgba(15, 23, 42, .06);
  --text: #0f172a; --muted: #64748b; --teal: #0d9488; --teal-dim: rgba(13, 148, 136, .12);
  --blue: #0284c7; --amber: #d97706; --orange: #ea580c; --rose: #e11d48; --green: #059669;
  --shadow: 0 8px 24px rgba(15, 23, 42, .08);
}
.mono { font-family: var(--mono); }
.muted { color: var(--muted); }
.ld-bar { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; }
.ld-acts { margin-left: auto; display: flex; flex-wrap: wrap; gap: 6px; }
.ld-pill { font-size: 11px; padding: 2px 9px; border-radius: 99px; border: 1px solid var(--line-soft); background: var(--panel); color: var(--muted); }
.ld-pill.ok { color: var(--green); font-weight: 700; border-color: color-mix(in srgb, var(--green) 40%, transparent); }
.ld-pill.warn { color: var(--amber); font-weight: 700; border-color: color-mix(in srgb, var(--amber) 40%, transparent); }
.ld-pill.bad { color: var(--rose); font-weight: 700; border-color: color-mix(in srgb, var(--rose) 40%, transparent); }
.ld-pill.run { color: var(--teal); border-color: color-mix(in srgb, var(--teal) 40%, transparent); }
.ld-pill.cyan { color: var(--teal); }
.ld-run, .ld-ghost { font-family: inherit; cursor: pointer; border-radius: 9px; transition: background .15s, border-color .15s, box-shadow .15s, transform .15s; }
.ld-run { border: 0; padding: 8px 16px; font-size: 13px; font-weight: 700; color: #041016; background: linear-gradient(135deg, #2dd4bf, #38bdf8); box-shadow: 0 8px 24px rgba(45, 212, 191, .28); }
.ld-run:hover:not(:disabled) { transform: translateY(-1px); filter: brightness(1.05); }
.ld-run:disabled { opacity: .55; cursor: not-allowed; }
.ld-ghost { border: 1px solid var(--line); padding: 7px 14px; font-size: 13px; color: var(--text); background: color-mix(in srgb, var(--text) 3%, transparent); }
.ld-ghost:hover:not(:disabled) { background: var(--teal-dim); border-color: color-mix(in srgb, var(--teal) 45%, transparent); }
.ld-ghost:disabled { opacity: .45; cursor: not-allowed; }
.ld-panel { background: linear-gradient(180deg, var(--teal-dim), transparent 42%), var(--panel); border: 1px solid var(--line-soft); border-radius: 12px; padding: 12px 14px; box-shadow: var(--shadow); }
.ld-ctrl { display: grid; grid-template-columns: minmax(200px, 1.4fr) 110px 1fr; gap: 10px; align-items: end; }
.ld-iface { display: flex; gap: 6px; align-items: flex-end; min-width: 0; }
.ld-iface .ld-field { flex: 1; }
.ld-refresh { height: 32px; padding: 0 10px; }
.ld-idle { display: flex; flex-direction: column; gap: 10px; }
.ld-field { display: flex; flex-direction: column; gap: 4px; font-size: 11px; color: var(--muted); }
.ld-inp { height: 32px; border: 1px solid var(--line); border-radius: 8px; background: var(--panel2); color: var(--text); padding: 0 9px; font-size: 12px; font-family: inherit; min-width: 0; }
.ld-inp:focus { outline: none; border-color: color-mix(in srgb, var(--teal) 60%, transparent); }
.ld-msg { min-width: 0; padding-bottom: 3px; }
.ld-hint, .ld-ok, .ld-err { margin: 0; font-size: 12px; line-height: 1.5; }
.ld-hint { color: var(--muted); }
.ld-ok { color: var(--green); }
.ld-err { color: var(--rose); }
.ld-sec { font-size: 10px; letter-spacing: 1px; text-transform: uppercase; color: var(--muted); font-weight: 700; margin-bottom: 8px; }
.ld-verdict { padding: 9px 13px; border-radius: 9px; font-size: 12px; font-weight: 600; border: 1px solid currentColor; }
.ld-verdict.good { color: var(--green); background: color-mix(in srgb, var(--green) 8%, transparent); }
.ld-verdict.bad { color: var(--rose); background: color-mix(in srgb, var(--rose) 8%, transparent); }
.ld-verdict.warn { color: var(--amber); background: color-mix(in srgb, var(--amber) 8%, transparent); }
.ld-loading { display: flex; align-items: center; gap: 8px; font-size: 12px; color: var(--muted); padding: 6px 2px; }
.ld-loading i { width: 7px; height: 7px; border-radius: 50%; background: var(--amber); animation: ld-ping 1.4s ease-out infinite; }
.ld-score { display: flex; align-items: center; gap: 20px; flex-wrap: wrap; }
.ld-gauge { flex: 0 0 auto; text-align: center; }
.ld-gauge-label { margin-top: -6px; font-size: 13px; font-weight: 700; }
.ld-kpis { flex: 1; min-width: 240px; display: grid; grid-template-columns: repeat(auto-fit, minmax(110px, 1fr)); gap: 10px; }
.ld-kpi { background: var(--panel2); border: 1px solid var(--line-soft); border-radius: 10px; padding: 9px 12px; display: flex; flex-direction: column; gap: 4px; }
.ld-kpi span { font-size: 11px; color: var(--muted); }
.ld-kpi b { font-size: 18px; font-family: var(--mono); }
.ld-kpi b.small { font-size: 13px; }
.ld-kpi b.ok { color: var(--green); }
.ld-kpi b.warn { color: var(--amber); }
.ld-kpi b.bad { color: var(--rose); }
.ld-scroll { max-height: 320px; overflow: auto; }
.ld-tbl { width: 100%; border-collapse: collapse; font-size: 12px; }
.ld-tbl th, .ld-tbl td { padding: 6px 10px; border-bottom: 1px solid var(--line-soft); text-align: left; vertical-align: middle; }
.ld-tbl th { position: sticky; top: 0; background: var(--panel2); color: var(--muted); font-weight: 600; font-size: 11px; z-index: 1; }
.ld-tbl tbody tr:hover { background: color-mix(in srgb, var(--text) 3%, transparent); }
.ld-badge { display: inline-flex; padding: 1px 8px; border-radius: 99px; font-size: 10px; border: 1px solid transparent; }
.ld-badge.ok { color: var(--green); border-color: color-mix(in srgb, var(--green) 35%, transparent); background: color-mix(in srgb, var(--green) 12%, transparent); }
.ld-badge.warn { color: var(--amber); border-color: color-mix(in srgb, var(--amber) 35%, transparent); background: color-mix(in srgb, var(--amber) 12%, transparent); }
.ld-badge.bad { color: var(--rose); border-color: color-mix(in srgb, var(--rose) 35%, transparent); background: color-mix(in srgb, var(--rose) 12%, transparent); }
.ld-minibar { display: inline-block; width: 60px; height: 6px; border-radius: 99px; background: var(--panel2); overflow: hidden; vertical-align: middle; margin-right: 6px; }
.ld-minibar i { display: block; height: 100%; background: linear-gradient(90deg, var(--teal), var(--blue)); }
.ld-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(280px, 1fr)); gap: 10px; }
.ld-sugs { margin: 0; padding-left: 18px; font-size: 12px; color: var(--text); opacity: .9; }
.ld-sugs li { margin-bottom: 5px; line-height: 1.5; }
.ld-empty { padding: 18px; text-align: center; color: var(--muted); font-size: 12px; }
.ld-empty.big { padding: 32px 18px; border: 1px dashed var(--line-soft); border-radius: 12px; }
.ld-log { max-height: 240px; overflow: auto; font-size: 11px; font-family: var(--mono); color: var(--text); opacity: .9; white-space: pre-wrap; word-break: break-all; background: var(--panel2); border-radius: 8px; padding: 10px; margin: 8px 0 0; }
.ld-raw { border: 1px solid var(--line-soft); border-radius: 12px; background: var(--panel); padding: 10px 14px; }
.ld-raw summary { cursor: pointer; font-size: 10px; letter-spacing: 1px; text-transform: uppercase; color: var(--muted); font-weight: 700; }
.ld-run:focus-visible, .ld-ghost:focus-visible, .ld-inp:focus-visible, .ld-raw summary:focus-visible { outline: 2px solid var(--teal); outline-offset: 2px; }
@keyframes ld-ping { 0% { box-shadow: 0 0 0 0 color-mix(in srgb, var(--amber) 55%, transparent); } 100% { box-shadow: 0 0 0 8px transparent; } }
@media (max-width: 1100px) {
  .ld-ctrl { grid-template-columns: 1fr 110px; }
  .ld-msg { grid-column: 1 / -1; }
}
@media (max-width: 720px) {
  .ld-score { justify-content: center; }
}
@media (prefers-reduced-motion: reduce) {
  .ld *, .ld *::before, .ld *::after { animation: none !important; transition: none !important; }
}
</style>