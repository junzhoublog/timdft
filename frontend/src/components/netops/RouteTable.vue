<template>
  <div class="rt">
    <!-- 工具条（父组件已有标题） -->
    <div class="rt-head">
      <span class="rt-hint">活动 IPv4 / IPv6 路由 · 默认路由高亮 · 接口与跃点可视化</span>
      <span class="rt-acts">
        <button type="button" class="rt-btn" :disabled="!v4.length && !v6.length" @click="exportReport">导出</button>
        <button type="button" class="rt-btn primary" :disabled="loading" @click="load">{{ loading ? '刷新中…' : '查看路由表' }}</button>
      </span>
    </div>
    <p v-if="error" class="rt-err" role="alert">{{ error }}</p>

    <!-- KPI -->
    <section class="rt-kpis">
      <div class="rt-kpi"><span>路由条目</span><b>{{ v4.length }}</b></div>
      <div class="rt-kpi orange"><span>默认路由</span><b>{{ defaultCount }}</b></div>
      <div class="rt-kpi cyan"><span>On-link</span><b>{{ onlinkCount }}</b></div>
      <div class="rt-kpi blue"><span>IPv6 路由</span><b>{{ v6.length }}</b></div>
      <div class="rt-kpi"><span>IPv6 默认</span><b>{{ v6Default }}</b></div>
    </section>

    <!-- 三图：路由类型 / 按接口聚合 / 跃点数分布 -->
    <div class="rt-charts">
      <section class="rt-panel">
        <div class="rt-sec">路由类型</div>
        <div v-if="typeSegs.length" class="rt-donut-wrap">
          <svg class="rt-donut" width="150" height="150" viewBox="0 0 176 176" role="img" :aria-label="`路由类型分布，共 ${v4.length} 条 IPv4 路由`">
            <circle class="rt-donut-track" cx="88" cy="88" r="64" />
            <circle v-for="s in typeSegs" :key="s.label" class="rt-donut-seg" cx="88" cy="88" r="64" :style="{ stroke: s.color }" :stroke-dasharray="s.dash" :transform="`rotate(${s.angle} 88 88)`" />
            <text class="rt-donut-num" x="88" y="86" text-anchor="middle">{{ v4.length }}</text>
            <text class="rt-donut-cap" x="88" y="103" text-anchor="middle">IPv4 路由</text>
          </svg>
          <ul class="rt-legend">
            <li v-for="s in typeSegs" :key="s.label"><i :style="{ background: s.color }" aria-hidden="true"></i>{{ s.label }}<b>{{ s.count }}</b><small>{{ s.pct }}%</small></li>
          </ul>
        </div>
        <div v-else class="rt-empty">{{ loading ? '解析路由表…' : '加载后显示' }}</div>
      </section>

      <section class="rt-panel">
        <div class="rt-sec">按接口聚合</div>
        <svg v-if="ifaceBars.length" class="rt-hbar" width="320" :height="ifaceH" :viewBox="`0 0 320 ${ifaceH}`" role="img" aria-label="按接口聚合的路由数量">
          <g v-for="(b, i) in ifaceBars" :key="b.label">
            <text class="rt-hlab" x="92" :y="i * 20 + 15" text-anchor="end">{{ b.label }}</text>
            <rect class="rt-htrack" x="96" :y="i * 20 + 6" width="180" height="11" rx="3" />
            <rect class="rt-hfill" x="96" :y="i * 20 + 6" :width="b.w" height="11" rx="3">
              <title>{{ b.full }} · {{ b.count }} 条</title>
            </rect>
            <text class="rt-hval" :x="100 + b.w" :y="i * 20 + 15">{{ b.count }}</text>
          </g>
        </svg>
        <div v-else class="rt-empty">{{ loading ? '解析路由表…' : '加载后显示' }}</div>
      </section>

      <section class="rt-panel">
        <div class="rt-sec">跃点数分布</div>
        <svg v-if="metricBars.length" class="rt-vbar" width="300" height="150" viewBox="0 0 300 150" role="img" aria-label="跃点数分布柱状图">
          <g v-for="f in [0, 0.5, 1]" :key="f">
            <line class="rt-grid" x1="34" x2="292" :y1="118 - 100 * f" :y2="118 - 100 * f" />
            <text class="rt-tick" x="28" :y="121 - 100 * f" text-anchor="end">{{ Math.round(metricMax * f) }}</text>
          </g>
          <g v-for="b in metricBars" :key="b.label">
            <rect class="rt-vfill" :x="b.x" :y="b.y" width="34" :height="b.h" rx="3">
              <title>跃点 {{ b.label }} · {{ b.count }} 条</title>
            </rect>
            <text class="rt-vval" :x="b.x + 17" :y="b.y - 4" text-anchor="middle">{{ b.count }}</text>
            <text class="rt-tick" :x="b.x + 17" y="132" text-anchor="middle">{{ b.label }}</text>
          </g>
          <text class="rt-tick" x="34" y="146">跃点区间</text>
        </svg>
        <div v-else class="rt-empty">{{ loading ? '解析路由表…' : '加载后显示' }}</div>
      </section>
    </div>

    <!-- 结果表：IPv4 / IPv6 切换 -->
    <section class="rt-panel rt-table-panel">
      <div class="rt-sec-row">
        <div class="rt-sec">活动路由 · {{ family === 'v4' ? 'IPv4' : 'IPv6' }}</div>
        <div class="rt-tabs" role="tablist" aria-label="地址族切换">
          <button type="button" role="tab" :aria-selected="family === 'v4'" :class="{ on: family === 'v4' }" @click="family = 'v4'">IPv4</button>
          <button type="button" role="tab" :aria-selected="family === 'v6'" :class="{ on: family === 'v6' }" @click="family = 'v6'">IPv6</button>
        </div>
      </div>
      <div class="rt-table-wrap">
        <table v-if="family === 'v4' && v4.length" class="rt-tbl">
          <thead><tr><th>网络目标</th><th>掩码</th><th>网关</th><th>接口</th><th>跃点</th><th>类型</th></tr></thead>
          <tbody>
            <tr v-for="(r, i) in v4" :key="i" :class="{ def: isDefault(r), onlink: isOnlink(r) && !isDefault(r) }">
              <td class="mono">{{ prefix(r.DestinationPrefix) }}</td>
              <td class="mono">{{ maskOf(r.DestinationPrefix) }}</td>
              <td class="mono">{{ r.NextHop }}</td>
              <td>{{ r.InterfaceAlias || '—' }}</td>
              <td class="mono">{{ r.RouteMetric }}</td>
              <td><span v-if="isDefault(r)" class="rt-tag def">默认</span><span v-else-if="isOnlink(r)" class="rt-tag link">On-link</span><span v-else class="rt-tag remote">远程</span></td>
            </tr>
          </tbody>
        </table>
        <table v-else-if="family === 'v6' && v6.length" class="rt-tbl">
          <thead><tr><th>目标前缀</th><th>网关</th><th>接口</th><th>跃点</th><th>类型</th></tr></thead>
          <tbody>
            <tr v-for="(r, i) in v6" :key="i" :class="{ def: isDefault(r), onlink: isOnlink(r) && !isDefault(r) }">
              <td class="mono">{{ r.DestinationPrefix }}</td>
              <td class="mono">{{ r.NextHop }}</td>
              <td>{{ r.InterfaceAlias || `#${r.ifIndex}` }}</td>
              <td class="mono">{{ r.RouteMetric }}</td>
              <td><span v-if="isDefault(r)" class="rt-tag def">默认</span><span v-else-if="isOnlink(r)" class="rt-tag link">On-link</span><span v-else class="rt-tag remote">远程</span></td>
            </tr>
          </tbody>
        </table>
        <div v-else class="rt-empty">{{ loading ? '解析路由表…' : family === 'v6' ? '没有 IPv6 路由' : '暂无数据' }}</div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { NetopsRouteTableFull } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'

