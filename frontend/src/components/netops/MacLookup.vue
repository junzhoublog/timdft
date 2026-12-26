<template>
  <div class="ml">
    <!-- 参数卡：查询 / 转换 -->
    <section class="ml-ctrl">
      <div class="ml-sec">查询 / 转换</div>
      <div class="ml-row">
        <input v-model="mac" class="ml-inp grow" placeholder="AA:BB:CC:DD:EE:FF 或 AABBCCDDEEFF" aria-label="MAC 地址" @keyup.enter="query" />
        <button type="button" class="ml-btn primary" :disabled="querying" @click="query">查询厂商</button>
        <button type="button" class="ml-btn" :disabled="!res" @click="convert">格式转换</button>
        <button type="button" class="ml-btn" :disabled="arpLoading" @click="loadArp">{{ arpLoading ? '读取中…' : '查看 ARP' }}</button>
        <button type="button" class="ml-btn" :disabled="!res && !arp.length" @click="exportReport">导出</button>
        <button type="button" class="ml-btn" @click="clear">清除</button>
      </div>
      <p v-if="error" class="ml-err" role="alert"><span aria-hidden="true">⚠</span>{{ error }}</p>
    </section>

    <!-- 三列：厂商结果 / 格式一览 / ARP 厂商分布 -->
    <div class="ml-mid">
      <section class="ml-panel vendor" :class="{ hit: res && !res.error && res.vendor && res.vendor !== '未识别' }">
        <div class="ml-sec">厂商结果</div>
        <template v-if="res">
          <p v-if="res.error" class="ml-err" role="alert"><span aria-hidden="true">⚠</span>{{ res.error }}</p>
          <div v-else class="ml-vbody">
            <div class="ml-vname">{{ res.vendor }}</div>
            <div class="ml-vmeta">
              <span>MAC {{ res.mac }}</span>
              <span>OUI {{ res.oui }}</span>
              <span class="src">{{ res.source }}</span>
            </div>
            <div class="ml-oui" aria-label="前 3 字节为厂商 OUI">
              <i v-for="n in 6" :key="n" :class="{ on: n <= 3 }"></i>
            </div>
            <div class="ml-oui-hint">前 3 字节 = 厂商 OUI · 后 3 字节 = 设备序列</div>
          </div>
        </template>
        <div v-else class="ml-empty">输入 MAC 后查询厂商</div>
      </section>

      <section class="ml-panel">
        <div class="ml-sec">格式一览</div>
        <div v-if="res && !res.error" class="ml-fmts">
          <div><em>冒号</em><b>{{ res.colon }}</b></div>
          <div><em>横线</em><b>{{ res.hyphen }}</b></div>
          <div><em>点分</em><b>{{ res.dot }}</b></div>
          <div><em>无分隔</em><b>{{ res.plain }}</b></div>
        </div>
        <div v-else class="ml-empty">转换后显示四种格式</div>
      </section>

      <section class="ml-panel">
        <div class="ml-sec">ARP 厂商分布</div>
        <div v-if="vendorSegs.length" class="ml-donut-wrap">
          <svg class="ml-donut" width="176" height="176" viewBox="0 0 176 176" role="img" :aria-label="`ARP 厂商分布，共 ${arp.length} 条`">
            <circle class="ml-donut-track" cx="88" cy="88" r="64" />
            <circle v-for="s in vendorSegs" :key="s.label" class="ml-donut-seg" cx="88" cy="88" r="64" :style="{ stroke: s.color }" :stroke-dasharray="s.dash" :transform="`rotate(${s.angle} 88 88)`" />
            <text class="ml-donut-num" x="88" y="86" text-anchor="middle">{{ arp.length }}</text>
            <text class="ml-donut-cap" x="88" y="103" text-anchor="middle">ARP 条目</text>
          </svg>
          <ul class="ml-legend">
            <li v-for="s in vendorSegs" :key="s.label"><i :style="{ background: s.color }" aria-hidden="true"></i>{{ s.label }}<b>{{ s.count }}</b><small>{{ s.pct }}%</small></li>
          </ul>
        </div>
        <div v-else class="ml-empty">{{ arpLoading ? '读取 ARP…' : '点击「查看 ARP」生成分布' }}</div>
      </section>
    </div>

    <!-- ARP 表 -->
    <section class="ml-panel">
      <div class="ml-sec">ARP 表<span class="ml-count">{{ arp.length }} 条</span></div>
      <div class="ml-scroll">
        <table v-if="arp.length" class="ml-tbl">
          <thead><tr><th>IP</th><th>MAC</th><th>类型</th><th>厂商</th></tr></thead>
          <tbody>
            <tr v-for="(r, i) in arp" :key="r.ip + r.mac + i">
              <td>{{ r.ip }}</td>
              <td>{{ r.mac }}</td>
              <td>{{ r.state || '—' }}</td>
              <td>{{ r.vendor || '未识别' }}</td>
            </tr>
          </tbody>
        </table>
        <div v-else class="ml-empty">{{ arpLoading ? '读取 ARP…' : '尚未加载 ARP 表' }}</div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NetopsMacQuery, NetopsMacArp } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'

