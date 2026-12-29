<template>
  <div class="wa">
    <!-- 参数卡 -->
    <section class="wa-ctrl">
      <div class="wa-row">
        <label>接口<input v-model="iface" class="wa-inp iface" list="wa-iface-list" placeholder="全部接口" :disabled="loading" @keyup.enter="run" />
        <datalist id="wa-iface-list"><option v-for="n in wifiIfaces" :key="n" :value="n" /></datalist></label>
        <span class="wa-actions">
          <button type="button" class="wa-btn" :disabled="loading" @click="run">刷新</button>
          <button type="button" class="wa-btn" :disabled="!result" @click="exportReport">导出</button>
          <button type="button" class="wa-btn primary" :disabled="loading" @click="run">{{ loading ? '扫描中…' : '开始扫描' }}</button>
        </span>
      </div>
      <div class="wa-bandrow">
        <span class="wa-bandlab">显示频段</span>
        <button v-for="b in bands" :key="b.key" type="button" class="wa-band" :class="{ on: band === b.key }" :aria-pressed="band === b.key" @click="band = b.key">
          {{ b.label }} <em>{{ bandCounts[b.key] }}</em>
        </button>
        <span v-if="d" class="wa-cap" :class="{ ok: d.has5g }">{{ d.has5g ? '发现 5G 信号' : '未发现 5G AP' }}</span>
      </div>
      <p v-if="error" class="wa-err" role="alert"><span aria-hidden="true">⚠</span>{{ error }}</p>
      <template v-if="d">
        <div class="wa-rec">2.4G 推荐信道优先：<b v-for="c in d.rec24" :key="c">{{ c }}</b></div>
        <div v-if="d.has5g" class="wa-rec">5G 推荐信道优先：<b v-for="c in d.rec5" :key="c">{{ c }}</b><span class="wa-recnote">（非 DFS，按干扰从低到高）</span></div>
        <div v-else class="wa-rec muted">未发现 5G AP；可能是周边暂无 5G 信号或 Windows 扫描缓存较旧。</div>
        <div class="wa-current">
          当前连接：{{ d.current.ssid || '—' }} · BSSID {{ d.current.bssid || '—' }} · 信号 {{ d.current.signal || '—' }} · 信道 {{ d.current.channel || '—' }} · {{ d.current.band || '' }} {{ d.current.radio || '' }}
        </div>
      </template>
    </section>

    <!-- KPI -->
    <section class="wa-kpis">
      <div class="wa-kpi"><span>接入点</span><b>{{ d?.count ?? 0 }}</b><small>{{ bandCounts['2.4G'] }}×2.4G · {{ bandCounts['5G'] }}×5G</small></div>
      <div class="wa-kpi"><span>2.4G 推荐信道</span><b class="ok">{{ d ? d.rec24.join(', ') : '—' }}</b></div>
      <div class="wa-kpi"><span>5G 推荐信道</span><b class="ok">{{ d && d.has5g ? d.rec5.join(', ') : '—' }}</b><small v-if="d && !d.has5g">未发现 5G AP</small></div>
      <div class="wa-kpi"><span>最拥挤信道</span><b class="warn">{{ busiest ? busiest.ch : '—' }}</b><small v-if="busiest">{{ busiest.aps }} 个 AP 重叠</small></div>
    </section>

    <!-- 三图：信号强度 / 信道拥挤 / 信道×信号 -->
    <div class="wa-charts">
      <section class="wa-panel">
        <div class="wa-sec">信号强度 (Top 16)<span class="wa-sec-note">dBm 由 Windows 百分比估算</span></div>
        <svg v-if="signalBars.length" class="wa-chart" width="380" height="200" viewBox="0 0 380 200" role="img" aria-label="信号强度排行柱状图">
          <g v-for="f in [0, 0.25, 0.5, 0.75, 1]" :key="f">
            <line class="wa-grid" x1="36" x2="372" :y1="150 - 136 * f" :y2="150 - 136 * f" />
            <text class="wa-tick" x="30" :y="153 - 136 * f" text-anchor="end">{{ -100 + 80 * f }}</text>
          </g>
          <text class="wa-tick" x="36" y="10">dBm</text>
          <g v-for="(b, i) in signalBars" :key="i">
            <rect :x="b.x" :y="b.y" :width="b.w" :height="b.h" rx="2" :fill="b.color">
              <title>{{ b.tip }}</title>
            </rect>
            <text class="wa-xlab" :x="b.cx" :y="162" text-anchor="end" :transform="`rotate(-32 ${b.cx} 162)`">{{ b.label }}</text>
          </g>
        </svg>
        <div v-else class="wa-empty">{{ loading ? '扫描中…' : '暂无数据' }}</div>
      </section>

      <section class="wa-panel">
        <div class="wa-panelhead">
          <div class="wa-sec">信道拥挤 · {{ crowdBand }}</div>
          <div class="wa-tabs">
            <button type="button" :class="{ on: crowdBand === '2.4G' }" :aria-pressed="crowdBand === '2.4G'" @click="crowdBand = '2.4G'">2.4G</button>
            <button type="button" :class="{ on: crowdBand === '5G' }" :aria-pressed="crowdBand === '5G'" @click="crowdBand = '5G'">5G</button>
          </div>
        </div>
        <svg v-if="crowdBars.length" class="wa-chart" width="380" height="200" viewBox="0 0 380 200" role="img" :aria-label="`${crowdBand} 信道拥挤度柱状图`">
          <g v-for="f in [0, 0.5, 1]" :key="f">
            <line class="wa-grid" x1="36" x2="372" :y1="150 - 136 * f" :y2="150 - 136 * f" />
            <text class="wa-tick" x="30" :y="153 - 136 * f" text-anchor="end">{{ Math.round(crowdMax * f) }}</text>
          </g>
          <text class="wa-tick" x="36" y="10">AP</text>
          <g v-for="(b, i) in crowdBars" :key="i">
            <rect v-if="b.h" :x="b.x" :y="b.y" :width="b.w" :height="b.h" rx="2" :style="{ fill: b.color }">
              <title>{{ b.tip }}</title>
            </rect>
            <text v-if="b.aps" class="wa-val" :x="b.cx" :y="b.y - 4" text-anchor="middle">{{ b.aps }}</text>
            <text class="wa-tick" :x="b.cx" y="166" text-anchor="middle">{{ b.ch }}</text>
          </g>
        </svg>
        <div v-else class="wa-empty">{{ loading ? '扫描中…' : crowdBand === '5G' ? '未发现 5G AP' : '暂无数据' }}</div>
      </section>

      <section class="wa-panel">
        <div class="wa-sec">信道 × 信号<span class="wa-sec-note">点大小 = 信号强度</span></div>
        <svg v-if="scatterPts.length" class="wa-chart" width="380" height="200" viewBox="0 0 380 200" role="img" aria-label="信道与信号散点图">
          <g v-for="f in [0, 0.25, 0.5, 0.75, 1]" :key="f">
            <line class="wa-grid" x1="36" x2="372" :y1="150 - 136 * f" :y2="150 - 136 * f" />
            <text class="wa-tick" x="30" :y="153 - 136 * f" text-anchor="end">{{ -100 + 80 * f }}</text>
          </g>
          <text class="wa-tick" x="36" y="10">dBm</text>
          <text v-for="t in scatterTicks" :key="t" class="wa-tick" :x="sx(t)" y="166" text-anchor="middle">{{ t }}</text>
          <text class="wa-tick" x="372" y="180" text-anchor="end">信道</text>
          <circle v-for="(p, i) in scatterPts" :key="i" :cx="sx(p.ch)" :cy="sy(p.dbm)" :r="p.r" :style="{ fill: p.color }" fill-opacity=".8">
            <title>{{ p.tip }}</title>
          </circle>
        </svg>
        <div v-else class="wa-empty">{{ loading ? '扫描中…' : '暂无数据' }}</div>
      </section>
    </div>

    <!-- 接入点表 -->
    <section class="wa-panel">
      <div class="wa-sec">接入点列表<span class="wa-count">{{ shown.length }} / {{ d?.aps.length || 0 }}</span></div>
      <div class="wa-tblwrap">
        <table class="wa-tbl">
          <thead>
            <tr><th>SSID</th><th>信号</th><th>质量</th><th>信道</th><th>频段</th><th>协议</th><th>加密</th><th>BSSID</th></tr>
          </thead>
          <tbody>
            <tr v-for="a in shown" :key="a.bssid + a.ssid">
              <td class="wa-ssid">{{ a.ssid || '(隐藏)' }}</td>
              <td class="mono">{{ dbm(a.signal) }} dBm ({{ a.signal }}%)</td>
              <td><span class="wa-q" :style="{ color: qualityColor(a.signal) }">{{ quality(a.signal) }}</span></td>
              <td class="mono">{{ a.ch || '—' }}</td>
              <td>{{ bandOf(a) }}</td>
              <td>{{ a.radio || '—' }}</td>
              <td>{{ a.auth || '—' }}</td>
              <td class="mono dim">{{ a.bssid }}</td>
            </tr>
            <tr v-if="!shown.length">
              <td colspan="8" class="wa-tdempty">{{ loading ? '扫描中…' : d ? '当前频段没有接入点' : '点击「开始扫描」' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="d && d.ssidOnly.length" class="wa-warn">Windows 未返回 BSSID/信道明细（常见于系统「位置」权限关闭或 WLAN 扫描被限制），仅列出 SSID：{{ d.ssidOnly.join(' | ') }}</p>
    </section>

    <!-- 运行日志 -->
    <section class="wa-panel">
      <div class="wa-sec">运行日志</div>
      <pre class="wa-log">{{ result?.raw || '等待…' }}</pre>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { NetopsPSStart, NetopsPSStatus, NetopsPSStop, NetopsLocalSettings } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { parseWifi, type WifiAp } from './parse'
import { downloadText, stamp } from './export'

const iface = ref('')
const band = ref<'all' | '2.4G' | '5G'>('all')
const crowdBand = ref<'2.4G' | '5G'>('2.4G')
const loading = ref(false)
const error = ref('')
const result = ref<any>(null)
const d = computed(() => (result.value && !result.value.error ? parseWifi(result.value) : null))

const bands = [
  { key: 'all', label: '全部' },
  { key: '2.4G', label: '2.4G' },
  { key: '5G', label: '5G' },
] as const

const bandOf = (a: WifiAp) => (a.band === '2.4G' || a.band === '5G' ? a.band : a.ch > 0 && a.ch <= 14 ? '2.4G' : '5G')
const shown = computed(() => {
  const aps = d.value?.aps || []
  if (band.value === '2.4G') return aps.filter(a => bandOf(a) === '2.4G')
  if (band.value === '5G') return aps.filter(a => bandOf(a) === '5G')
  return aps
})
const bandCounts = computed<Record<string, number>>(() => {
  const aps = d.value?.aps || []
  return {
    all: aps.length,
    '2.4G': aps.filter(a => bandOf(a) === '2.4G').length,
    '5G': aps.filter(a => bandOf(a) === '5G').length,
  }
})
const busiest = computed(() => [...(d.value?.interference || [])].sort((a, b) => b.aps - a.aps)[0] || null)

// Windows 信号百分比 → dBm 估算（100% ≈ -50 dBm，0% ≈ -100 dBm）
const dbm = (pct: number) => Math.max(-100, Math.min(-20, Math.round(pct / 2 - 100)))
type Quality = '极佳' | '良好' | '一般' | '较差' | '很差'
const quality = (s: number): Quality => (s >= 80 ? '极佳' : s >= 60 ? '良好' : s >= 40 ? '一般' : s >= 20 ? '较差' : '很差')
const QUALITY_COLORS: Record<Quality, string> = { 极佳: '#059669', 良好: '#0d9488', 一般: '#d97706', 较差: '#ea580c', 很差: '#e11d48' }
const qualityColor = (s: number) => QUALITY_COLORS[quality(s)]

// 图表几何：viewBox 380×200，绘图区 x 36–372、y 14–150（dBm 域 -100…-20）
const L = 36
const R = 372
const B = 150
const PH = 136
const sy = (v: number) => B - ((v + 100) / 80) * PH

const signalBars = computed(() => {
  const list = shown.value.slice(0, 16)
  if (!list.length) return []
  const slot = (R - L) / list.length
  const barW = Math.min(16, slot * 0.62)
  return list.map((a, i) => {
    const v = dbm(a.signal)
    const h = Math.max(2, Math.round(((v + 100) / 80) * PH))
    const x = L + i * slot + (slot - barW) / 2
    const name = a.ssid || '(隐藏)'
    return {
      label: name.length > 6 ? name.slice(0, 6) : name,
      x, w: barW, y: B - h, h, cx: x + barW / 2,
      color: qualityColor(a.signal),
      tip: `${name} · ${v} dBm · 信号 ${a.signal}% · 信道 ${a.ch}`,
    }
  })
})

const crowdBars = computed(() => {
  const aps = d.value?.aps || []
  if (!aps.some(a => bandOf(a) === crowdBand.value)) return []
  const stats = d.value?.interference || []
  const chs = crowdBand.value === '2.4G'
    ? Array.from({ length: 13 }, (_, i) => i + 1)
    : [...new Set([...stats.filter(s => s.ch > 14).map(s => s.ch), ...(d.value?.rec5 || [])])].sort((a, b) => a - b)
  if (!chs.length) return []
  const vals = chs.map(c => stats.find(s => s.ch === c)?.aps || 0)
  const max = Math.max(1, ...vals)
  const rec = new Set((crowdBand.value === '2.4G' ? d.value?.rec24 : d.value?.rec5)?.slice(0, 1) || [])
  const slot = (R - L) / chs.length
  const barW = Math.min(18, slot * 0.6)
  return chs.map((c, i) => {
    const v = vals[i]
    const h = v > 0 ? Math.max(2, Math.round((v / max) * PH)) : 0
    const x = L + i * slot + (slot - barW) / 2
    return {
      ch: c, aps: v, x, w: barW, y: B - h, h, cx: x + barW / 2,
      color: rec.has(c) ? '#059669' : v > 0 && v >= max * 0.8 ? '#ea580c' : 'var(--wa-blue)',
      tip: `信道 ${c} · ${v} 个重叠 AP`,
    }
  })
})
const crowdMax = computed(() => Math.max(1, ...crowdBars.value.map(b => b.aps)))

const scatterX = computed(() => {
  const has5 = shown.value.some(a => bandOf(a) === '5G')
  return { min: band.value === '5G' ? 30 : 0, max: band.value === '2.4G' || !has5 ? 14 : 170 }
})
const sx = (ch: number) => L + ((ch - scatterX.value.min) / (scatterX.value.max - scatterX.value.min)) * (R - L)
const scatterTicks = computed(() =>
  (scatterX.value.max <= 14 ? [1, 6, 11, 14] : [36, 64, 100, 136, 165]).filter(t => t >= scatterX.value.min && t <= scatterX.value.max))
const scatterPts = computed(() =>
  shown.value.filter(a => a.ch > 0).map(a => {
    const v = dbm(a.signal)
    return {
      ch: a.ch, dbm: v, r: Math.max(3, a.signal / 12),
      color: bandOf(a) === '5G' ? 'var(--wa-purple)' : 'var(--wa-blue)',
      tip: `${a.ssid || '(隐藏)'} · 信道 ${a.ch} · ${v} dBm · 信号 ${a.signal}%`,
    }
  }))

// 无线接口候选（对应 list_wifi_interfaces）；异步扫描作业（对应 scan_wifi_networks）
const wifiIfaces = ref<string[]>([])
const WIRELESS_RE = /(wi-?fi|wlan|wireless|无线)/i
const parseJsonList = (s: string) => { try { const v = JSON.parse(s); return Array.isArray(v) ? v : v ? [v] : [] } catch { return [] } }
async function loadIfaces() {
  try {
    const s = await NetopsLocalSettings()
    wifiIfaces.value = parseJsonList(s.adapters)
      .filter((a: any) => WIRELESS_RE.test(String(a.InterfaceDescription || '')) || WIRELESS_RE.test(String(a.Name || '')))
      .map((a: any) => String(a.Name || '')).filter(Boolean)
  } catch { /* 无网卡快照时仍可手动输入 */ }
}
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
    else if (d.value && !d.value.aps.some(a => bandOf(a) === '2.4G') && d.value.has5g) crowdBand.value = '5G'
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
    const extra = name ? `-Iface "${name}"` : ''
    jobId.value = await NetopsPSStart('wifi', '', extra)
    pollTimer = setInterval(poll, 1000)
    await poll()
  } catch (e: any) {
    error.value = e?.message || String(e)
    loading.value = false
  }
}
onMounted(loadIfaces)
onUnmounted(() => {
  if (pollTimer) clearInterval(pollTimer)
  if (jobId.value) NetopsPSStop(jobId.value).catch(() => {})
})