const v4 = ref<any[]>([])
const v6 = ref<any[]>([])
const loading = ref(false)
const error = ref('')
const family = ref<'v4' | 'v6'>('v4')

const isDefault = (r: any) => String(r.DestinationPrefix || '').startsWith('0.0.0.0/0') || String(r.DestinationPrefix || '') === '::/0'
const isOnlink = (r: any) => String(r.NextHop || '') === '0.0.0.0' || String(r.NextHop || '') === '::'
const defaultCount = computed(() => v4.value.filter(isDefault).length)
const onlinkCount = computed(() => v4.value.filter(r => isOnlink(r) && !isDefault(r)).length)
const remoteCount = computed(() => v4.value.length - defaultCount.value - onlinkCount.value)
const v6Default = computed(() => v6.value.filter(isDefault).length)
const prefix = (p: string) => String(p || '').split('/')[0]
const maskOf = (p: string) => {
  const n = parseInt(String(p || '').split('/')[1] || '0', 10)
  if (Number.isNaN(n)) return '—'
  const m = n === 0 ? 0 : (0xffffffff << (32 - n)) >>> 0
  return [(m >>> 24) & 255, (m >>> 16) & 255, (m >>> 8) & 255, m & 255].join('.')
}

// 圆环分段：dasharray 画弧，rotate 累加，从 12 点方向顺时针
const DONUT_R = 64
const DONUT_C = 2 * Math.PI * DONUT_R
const typeSegs = computed(() => {
  const list = [
    { label: '默认路由', count: defaultCount.value, color: 'var(--rt-orange)' },
    { label: 'On-link', count: onlinkCount.value, color: 'var(--rt-cyan)' },
    { label: '远程网段', count: remoteCount.value, color: 'var(--rt-blue)' },
  ].filter(x => x.count > 0)
  const total = list.reduce((a, x) => a + x.count, 0)
  if (!total) return []
  let angle = -90
  return list.map(x => {
    const frac = x.count / total
    const seg = { ...x, pct: Math.round(frac * 100), dash: `${frac * DONUT_C} ${DONUT_C}`, angle }
    angle += frac * 360
    return seg
  })
})

