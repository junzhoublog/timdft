<template>
  <div class="ii">
    <!-- 操作 -->
    <section class="ii-ctrl">
      <div class="ii-row">
        <button type="button" class="ii-btn primary" :disabled="loading" @click="load">{{ loading ? '刷新中…' : '刷新全部' }}</button>
        <button type="button" class="ii-btn" :disabled="!info" @click="exportReport">导出</button>
      </div>
      <p v-if="error" class="ii-err" role="alert"><span aria-hidden="true">⚠</span>{{ error }}</p>
    </section>

    <!-- KPI -->
    <section class="ii-kpis">
      <div class="ii-kpi"><span>主机名</span><b class="sm">{{ info?.hostname || '—' }}</b></div>
      <div class="ii-kpi cyan"><span>本机主 IP</span><b class="sm">{{ info?.primaryIp || '—' }}</b></div>
      <div class="ii-kpi blue"><span>公网 IP</span><b class="sm">{{ info?.publicIp || (loading ? '获取中…' : '—') }}</b></div>
      <div class="ii-kpi"><span>地址数</span><b>{{ (info?.addresses || []).length }}</b></div>
      <div class="ii-kpi"><span>耗时</span><b class="sm">{{ elapsed ? elapsed + ' s' : '—' }}</b></div>
    </section>

    <!-- 三列：地址类型分布 / 公网出口 / 地理位置 -->
    <div class="ii-mid">
      <section class="ii-panel">
        <div class="ii-sec">地址类型分布</div>
        <div v-if="scopeSegs.length" class="ii-donut-wrap">
          <svg class="ii-donut" width="176" height="176" viewBox="0 0 176 176" role="img" :aria-label="`地址类型分布，共 ${(info?.addresses || []).length} 个地址`">
            <circle class="ii-donut-track" cx="88" cy="88" r="64" />
            <circle v-for="s in scopeSegs" :key="s.label" class="ii-donut-seg" cx="88" cy="88" r="64" :style="{ stroke: s.color }" :stroke-dasharray="s.dash" :transform="`rotate(${s.angle} 88 88)`" />
            <text class="ii-donut-num" x="88" y="86" text-anchor="middle">{{ (info?.addresses || []).length }}</text>
            <text class="ii-donut-cap" x="88" y="103" text-anchor="middle">地址数</text>
          </svg>
          <ul class="ii-legend">
            <li v-for="s in scopeSegs" :key="s.label"><i :style="{ background: s.color }" aria-hidden="true"></i>{{ s.label }}<b>{{ s.count }}</b><small>{{ s.pct }}%</small></li>
          </ul>
        </div>
        <div v-else class="ii-empty">{{ loading ? '加载本机地址…' : '暂无地址' }}</div>
      </section>

      <section class="ii-panel pub">
        <div class="ii-sec">公网出口</div>
        <template v-if="info?.publicIp">
          <div class="ii-pub-ip">{{ info.publicIp }}</div>
          <div class="ii-pub-meta">
            <span>{{ info.publicGeo?.label || info.publicGeo?.note || '归属查询中/未知' }}</span>
            <span v-if="info.publicGeo?.as">{{ info.publicGeo.as }}</span>
          </div>
          <div class="ii-pub-grid">
            <div><em>国家/地区</em><b>{{ info.publicGeo?.country || '—' }}</b></div>
            <div><em>省份</em><b>{{ info.publicGeo?.region || '—' }}</b></div>
            <div><em>城市</em><b>{{ info.publicGeo?.city || '—' }}</b></div>
            <div><em>运营商</em><b>{{ info.publicGeo?.isp || '—' }}</b></div>
          </div>
        </template>
        <div v-else class="ii-empty">{{ loading ? '获取公网 IP…' : (info ? '未获取到公网 IP（离线或被网络策略拦截）' : '点击刷新获取') }}</div>
      </section>

      <section class="ii-panel">
        <div class="ii-sec">地理位置</div>
        <svg v-if="geoPoint" class="ii-chart" width="320" height="200" viewBox="0 0 320 200" role="img" :aria-label="`地理位置坐标点：${geoPoint.label || ''} 纬度 ${geoPoint.lat} 经度 ${geoPoint.lon}`">
          <g v-for="lon in [-180, -90, 0, 90, 180]" :key="'x' + lon">
            <line class="ii-grid-line" :x1="gx(lon)" x2="302" :y1="16" :y2="164" :class="{ zero: lon === 0 }" />
            <text class="ii-tick" :x="gx(lon)" y="178" text-anchor="middle">{{ lon }}</text>
          </g>
          <g v-for="lat in [90, 45, 0, -45, -90]" :key="'y' + lat">
            <line class="ii-grid-line" x1="42" :x2="302" :y1="gy(lat)" :y2="gy(lat)" :class="{ zero: lat === 0 }" />
            <text class="ii-tick" x="36" :y="gy(lat) + 3" text-anchor="end">{{ lat }}</text>
          </g>
          <text class="ii-tick" x="172" y="194" text-anchor="middle">经度</text>
          <text class="ii-tick" x="10" y="12">纬度</text>
          <text class="ii-tick" x="302" y="12" text-anchor="end">{{ geoPoint.lat.toFixed(2) }}, {{ geoPoint.lon.toFixed(2) }}</text>
          <circle :cx="gx(geoPoint.lon)" :cy="gy(geoPoint.lat)" r="10" :style="{ fill: 'var(--ii-c1)' }" opacity=".15" />
          <circle :cx="gx(geoPoint.lon)" :cy="gy(geoPoint.lat)" r="6" :style="{ fill: 'var(--ii-c1)' }" opacity=".3" />
          <circle :cx="gx(geoPoint.lon)" :cy="gy(geoPoint.lat)" r="3.5" :style="{ fill: 'var(--ii-c1)' }">
            <title>{{ geoPoint.label || '坐标点' }} · {{ geoPoint.lat.toFixed(2) }}, {{ geoPoint.lon.toFixed(2) }}</title>
          </circle>
        </svg>
        <div v-else class="ii-empty">有经纬度时显示坐标点</div>
      </section>
    </div>

    <!-- 查询任意 IP -->
    <section class="ii-panel">
      <div class="ii-sec">查询任意 IP</div>
      <div class="ii-row">
        <input v-model="queryIp" class="ii-inp grow" placeholder="例如 8.8.8.8" aria-label="待查询 IP" @keyup.enter="query" />
        <button type="button" class="ii-btn primary" :disabled="querying" @click="query">{{ querying ? '查询中…' : '查询' }}</button>
      </div>
      <template v-if="queryRes">
        <div class="ii-qres">
          <span class="ii-tag" :class="{ priv: queryRes.isPrivate }">{{ queryRes.isPrivate ? '私有/内网' : '公网地址' }}</span>
          <b>{{ queryRes.ip }}</b>
          <span>{{ queryRes.geo?.label || queryRes.geo?.note || '无归属信息' }}</span>
          <small v-if="queryRes.geo?.as">{{ queryRes.geo.as }}</small>
        </div>
        <div v-if="queryRes.geo && (queryRes.geo.country || queryRes.geo.region || queryRes.geo.city || queryRes.geo.isp)" class="ii-pub-grid">
          <div><em>国家/地区</em><b>{{ queryRes.geo.country || '—' }}</b></div>
          <div><em>省份</em><b>{{ queryRes.geo.region || '—' }}</b></div>
          <div><em>城市</em><b>{{ queryRes.geo.city || '—' }}</b></div>
          <div><em>运营商</em><b>{{ queryRes.geo.isp || '—' }}</b></div>
        </div>
      </template>
    </section>

    <!-- 本机地址列表 -->
    <section class="ii-panel">
      <div class="ii-sec">本机 IPv4 / IPv6 列表<span class="ii-count">{{ (info?.addresses || []).length }}</span></div>
      <div class="ii-scroll">
        <table v-if="(info?.addresses || []).length" class="ii-tbl">
          <thead><tr><th>IP</th><th>网卡</th><th>类型</th><th>范围</th></tr></thead>
          <tbody>
            <tr v-for="(a, i) in info.addresses" :key="a.ip + a.iface + i">
              <td>{{ a.ip }}</td>
              <td>{{ a.iface }}</td>
              <td>{{ a.type }}</td>
              <td><span class="ii-badge" :class="scopeClass(a.scope)">{{ a.scope }}</span></td>
            </tr>
          </tbody>
        </table>
        <div v-else class="ii-empty">{{ loading ? '加载中…' : '暂无地址' }}</div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { NetopsIPInfoDetail, NetopsIPQuery } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'