function exportReport() {
  if (!d.value) return
  const rows = d.value.aps.map(a => `${a.ssid}\t${a.bssid}\t${a.signal}%\t${a.ch}\t${a.radio}\t${a.auth}`).join('\n')
  downloadText(`WiFi分析-${stamp()}.txt`,
    `接入点 ${d.value.count} · 2.4G 推荐 ${d.value.rec24.join(',')} · 5G 推荐 ${d.value.rec5.join(',')}\n\nSSID\tBSSID\t信号\t信道\t协议\t加密\n${rows}\n\n${result.value?.raw || ''}`)
}
</script>

<style scoped>
/* 深色海军蓝 + 青绿/紫；浅色主题经 :root[data-theme='light'] 覆盖同一组变量 */
.wa {
  --wa-bg0: #0d1b31;
  --wa-bg1: #0a1424;
  --wa-panel: #10203a;
  --wa-panel2: #16294a;
  --wa-inset: #0b1830;
  --wa-line: rgba(126, 166, 222, 0.16);
  --wa-line2: rgba(126, 166, 222, 0.32);
  --wa-text: #e9f1fc;
  --wa-muted: #92a9ca;
  --wa-cyan: #2dd4bf;
  --wa-cyan2: #22d3ee;
  --wa-cyan-soft: rgba(45, 212, 191, 0.13);
  --wa-purple: #a78bfa;
  --wa-purple-soft: rgba(167, 139, 250, 0.16);
  --wa-blue: #38bdf8;
  --wa-green: #34d399;
  --wa-amber: #fbbf24;
  --wa-rose: #fb7185;
  --wa-btn-text: #0b1322;

  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--wa-line);
  border-radius: 12px;
  background: linear-gradient(180deg, var(--wa-bg0), var(--wa-bg1));
  color: var(--wa-text);
  font-size: 12px;
  min-width: 0;
}
:root[data-theme='light'] .wa {
  --wa-bg0: #f5f8fd;
  --wa-bg1: #edf2fa;
  --wa-panel: #ffffff;
  --wa-panel2: #f0f4fb;
  --wa-inset: #f6f9fd;
  --wa-line: rgba(28, 60, 110, 0.14);
  --wa-line2: rgba(28, 60, 110, 0.3);
  --wa-text: #17253d;
  --wa-muted: #52658a;
  --wa-cyan: #0d9488;
  --wa-cyan2: #0891b2;
  --wa-cyan-soft: rgba(13, 148, 136, 0.1);
  --wa-purple: #7c3aed;
  --wa-purple-soft: rgba(124, 58, 237, 0.1);
  --wa-blue: #0284c7;
  --wa-green: #047857;
  --wa-amber: #b45309;
  --wa-rose: #e11d48;
  --wa-btn-text: #ffffff;
}