const ifaceBars = computed(() => {
  const m = new Map<string, number>()
  for (const r of v4.value) m.set(r.InterfaceAlias || '?', (m.get(r.InterfaceAlias || '?') || 0) + 1)
  const list = [...m.entries()].sort((a, b) => b[1] - a[1]).slice(0, 8)
  const max = Math.max(1, ...list.map(x => x[1]))
  return list.map(([label, count]) => ({
    label: label.length > 8 ? label.slice(0, 8) + '…' : label,
    full: label, count, w: Math.max(3, Math.round(180 * count / max)),
  }))
})
const ifaceH = computed(() => Math.max(40, ifaceBars.value.length * 20 + 10))

const METRIC_BUCKETS = [
  { label: '≤10', test: (n: number) => n <= 10 },
  { label: '11–50', test: (n: number) => n > 10 && n <= 50 },
  { label: '51–100', test: (n: number) => n > 50 && n <= 100 },
  { label: '101–300', test: (n: number) => n > 100 && n <= 300 },
  { label: '>300', test: (n: number) => n > 300 },
]
const metricCounts = computed(() => METRIC_BUCKETS.map(b => v4.value.filter(r => b.test(Number(r.RouteMetric) || 0)).length))
const metricMax = computed(() => Math.max(1, ...metricCounts.value))
const metricBars = computed(() => {
  if (!v4.value.length) return []
  return metricCounts.value.map((count, i) => {
    const h = Math.max(2, Math.round(100 * count / metricMax.value))
    return { label: METRIC_BUCKETS[i].label, count, x: 42 + i * 50, y: 118 - h, h }
  })
})

async function load() {
  loading.value = true
  error.value = ''
  try {
    const r = await NetopsRouteTableFull()
    v4.value = r?.ipv4 || []
    v6.value = r?.ipv6 || []
  } catch (e: any) { error.value = e?.message || String(e) }
  loading.value = false
}
function exportReport() {
  const rows = v4.value.map(r => `${r.DestinationPrefix}\t${r.NextHop}\t${r.InterfaceAlias}\t${r.RouteMetric}`).join('\n')
  downloadText(`路由表-${stamp()}.txt`, `IPv4 ${v4.value.length} 条 · 默认 ${defaultCount.value} · On-link ${onlinkCount.value} · 远程 ${remoteCount.value} · IPv6 ${v6.value.length} 条\n\n目标\t网关\t接口\t跃点\n${rows}`)
}
onMounted(load)
</script>