const mac = ref('')
const res = ref<any>(null)
const arp = ref<any[]>([])
const arpLoading = ref(false)
const querying = ref(false)
const error = ref('')
const vendorBars = computed(() => {
  const m = new Map<string, number>()
  for (const r of arp.value) {
    const v = r.vendor || '未识别'
    m.set(v, (m.get(v) || 0) + 1)
  }
  const list = [...m.entries()].map(([label, count]) => ({ label: label.length > 6 ? label.slice(0, 6) : label, count })).sort((a, b) => b.count - a.count).slice(0, 6)
  const max = Math.max(1, ...list.map(x => x.count))
  return list.map(x => ({ ...x, h: Math.max(2, Math.round(70 * x.count / max)) }))
})

// 圆环：dasharray 画弧，rotate 累加角度从 12 点方向顺时针排布
const DONUT_R = 64
const DONUT_C = 2 * Math.PI * DONUT_R
const VENDOR_COLORS = ['var(--ml-c1)', 'var(--ml-c2)', 'var(--ml-c3)', 'var(--ml-c4)', 'var(--ml-c5)', 'var(--ml-c6)', 'var(--ml-c7)', 'var(--ml-c8)']
const vendorSegs = computed(() => {
  const items = vendorBars.value.filter(x => x.count > 0)
  const total = items.reduce((s, x) => s + x.count, 0)
  if (!total) return []
  let acc = 0
  return items.map((x, i) => {
    const frac = x.count / total
    const len = frac * DONUT_C
    const gap = items.length > 1 ? Math.min(2.5, len * 0.3) : 0
    const draw = Math.max(len - gap, 0.5)
    const seg = { label: x.label, count: x.count, color: VENDOR_COLORS[i % VENDOR_COLORS.length], pct: Math.round(frac * 100), dash: `${draw} ${DONUT_C - draw}`, angle: acc * 360 - 90 }
    acc += frac
    return seg
  })
})

async function query() {
  error.value = ''
  querying.value = true
  try { res.value = await NetopsMacQuery(mac.value.trim()) } catch (e: any) { error.value = e?.message || String(e) }
  querying.value = false
}
function convert() { if (!res.value) query() }
async function loadArp() {
  arpLoading.value = true
  try { arp.value = await NetopsMacArp() } catch (e: any) { error.value = e?.message || String(e) }
  arpLoading.value = false
}
function clear() { res.value = null; arp.value = []; mac.value = ''; error.value = '' }
function exportReport() {
  const rows = arp.value.map(r => `${r.ip}\t${r.mac}\t${r.state}\t${r.vendor}`).join('\n')
  downloadText(`MAC地址-${stamp()}.txt`, `${res.value ? `厂商 ${res.value.vendor} · OUI ${res.value.oui}\n格式 colon=${res.value.colon} hyphen=${res.value.hyphen} dot=${res.value.dot} plain=${res.value.plain}\n` : ''}\nARP ${arp.value.length} 条\nIP\tMAC\t类型\t厂商\n${rows}`)
}
</script>