const info = ref<any>(null)
const loading = ref(false)
const elapsed = ref(0)
const error = ref('')
const queryIp = ref('')
const queryRes = ref<any>(null)
const querying = ref(false)
const typeBars = computed(() => {
  const m = new Map<string, number>()
  for (const a of info.value?.addresses || []) m.set(a.scope, (m.get(a.scope) || 0) + 1)
  const list = [...m.entries()].map(([label, count]) => ({ label, count }))
  const max = Math.max(1, ...list.map(x => x.count))
  return list.map(x => ({ ...x, h: Math.max(2, Math.round(70 * x.count / max)) }))
})

// 圆环：dasharray 画弧，rotate 累加角度从 12 点方向顺时针排布
const DONUT_R = 64
const DONUT_C = 2 * Math.PI * DONUT_R
const SCOPE_COLOR: Record<string, string> = { 私有: 'var(--ii-c1)', 公网: 'var(--ii-c2)', 链路本地: 'var(--ii-c3)' }
const scopeSegs = computed(() => {
  const items = typeBars.value.filter(x => x.count > 0)
  const total = items.reduce((s, x) => s + x.count, 0)
  if (!total) return []
  let acc = 0
  return items.map(x => {
    const frac = x.count / total
    const len = frac * DONUT_C
    const gap = items.length > 1 ? Math.min(2.5, len * 0.3) : 0
    const draw = Math.max(len - gap, 0.5)
    const seg = { label: x.label, count: x.count, color: SCOPE_COLOR[x.label] || 'var(--ii-c7)', pct: Math.round(frac * 100), dash: `${draw} ${DONUT_C - draw}`, angle: acc * 360 - 90 }
    acc += frac
    return seg
  })
})
const scopeClass = (s: string) => (s === '私有' ? 'private' : s === '公网' ? 'public' : s === '链路本地' ? 'linklocal' : 'other')