<style scoped>
/* 深色海军蓝 + 青绿/橙；浅色主题经 :root[data-theme='light'] 覆盖同一组变量 */
.rt {
  --rt-bg0: #0d1b31;
  --rt-bg1: #0a1424;
  --rt-panel: #10203a;
  --rt-panel2: #16294a;
  --rt-inset: #0b1830;
  --rt-line: rgba(126, 166, 222, .16);
  --rt-line2: rgba(126, 166, 222, .32);
  --rt-text: #e9f1fc;
  --rt-muted: #92a9ca;
  --rt-cyan: #2dd4bf;
  --rt-cyan2: #22d3ee;
  --rt-orange: #fb923c;
  --rt-blue: #38bdf8;
  --rt-rose: #fb7185;
  --rt-green: #34d399;
  --rt-on-accent: #05131f;
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--rt-line);
  border-radius: 12px;
  background: linear-gradient(180deg, var(--rt-bg0), var(--rt-bg1));
  color: var(--rt-text);
  font-size: 12px;
  min-width: 0;
}
:root[data-theme='light'] .rt {
  --rt-bg0: #f5f8fd;
  --rt-bg1: #edf2fa;
  --rt-panel: #ffffff;
  --rt-panel2: #f0f4fb;
  --rt-inset: #f6f9fd;
  --rt-line: rgba(28, 60, 110, .14);
  --rt-line2: rgba(28, 60, 110, .3);
  --rt-text: #17253d;
  --rt-muted: #52658a;
  --rt-cyan: #0d9488;
  --rt-cyan2: #0891b2;
  --rt-orange: #ea580c;
  --rt-blue: #0284c7;
  --rt-rose: #e11d48;
  --rt-green: #047857;
  --rt-on-accent: #ffffff;
}
.rt :is(button, input):focus-visible { outline: 2px solid var(--rt-cyan2); outline-offset: 2px; }
.mono { font-family: var(--font-mono, 'JetBrains Mono Variable', monospace); }

/* 工具条 */
.rt-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
.rt-hint { font-size: 11px; color: var(--rt-muted); }
.rt-acts { display: flex; gap: 8px; }
.rt-btn { height: 28px; padding: 0 14px; border: 1px solid var(--rt-line2); border-radius: 7px; background: transparent; color: var(--rt-text); font-size: 12px; cursor: pointer; white-space: nowrap; transition: background-color .15s, border-color .15s, box-shadow .15s; }
.rt-btn:hover:not(:disabled) { background: var(--rt-panel2); }
.rt-btn:disabled { opacity: .45; cursor: not-allowed; }
.rt-btn.primary { background: linear-gradient(135deg, var(--rt-cyan2), var(--rt-cyan)); border-color: transparent; color: var(--rt-on-accent); font-weight: 700; }
.rt-btn.primary:hover:not(:disabled) { box-shadow: 0 0 14px color-mix(in srgb, var(--rt-cyan2) 45%, transparent); }
.rt-err { margin: 0; padding: 7px 10px; border-radius: 8px; font-size: 12px; color: var(--rt-rose); background: color-mix(in srgb, var(--rt-rose) 10%, transparent); border: 1px solid color-mix(in srgb, var(--rt-rose) 35%, transparent); }

/* KPI */
.rt-kpis { display: grid; grid-template-columns: repeat(5, 1fr); gap: 8px; }
.rt-kpi { display: flex; flex-direction: column; gap: 2px; padding: 8px 12px; border: 1px solid var(--rt-line); border-radius: 10px; background: var(--rt-panel); min-width: 0; }
.rt-kpi span { font-size: 10px; letter-spacing: .5px; color: var(--rt-muted); }
.rt-kpi b { font-size: 20px; font-family: var(--font-mono, monospace); line-height: 1.2; }
.rt-kpi.orange { border-left: 3px solid var(--rt-orange); }
.rt-kpi.cyan { border-left: 3px solid var(--rt-cyan); }
.rt-kpi.blue { border-left: 3px solid var(--rt-blue); }