.wa :is(button, input, select):focus-visible {
  outline: 2px solid var(--wa-cyan2);
  outline-offset: 2px;
}

/* ── 参数卡 ── */
.wa-ctrl {
  border: 1px solid var(--wa-line);
  background: var(--wa-panel);
  border-radius: 10px;
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.wa-row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.wa-row label { display: flex; align-items: center; gap: 5px; font-size: 11px; color: var(--wa-muted); white-space: nowrap; }
.wa-inp {
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--wa-line2);
  border-radius: 7px;
  background: var(--wa-panel2);
  color: var(--wa-text);
  font-size: 12px;
  font-family: inherit;
  outline: none;
  min-width: 0;
}
.wa-inp:focus { border-color: var(--wa-cyan2); }
.wa-inp:disabled { opacity: .5; cursor: not-allowed; }
.wa-inp.iface { width: 180px; }
.wa-actions { display: inline-flex; gap: 6px; margin-left: auto; }
.wa-btn {
  height: 28px;
  padding: 0 14px;
  border: 1px solid var(--wa-line2);
  border-radius: 7px;
  background: transparent;
  color: var(--wa-text);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  transition: background-color .15s ease, border-color .15s ease, box-shadow .15s ease;
}
.wa-btn:hover:not(:disabled) { background: var(--wa-panel2); }
.wa-btn:disabled { opacity: .45; cursor: not-allowed; }
.wa-btn.primary {
  background: linear-gradient(135deg, var(--wa-purple), var(--wa-cyan));
  border-color: transparent;
  color: var(--wa-btn-text);
  font-weight: 700;
}
.wa-btn.primary:hover:not(:disabled) { box-shadow: 0 0 14px color-mix(in srgb, var(--wa-cyan) 45%, transparent); }