<style scoped>
/* 深色海军蓝 + 青绿/紫；浅色主题经 :root[data-theme='light'] 覆盖同一组变量 */
.ml {
  --ml-bg0: #0d1b31;
  --ml-bg1: #0a1424;
  --ml-panel: #10203a;
  --ml-panel2: #16294a;
  --ml-inset: #0b1830;
  --ml-line: rgba(126, 166, 222, 0.16);
  --ml-line2: rgba(126, 166, 222, 0.32);
  --ml-text: #e9f1fc;
  --ml-muted: #92a9ca;
  --ml-cyan: #2dd4bf;
  --ml-cyan2: #22d3ee;
  --ml-purple: #a78bfa;
  --ml-rose: #fb7185;
  --ml-on-accent: #05131f;
  --ml-c1: #2dd4bf;
  --ml-c2: #38bdf8;
  --ml-c3: #fbbf24;
  --ml-c4: #fb923c;
  --ml-c5: #a78bfa;
  --ml-c6: #34d399;
  --ml-c7: #94a3b8;
  --ml-c8: #fb7185;

  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--ml-line);
  border-radius: 12px;
  background: linear-gradient(180deg, var(--ml-bg0), var(--ml-bg1));
  color: var(--ml-text);
  font-size: 12px;
  min-width: 0;
}
:root[data-theme='light'] .ml {
  --ml-bg0: #f5f8fd;
  --ml-bg1: #edf2fa;
  --ml-panel: #ffffff;
  --ml-panel2: #f0f4fb;
  --ml-inset: #f6f9fd;
  --ml-line: rgba(28, 60, 110, 0.14);
  --ml-line2: rgba(28, 60, 110, 0.3);
  --ml-text: #17253d;
  --ml-muted: #52658a;
  --ml-cyan: #0d9488;
  --ml-cyan2: #0891b2;
  --ml-purple: #7c3aed;
  --ml-rose: #e11d48;
  --ml-on-accent: #ffffff;
  --ml-c1: #0d9488;
  --ml-c2: #0284c7;
  --ml-c3: #d97706;
  --ml-c4: #ea580c;
  --ml-c5: #7c3aed;
  --ml-c6: #059669;
  --ml-c7: #64748b;
  --ml-c8: #e11d48;
}
.ml :is(button, input, select, textarea):focus-visible {
  outline: 2px solid var(--ml-cyan2);
  outline-offset: 2px;
}