/* 面板与图表 */
.rt-charts { display: grid; grid-template-columns: 1fr 1.2fr 1fr; gap: 8px; }
.rt-panel { display: flex; flex-direction: column; min-width: 0; border: 1px solid var(--rt-line); background: var(--rt-panel); border-radius: 10px; padding: 10px 12px; }
.rt-sec { font-size: 10px; font-weight: 600; letter-spacing: 1px; text-transform: uppercase; color: var(--rt-muted); margin-bottom: 8px; }
.rt-sec-row { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.rt-sec-row .rt-sec { margin-bottom: 0; }
.rt-empty { flex: 1; display: flex; align-items: center; justify-content: center; text-align: center; min-height: 96px; padding: 12px; color: var(--rt-muted); font-size: 12px; }

.rt-donut-wrap { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; justify-content: center; }
.rt-donut { flex: none; }
.rt-donut-track { fill: none; stroke: var(--rt-panel2); stroke-width: 20; }
.rt-donut-seg { fill: none; stroke-width: 20; stroke-linecap: butt; }
.rt-donut-num { fill: var(--rt-text); font-size: 24px; font-weight: 700; font-family: var(--font-mono, monospace); }
.rt-donut-cap { fill: var(--rt-muted); font-size: 10px; }
.rt-legend { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 5px; min-width: 120px; }
.rt-legend li { display: flex; align-items: center; gap: 6px; font-size: 11px; color: var(--rt-muted); }
.rt-legend i { width: 8px; height: 8px; border-radius: 2px; flex: none; }
.rt-legend b { margin-left: auto; color: var(--rt-text); font-family: var(--font-mono, monospace); }
.rt-legend small { font-size: 10px; }

.rt-hbar, .rt-vbar { width: 100%; height: auto; display: block; }
.rt-hlab { fill: var(--rt-muted); font-size: 9px; }
.rt-htrack { fill: var(--rt-panel2); }
.rt-hfill { fill: var(--rt-cyan); }
.rt-hval { fill: var(--rt-text); font-size: 9px; font-family: var(--font-mono, monospace); }
.rt-grid { stroke: var(--rt-line); stroke-dasharray: 3 3; }
.rt-tick { fill: var(--rt-muted); font-size: 8px; font-family: var(--font-mono, monospace); }
.rt-vfill { fill: var(--rt-blue); }
.rt-vval { fill: var(--rt-text); font-size: 9px; font-family: var(--font-mono, monospace); }

/* 结果表 */
.rt-table-panel { min-height: 0; }
.rt-tabs { display: flex; gap: 2px; }
.rt-tabs button { height: 22px; padding: 0 10px; border: 1px solid var(--rt-line2); border-radius: 5px; background: transparent; color: var(--rt-muted); font-size: 10px; cursor: pointer; transition: color .15s, border-color .15s, background-color .15s; }
.rt-tabs button.on { color: var(--rt-cyan2); border-color: var(--rt-cyan2); background: color-mix(in srgb, var(--rt-cyan2) 12%, transparent); }
.rt-table-wrap { margin-top: 8px; max-height: 360px; overflow: auto; border: 1px solid var(--rt-line); border-radius: 8px; background: var(--rt-inset); }
.rt-tbl { border-collapse: collapse; width: 100%; font-size: 12px; }
.rt-tbl th, .rt-tbl td { padding: 5px 10px; border-bottom: 1px solid var(--rt-line); text-align: left; white-space: nowrap; }
.rt-tbl th { position: sticky; top: 0; background: var(--rt-panel2); color: var(--rt-muted); font-size: 10px; letter-spacing: .5px; font-weight: 600; z-index: 1; }
.rt-tbl tbody tr:hover td { background: color-mix(in srgb, var(--rt-cyan2) 6%, transparent); }
.rt-tbl tr.def td { background: color-mix(in srgb, var(--rt-orange) 10%, transparent); font-weight: 600; }
.rt-tbl tr.onlink td { background: color-mix(in srgb, var(--rt-cyan) 7%, transparent); }
.rt-tag { display: inline-block; padding: 1px 7px; border-radius: 999px; font-size: 10px; font-weight: 600; }
.rt-tag.def { color: var(--rt-orange); background: color-mix(in srgb, var(--rt-orange) 14%, transparent); }
.rt-tag.link { color: var(--rt-cyan); background: color-mix(in srgb, var(--rt-cyan) 14%, transparent); }
.rt-tag.remote { color: var(--rt-muted); background: var(--rt-panel2); }

/* 响应式 */
@media (max-width: 1100px) {
  .rt-kpis { grid-template-columns: repeat(3, 1fr); }
  .rt-charts { grid-template-columns: 1fr 1fr; }
  .rt-charts .rt-panel:first-child { grid-column: 1 / -1; }
}
@media (max-width: 700px) {
  .rt-kpis { grid-template-columns: repeat(2, 1fr); }
  .rt-charts { grid-template-columns: 1fr; }
  .rt-charts .rt-panel:first-child { grid-column: auto; }
  .rt-head { flex-direction: column; align-items: stretch; }
  .rt-acts { justify-content: flex-end; }
  .rt-table-wrap { max-height: 300px; }
}
@media (prefers-reduced-motion: reduce) {
  .rt-btn, .rt-tabs button { transition: none; }
}
</style>