// 地理位置散点：优先公网出口归属，其次任意 IP 查询结果
const geoPoint = computed(() => {
  const g = info.value?.publicGeo || queryRes.value?.geo
  return g && g.lat && g.lon ? g : null
})
const gx = (lon: number) => 42 + (lon + 180) / 360 * 260
const gy = (lat: number) => 16 + (90 - lat) / 180 * 148

async function load() {
  loading.value = true
  error.value = ''
  elapsed.value = 0
  const t0 = Date.now()
  try { info.value = await NetopsIPInfoDetail() } catch (e: any) { error.value = e?.message || String(e) }
  elapsed.value = Math.round((Date.now() - t0) / 100) / 10
  loading.value = false
}
async function query() {
  if (!queryIp.value.trim()) return
  querying.value = true
  try { queryRes.value = await NetopsIPQuery(queryIp.value.trim()) } catch (e: any) { error.value = e?.message || String(e) }
  querying.value = false
}
function exportReport() {
  if (!info.value) return
  const rows = (info.value.addresses || []).map((a: any) => `${a.iface}\t${a.ip}\t${a.type}\t${a.scope}`).join('\n')
  downloadText(`IP信息-${stamp()}.txt`, `主机 ${info.value.hostname} · 主 IP ${info.value.primaryIp} · 公网 ${info.value.publicIp}\n归属 ${JSON.stringify(info.value.publicGeo || {})}\n\n网卡\t地址\t类型\t范围\n${rows}`)
}
onMounted(load)
</script>

<style scoped>
/* 深色海军蓝 + 青绿/紫；浅色主题经 :root[data-theme='light'] 覆盖同一组变量 */
.ii {
  --ii-bg0: #0d1b31;
  --ii-bg1: #0a1424;
  --ii-panel: #10203a;
  --ii-panel2: #16294a;
  --ii-inset: #0b1830;
  --ii-line: rgba(126, 166, 222, 0.16);
  --ii-line2: rgba(126, 166, 222, 0.32);
  --ii-text: #e9f1fc;
  --ii-muted: #92a9ca;
  --ii-cyan: #2dd4bf;
  --ii-cyan2: #22d3ee;
  --ii-purple: #a78bfa;
  --ii-rose: #fb7185;
  --ii-on-accent: #05131f;
  --ii-c1: #2dd4bf;
  --ii-c2: #38bdf8;
  --ii-c3: #fbbf24;
  --ii-c7: #94a3b8;

  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--ii-line);
  border-radius: 12px;
  background: linear-gradient(180deg, var(--ii-bg0), var(--ii-bg1));
  color: var(--ii-text);
  font-size: 12px;
  min-width: 0;
}
:root[data-theme='light'] .ii {
  --ii-bg0: #f5f8fd;
  --ii-bg1: #edf2fa;
  --ii-panel: #ffffff;
  --ii-panel2: #f0f4fb;
  --ii-inset: #f6f9fd;
  --ii-line: rgba(28, 60, 110, 0.14);
  --ii-line2: rgba(28, 60, 110, 0.3);
  --ii-text: #17253d;
  --ii-muted: #52658a;
  --ii-cyan: #0d9488;
  --ii-cyan2: #0891b2;
  --ii-purple: #7c3aed;
  --ii-rose: #e11d48;
  --ii-on-accent: #ffffff;
  --ii-c1: #0d9488;
  --ii-c2: #0284c7;
  --ii-c3: #d97706;
  --ii-c7: #64748b;
}
.ii :is(button, input, select, textarea):focus-visible {
  outline: 2px solid var(--ii-cyan2);
  outline-offset: 2px;
}