/* ── 参数卡 ── */
.ml-ctrl {
  display: flex;
  flex-direction: column;
  gap: 8px;
  border: 1px solid var(--ml-line);
  background: var(--ml-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.ml-row { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.ml-inp {
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--ml-line2);
  border-radius: 7px;
  background: var(--ml-panel2);
  color: var(--ml-text);
  font-size: 12px;
  font-family: inherit;
  outline: none;
  min-width: 0;
}
.ml-inp:focus { border-color: var(--ml-cyan2); }
.ml-inp.grow { flex: 1; min-width: 200px; }
.ml-btn {
  height: 28px;
  padding: 0 14px;
  border: 1px solid var(--ml-line2);
  border-radius: 7px;
  background: transparent;
  color: var(--ml-text);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  transition: background-color .15s ease, border-color .15s ease, box-shadow .15s ease;
}
.ml-btn:hover:not(:disabled) { background: var(--ml-panel2); }
.ml-btn:disabled { opacity: .45; cursor: not-allowed; }
.ml-btn.primary {
  background: linear-gradient(135deg, var(--ml-cyan2), var(--ml-cyan));
  border-color: transparent;
  color: var(--ml-on-accent);
  font-weight: 700;
}
.ml-btn.primary:hover:not(:disabled) { box-shadow: 0 0 14px color-mix(in srgb, var(--ml-cyan2) 45%, transparent); }
.ml-err {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin: 0;
  padding: 7px 10px;
  border-radius: 8px;
  font-size: 12px;
  color: var(--ml-rose);
  background: color-mix(in srgb, var(--ml-rose) 10%, transparent);
  border: 1px solid color-mix(in srgb, var(--ml-rose) 35%, transparent);
}

/* ── 面板 ── */
.ml-mid { display: grid; grid-template-columns: 1.2fr 1fr 1fr; gap: 10px; align-items: stretch; }
.ml-panel {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
  border: 1px solid var(--ml-line);
  background: var(--ml-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.ml-sec {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 1px;
  text-transform: uppercase;
  color: var(--ml-muted);
}
.ml-count {
  margin-left: auto;
  padding: 1px 7px;
  border-radius: 999px;
  font-family: var(--font-mono, monospace);
  font-size: 10px;
  color: var(--ml-cyan2);
  background: color-mix(in srgb, var(--ml-cyan2) 12%, transparent);
}
.ml-empty {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  min-height: 72px;
  padding: 16px;
  color: var(--ml-muted);
  font-size: 12px;
}

/* ── 厂商结果 ── */
.ml-panel.vendor.hit { border-left: 3px solid var(--ml-cyan); }
.ml-vbody { display: flex; flex-direction: column; gap: 8px; flex: 1; }
.ml-vname { font-size: 20px; font-weight: 800; color: var(--ml-cyan); word-break: break-all; line-height: 1.3; }
.ml-vmeta { display: flex; flex-wrap: wrap; gap: 10px; font-size: 12px; font-family: var(--font-mono, monospace); color: var(--ml-muted); }
.ml-vmeta .src { color: var(--ml-c2); }
.ml-oui { display: flex; gap: 4px; }
.ml-oui i {
  width: 28px;
  height: 10px;
  border-radius: 2px;
  background: var(--ml-panel2);
  border: 1px solid var(--ml-line);
}
.ml-oui i.on { background: var(--ml-cyan); border-color: var(--ml-cyan); }
.ml-oui-hint { font-size: 11px; color: var(--ml-muted); }

/* ── 格式一览 ── */
.ml-fmts { display: flex; flex-direction: column; gap: 6px; flex: 1; }
.ml-fmts div {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border-radius: 8px;
  background: var(--ml-panel2);
  border: 1px solid var(--ml-line);
}
.ml-fmts em { font-style: normal; font-size: 11px; color: var(--ml-muted); flex: none; }
.ml-fmts b { font-family: var(--font-mono, monospace); font-size: 12px; word-break: break-all; text-align: right; }

/* ── 圆环 ── */
.ml-donut-wrap { flex: 1; display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 12px; }
.ml-donut { flex: none; width: 176px; height: 176px; }
.ml-donut-track { fill: none; stroke: color-mix(in srgb, var(--ml-c7) 25%, transparent); stroke-width: 18; }
.ml-donut-seg { fill: none; stroke-width: 18; }
.ml-donut-num { fill: var(--ml-text); font-family: var(--font-mono, monospace); font-size: 26px; font-weight: 700; }
.ml-donut-cap { fill: var(--ml-muted); font-size: 10px; }
.ml-legend { flex: 1; min-width: 118px; list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 5px; }
.ml-legend li { display: flex; align-items: center; gap: 6px; font-size: 11px; color: var(--ml-muted); }
.ml-legend i { flex: none; width: 8px; height: 8px; border-radius: 2px; }
.ml-legend b { margin-left: auto; font-family: var(--font-mono, monospace); color: var(--ml-text); }
.ml-legend small { font-family: var(--font-mono, monospace); font-size: 10px; }

/* ── 表格 ── */
.ml-scroll { max-height: 340px; overflow: auto; }
.ml-tbl { width: 100%; border-collapse: collapse; font-size: 12px; }
.ml-tbl th, .ml-tbl td {
  text-align: left;
  padding: 6px 8px;
  border-bottom: 1px solid var(--ml-line);
  font-family: var(--font-mono, monospace);
  vertical-align: top;
}
.ml-tbl th {
  color: var(--ml-muted);
  font-weight: 600;
  position: sticky;
  top: 0;
  background: var(--ml-panel);
  z-index: 1;
}

/* ── 响应式 ── */
@media (max-width: 1100px) {
  .ml-mid { grid-template-columns: 1fr; }
}

@media (prefers-reduced-motion: reduce) {
  .ml *, .ml *::before, .ml *::after {
    animation-duration: .01ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: .01ms !important;
  }
}
</style>