.wa-bandrow { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.wa-bandlab { font-size: 11px; color: var(--wa-muted); }
.wa-band {
  height: 24px;
  padding: 0 10px;
  border: 1px solid var(--wa-line2);
  border-radius: 999px;
  background: var(--wa-panel2);
  color: var(--wa-muted);
  font-size: 11px;
  cursor: pointer;
  transition: background-color .15s ease, border-color .15s ease, color .15s ease;
}
.wa-band em { font-style: normal; margin-left: 3px; opacity: .75; font-family: var(--font-mono); }
.wa-band.on { color: var(--wa-cyan); border-color: var(--wa-cyan); background: var(--wa-cyan-soft); }
.wa-cap { margin-left: auto; font-size: 10px; color: var(--wa-muted); white-space: nowrap; }
.wa-cap.ok { color: var(--wa-green); }

.wa-err {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin: 0;
  padding: 7px 10px;
  border-radius: 8px;
  font-size: 12px;
  color: var(--wa-rose);
  background: color-mix(in srgb, var(--wa-rose) 10%, transparent);
  border: 1px solid color-mix(in srgb, var(--wa-rose) 35%, transparent);
}
.wa-rec { font-size: 12px; color: var(--wa-muted); }
.wa-rec b {
  margin-left: 6px;
  padding: 1px 7px;
  border-radius: 999px;
  color: var(--wa-cyan);
  background: var(--wa-cyan-soft);
  border: 1px solid color-mix(in srgb, var(--wa-cyan) 35%, transparent);
  font-family: var(--font-mono);
  font-weight: 600;
}
.wa-rec.muted { color: var(--wa-muted); }
.wa-recnote { margin-left: 6px; font-size: 11px; color: var(--wa-muted); }
.wa-current {
  padding: 6px 10px;
  border: 1px solid var(--wa-line);
  border-radius: 8px;
  background: var(--wa-panel2);
  font-size: 11px;
  color: var(--wa-muted);
  user-select: text;
  -webkit-user-select: text;
}

/* ── KPI ── */
.wa-kpis { display: grid; grid-template-columns: repeat(4, 1fr); gap: 8px; }
.wa-kpi {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 10px;
  border: 1px solid var(--wa-line);
  border-radius: 10px;
  background: var(--wa-panel);
  min-width: 0;
}
.wa-kpi span { font-size: 10px; letter-spacing: .5px; color: var(--wa-muted); }
.wa-kpi b { font-size: 17px; font-family: var(--font-mono); line-height: 1.25; overflow-wrap: anywhere; }
.wa-kpi small { font-size: 10px; font-family: var(--font-mono); color: var(--wa-muted); }
.wa-kpi b.ok { color: var(--wa-green); }
.wa-kpi b.warn { color: var(--wa-amber); }

/* ── 面板 / 图表 ── */
.wa-panel {
  display: flex;
  flex-direction: column;
  min-width: 0;
  border: 1px solid var(--wa-line);
  background: var(--wa-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.wa-sec {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 8px;
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 1px;
  text-transform: uppercase;
  color: var(--wa-muted);
}
.wa-sec-note { margin-left: auto; font-size: 10px; font-weight: 400; letter-spacing: 0; text-transform: none; }
.wa-count {
  margin-left: auto;
  padding: 1px 7px;
  border-radius: 999px;
  font-family: var(--font-mono);
  font-size: 10px;
  color: var(--wa-cyan2);
  background: color-mix(in srgb, var(--wa-cyan2) 12%, transparent);
}
.wa-panelhead { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-bottom: 8px; }
.wa-panelhead .wa-sec { margin-bottom: 0; }
.wa-tabs { display: flex; gap: 2px; }
.wa-tabs button {
  height: 20px;
  padding: 0 8px;
  border: 1px solid var(--wa-line2);
  border-radius: 5px;
  background: transparent;
  color: var(--wa-muted);
  font-size: 10px;
  cursor: pointer;
  transition: background-color .15s ease, border-color .15s ease, color .15s ease;
}
.wa-tabs button.on { color: var(--wa-purple); border-color: var(--wa-purple); background: var(--wa-purple-soft); }
.wa-charts { display: grid; grid-template-columns: 1.2fr 1fr 1fr; gap: 10px; }
.wa-chart { display: block; width: 100%; height: auto; }
.wa-grid { stroke: var(--wa-line2); stroke-width: 1; stroke-dasharray: 3 4; }
.wa-tick { fill: var(--wa-muted); font-family: var(--font-mono); font-size: 9px; }
.wa-val { fill: var(--wa-muted); font-family: var(--font-mono); font-size: 9px; }
.wa-xlab { fill: var(--wa-muted); font-size: 7.5px; }
.wa-empty {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  min-height: 120px;
  padding: 16px;
  color: var(--wa-muted);
  font-size: 12px;
}

/* ── 接入点表 ── */
.wa-tblwrap {
  max-height: 320px;
  overflow: auto;
  border: 1px solid var(--wa-line);
  border-radius: 8px;
}
.wa-tbl { border-collapse: collapse; width: 100%; font-size: 12px; user-select: text; -webkit-user-select: text; }
.wa-tbl th, .wa-tbl td { padding: 5px 9px; border-bottom: 1px solid var(--wa-line); text-align: left; vertical-align: top; white-space: nowrap; }
.wa-tbl th {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--wa-panel2);
  color: var(--wa-muted);
  font-size: 10px;
  font-weight: 600;
  letter-spacing: .5px;
}
.wa-tbl tbody tr:hover td { background: color-mix(in srgb, var(--wa-cyan) 6%, transparent); }
.wa-tbl .mono { font-family: var(--font-mono); font-size: 11px; }
.wa-tbl .dim { color: var(--wa-muted); }
.wa-ssid { font-weight: 600; }
.wa-q { font-weight: 700; }
.wa-tdempty { text-align: center; color: var(--wa-muted); padding: 18px 9px; }
.wa-warn {
  margin: 8px 0 0;
  padding: 7px 10px;
  border-radius: 8px;
  font-size: 11px;
  line-height: 1.5;
  color: var(--wa-amber);
  background: color-mix(in srgb, var(--wa-amber) 9%, transparent);
  border: 1px solid color-mix(in srgb, var(--wa-amber) 32%, transparent);
  user-select: text;
  -webkit-user-select: text;
}

/* ── 日志 ── */
.wa-log {
  margin: 0;
  padding: 8px;
  border: 1px solid var(--wa-line);
  border-radius: 8px;
  background: var(--wa-inset);
  font-family: var(--font-mono);
  font-size: 10.5px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-all;
  min-height: 100px;
  max-height: 220px;
  overflow-y: auto;
  color: var(--wa-text);
  user-select: text;
  -webkit-user-select: text;
}

/* ── 响应式 ── */
@media (max-width: 1100px) {
  .wa-charts { grid-template-columns: 1fr; }
}
@media (max-width: 900px) {
  .wa-kpis { grid-template-columns: repeat(auto-fit, minmax(120px, 1fr)); }
  .wa-actions { margin-left: 0; }
  .wa-cap { margin-left: 0; flex-basis: 100%; }
}

@media (prefers-reduced-motion: reduce) {
  .wa *, .wa *::before, .wa *::after {
    animation-duration: .01ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: .01ms !important;
  }
}
</style>