/* ── 操作卡 ── */
.ii-ctrl {
  display: flex;
  flex-direction: column;
  gap: 8px;
  border: 1px solid var(--ii-line);
  background: var(--ii-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.ii-row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.ii-inp {
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--ii-line2);
  border-radius: 7px;
  background: var(--ii-panel2);
  color: var(--ii-text);
  font-size: 12px;
  font-family: inherit;
  outline: none;
  min-width: 0;
}
.ii-inp:focus { border-color: var(--ii-cyan2); }
.ii-inp.grow { flex: 1; min-width: 180px; }
.ii-btn {
  height: 28px;
  padding: 0 14px;
  border: 1px solid var(--ii-line2);
  border-radius: 7px;
  background: transparent;
  color: var(--ii-text);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  transition: background-color .15s ease, border-color .15s ease, box-shadow .15s ease;
}
.ii-btn:hover:not(:disabled) { background: var(--ii-panel2); }
.ii-btn:disabled { opacity: .45; cursor: not-allowed; }
.ii-btn.primary {
  background: linear-gradient(135deg, var(--ii-cyan2), var(--ii-cyan));
  border-color: transparent;
  color: var(--ii-on-accent);
  font-weight: 700;
}
.ii-btn.primary:hover:not(:disabled) { box-shadow: 0 0 14px color-mix(in srgb, var(--ii-cyan2) 45%, transparent); }
.ii-err {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin: 0;
  padding: 7px 10px;
  border-radius: 8px;
  font-size: 12px;
  color: var(--ii-rose);
  background: color-mix(in srgb, var(--ii-rose) 10%, transparent);
  border: 1px solid color-mix(in srgb, var(--ii-rose) 35%, transparent);
}

/* ── KPI ── */
.ii-kpis { display: grid; grid-template-columns: repeat(auto-fit, minmax(140px, 1fr)); gap: 8px; }
.ii-kpi {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 10px 12px;
  border: 1px solid var(--ii-line);
  border-radius: 10px;
  background: var(--ii-panel);
  min-width: 0;
}
.ii-kpi span { font-size: 11px; color: var(--ii-muted); }
.ii-kpi b { font-size: 17px; font-family: var(--font-mono, monospace); line-height: 1.2; }
.ii-kpi b.sm { font-size: 13px; word-break: break-all; }
.ii-kpi.cyan { border-left: 3px solid var(--ii-cyan); }
.ii-kpi.blue { border-left: 3px solid var(--ii-c2); }

/* ── 面板 ── */
.ii-mid { display: grid; grid-template-columns: 1fr 1.2fr 1fr; gap: 10px; align-items: stretch; }
.ii-panel {
  display: flex;
  flex-direction: column;
  min-width: 0;
  border: 1px solid var(--ii-line);
  background: var(--ii-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.ii-sec {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 8px;
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 1px;
  text-transform: uppercase;
  color: var(--ii-muted);
}
.ii-count {
  margin-left: auto;
  padding: 1px 7px;
  border-radius: 999px;
  font-family: var(--font-mono, monospace);
  font-size: 10px;
  color: var(--ii-cyan2);
  background: color-mix(in srgb, var(--ii-cyan2) 12%, transparent);
}
.ii-empty {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  min-height: 72px;
  padding: 16px;
  color: var(--ii-muted);
  font-size: 12px;
}

/* ── 圆环 ── */
.ii-donut-wrap { flex: 1; display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 12px; }
.ii-donut { flex: none; width: 176px; height: 176px; }
.ii-donut-track { fill: none; stroke: color-mix(in srgb, var(--ii-c7) 25%, transparent); stroke-width: 18; }
.ii-donut-seg { fill: none; stroke-width: 18; }
.ii-donut-num { fill: var(--ii-text); font-family: var(--font-mono, monospace); font-size: 26px; font-weight: 700; }
.ii-donut-cap { fill: var(--ii-muted); font-size: 10px; }
.ii-legend { flex: 1; min-width: 118px; list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 5px; }
.ii-legend li { display: flex; align-items: center; gap: 6px; font-size: 11px; color: var(--ii-muted); }
.ii-legend i { flex: none; width: 8px; height: 8px; border-radius: 2px; }
.ii-legend b { margin-left: auto; font-family: var(--font-mono, monospace); color: var(--ii-text); }
.ii-legend small { font-family: var(--font-mono, monospace); font-size: 10px; }

/* ── 公网出口 ── */
.ii-pub-ip { font-size: 22px; font-weight: 800; font-family: var(--font-mono, monospace); color: var(--ii-cyan); line-height: 1.25; word-break: break-all; }
.ii-pub-meta { display: flex; flex-direction: column; gap: 2px; margin: 6px 0 8px; font-size: 11px; color: var(--ii-muted); word-break: break-all; }
.ii-pub-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 6px; margin-top: 8px; }
.ii-pub-grid div {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 6px 8px;
  border-radius: 8px;
  background: var(--ii-panel2);
  border: 1px solid var(--ii-line);
  min-width: 0;
}
.ii-pub-grid em { font-style: normal; font-size: 10px; color: var(--ii-muted); }
.ii-pub-grid b { font-size: 12px; font-family: var(--font-mono, monospace); word-break: break-all; }

/* ── 地理位置散点 ── */
.ii-chart { display: block; width: 100%; height: auto; }
.ii-grid-line { stroke: var(--ii-line); stroke-width: 1; stroke-dasharray: 3 4; }
.ii-grid-line.zero { stroke: var(--ii-line2); stroke-dasharray: none; }
.ii-tick { fill: var(--ii-muted); font-family: var(--font-mono, monospace); font-size: 9px; }

/* ── 查询结果 ── */
.ii-qres { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; margin-top: 8px; }
.ii-qres b { font-family: var(--font-mono, monospace); font-size: 16px; }
.ii-qres span { color: var(--ii-muted); font-size: 12px; }
.ii-qres small { color: var(--ii-muted); font-family: var(--font-mono, monospace); }
.ii-tag {
  padding: 2px 8px;
  border-radius: 999px;
  font-size: 11px;
  color: var(--ii-c2);
  background: color-mix(in srgb, var(--ii-c2) 15%, transparent);
}
.ii-tag.priv { color: var(--ii-cyan); background: color-mix(in srgb, var(--ii-cyan) 15%, transparent); }

/* ── 表格 ── */
.ii-scroll { max-height: 340px; overflow: auto; }
.ii-tbl { width: 100%; border-collapse: collapse; font-size: 12px; }
.ii-tbl th, .ii-tbl td {
  text-align: left;
  padding: 6px 8px;
  border-bottom: 1px solid var(--ii-line);
  font-family: var(--font-mono, monospace);
  vertical-align: top;
}
.ii-tbl th {
  color: var(--ii-muted);
  font-weight: 600;
  position: sticky;
  top: 0;
  background: var(--ii-panel);
  z-index: 1;
}
.ii-badge {
  font-size: 10px;
  padding: 1px 6px;
  border-radius: 4px;
  background: var(--ii-panel2);
  border: 1px solid var(--ii-line);
  white-space: nowrap;
}
.ii-badge.private { color: var(--ii-c1); }
.ii-badge.public { color: var(--ii-c2); }
.ii-badge.linklocal { color: var(--ii-c3); }
.ii-badge.other { color: var(--ii-muted); }

/* ── 响应式 ── */
@media (max-width: 1100px) {
  .ii-mid { grid-template-columns: 1fr; }
  .ii-kpis { grid-template-columns: 1fr 1fr; }
}
@media (max-width: 640px) {
  .ii-kpis { grid-template-columns: 1fr; }
  .ii-pub-grid { grid-template-columns: 1fr; }
}

@media (prefers-reduced-motion: reduce) {
  .ii *, .ii *::before, .ii *::after {
    animation-duration: .01ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: .01ms !important;
  }
}
</style>