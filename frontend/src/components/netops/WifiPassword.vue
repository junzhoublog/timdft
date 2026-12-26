<template>
  <div class="wp">
    <!-- 参数卡：操作 -->
    <section class="wp-ctrl">
      <div class="wp-sec">操作</div>
      <div class="wp-row">
        <button type="button" class="wp-btn primary" :disabled="loading" @click="load">{{ loading ? '读取中…' : '查看已保存密码' }}</button>
        <button type="button" class="wp-btn" :disabled="!rows.length" @click="exportReport">导出</button>
      </div>
      <p v-if="error" class="wp-err" role="alert"><span aria-hidden="true">⚠</span>{{ error }}</p>
      <p class="wp-tip">读取密钥可能需要管理员权限；开放网络无密码。仅读取本机已保存配置，属敏感信息，请勿外传。</p>
    </section>

    <!-- 两列：认证方式 / 读取状态 -->
    <div class="wp-mid">
      <section class="wp-panel">
        <div class="wp-sec">认证方式</div>
        <div v-if="authSegs.length" class="wp-donut-wrap">
          <svg class="wp-donut" width="176" height="176" viewBox="0 0 176 176" role="img" :aria-label="`认证方式分布，共 ${rows.length} 个配置`">
            <circle class="wp-donut-track" cx="88" cy="88" r="64" />
            <circle v-for="s in authSegs" :key="s.label" class="wp-donut-seg" cx="88" cy="88" r="64" :style="{ stroke: s.color }" :stroke-dasharray="s.dash" :transform="`rotate(${s.angle} 88 88)`" />
            <text class="wp-donut-num" x="88" y="86" text-anchor="middle">{{ rows.length }}</text>
            <text class="wp-donut-cap" x="88" y="103" text-anchor="middle">配置数</text>
          </svg>
          <ul class="wp-legend">
            <li v-for="s in authSegs" :key="s.label"><i :style="{ background: s.color }" aria-hidden="true"></i>{{ s.label }}<b>{{ s.count }}</b><small>{{ s.pct }}%</small></li>
          </ul>
        </div>
        <div v-else class="wp-empty">{{ loading ? '读取中…' : '暂无统计' }}</div>
      </section>

      <section class="wp-panel">
        <div class="wp-sec">读取状态</div>
        <div v-if="statusSegs.length" class="wp-donut-wrap">
          <svg class="wp-donut" width="176" height="176" viewBox="0 0 176 176" role="img" :aria-label="`读取状态：有密钥 ${withKey}，开放/无密码 ${rows.length - withKey}`">
            <circle class="wp-donut-track" cx="88" cy="88" r="64" />
            <circle v-for="s in statusSegs" :key="s.label" class="wp-donut-seg" cx="88" cy="88" r="64" :style="{ stroke: s.color }" :stroke-dasharray="s.dash" :transform="`rotate(${s.angle} 88 88)`" />
            <text class="wp-donut-num" x="88" y="86" text-anchor="middle">{{ rows.length }}</text>
            <text class="wp-donut-cap" x="88" y="103" text-anchor="middle">配置数</text>
          </svg>
          <ul class="wp-legend">
            <li v-for="s in statusSegs" :key="s.label"><i :style="{ background: s.color }" aria-hidden="true"></i>{{ s.label }}<b>{{ s.count }}</b><small>{{ s.pct }}%</small></li>
          </ul>
        </div>
        <div v-else class="wp-empty">{{ loading ? '读取中…' : '暂无统计' }}</div>
      </section>
    </div>

    <!-- 配置列表 -->
    <section class="wp-panel">
      <div class="wp-sec">配置列表<span class="wp-count">{{ rows.length }}</span></div>
      <div class="wp-scroll">
        <table v-if="rows.length" class="wp-tbl">
          <thead><tr><th>SSID</th><th>认证</th><th>密码</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="(r, i) in rows" :key="r.ssid + i">
              <td>{{ r.ssid }}</td>
              <td>{{ r.auth || '—' }}</td>
              <td class="pw">{{ r.password ? (shown[i] ? r.password : '••••••••') : '（开放/无密码）' }}</td>
              <td>
                <div class="wp-ops">
                  <button v-if="r.password" type="button" class="wp-btn sm" @click="shown[i] = !shown[i]">{{ shown[i] ? '隐藏' : '显示' }}</button>
                  <button v-if="r.password" type="button" class="wp-btn sm" @click="copy(r.password)">复制密码</button>
                  <button type="button" class="wp-btn sm" @click="copy(r.ssid)">复制 SSID</button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
        <div v-else class="wp-empty">{{ loading ? '读取中…' : '点击「查看已保存密码」' }}</div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NetopsWifiAllProfiles } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'

const rows = ref<any[]>([])
const shown = ref<Record<number, boolean>>({})
const loading = ref(false)
const error = ref('')
const withKey = computed(() => rows.value.filter(r => r.password).length)
const authBars = computed(() => {
  const m = new Map<string, number>()
  for (const r of rows.value) {
    const a = r.auth || '未知'
    m.set(a, (m.get(a) || 0) + 1)
  }
  const list = [...m.entries()].map(([label, count]) => ({ label: label.length > 8 ? label.slice(0, 8) : label, count })).slice(0, 4)
  const max = Math.max(1, ...list.map(x => x.count))
  return list.map(x => ({ ...x, h: Math.max(2, Math.round(70 * x.count / max)) }))
})

// 圆环：dasharray 画弧，rotate 累加角度从 12 点方向顺时针排布
const DONUT_R = 64
const DONUT_C = 2 * Math.PI * DONUT_R
function mkSegs(list: { label: string; count: number; color: string }[]) {
  const items = list.filter(x => x.count > 0)
  const total = items.reduce((s, x) => s + x.count, 0)
  if (!total) return []
  let acc = 0
  return items.map(x => {
    const frac = x.count / total
    const len = frac * DONUT_C
    const gap = items.length > 1 ? Math.min(2.5, len * 0.3) : 0
    const draw = Math.max(len - gap, 0.5)
    const seg = { ...x, pct: Math.round(frac * 100), dash: `${draw} ${DONUT_C - draw}`, angle: acc * 360 - 90 }
    acc += frac
    return seg
  })
}
const AUTH_COLORS = ['var(--wp-c1)', 'var(--wp-c2)', 'var(--wp-c3)', 'var(--wp-c4)', 'var(--wp-c5)', 'var(--wp-c7)']
const authSegs = computed(() => mkSegs(authBars.value.map((x, i) => ({ label: x.label, count: x.count, color: AUTH_COLORS[i % AUTH_COLORS.length] }))))
const statusSegs = computed(() => mkSegs([
  { label: '有密钥', count: withKey.value, color: 'var(--wp-c6)' },
  { label: '开放/无密码', count: rows.value.length - withKey.value, color: 'var(--wp-c7)' },
]))

async function load() {
  loading.value = true
  error.value = ''
  shown.value = {}
  try { rows.value = await NetopsWifiAllProfiles() } catch (e: any) { error.value = e?.message || String(e) }
  loading.value = false
}
async function copy(t: string) { try { await navigator.clipboard.writeText(t) } catch { /* ignore */ } }
function exportReport() {
  downloadText(`WiFi密码-${stamp()}.txt`, rows.value.map(r => `${r.ssid}\t${r.auth}\t${r.password || '(无)'}`).join('\n'))
}
</script>

<style scoped>
/* 深色海军蓝 + 青绿/紫；浅色主题经 :root[data-theme='light'] 覆盖同一组变量 */
.wp {
  --wp-bg0: #0d1b31;
  --wp-bg1: #0a1424;
  --wp-panel: #10203a;
  --wp-panel2: #16294a;
  --wp-inset: #0b1830;
  --wp-line: rgba(126, 166, 222, 0.16);
  --wp-line2: rgba(126, 166, 222, 0.32);
  --wp-text: #e9f1fc;
  --wp-muted: #92a9ca;
  --wp-cyan: #2dd4bf;
  --wp-cyan2: #22d3ee;
  --wp-purple: #a78bfa;
  --wp-rose: #fb7185;
  --wp-on-accent: #05131f;
  --wp-c1: #2dd4bf;
  --wp-c2: #38bdf8;
  --wp-c3: #fbbf24;
  --wp-c4: #fb923c;
  --wp-c5: #a78bfa;
  --wp-c6: #34d399;
  --wp-c7: #94a3b8;

  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--wp-line);
  border-radius: 12px;
  background: linear-gradient(180deg, var(--wp-bg0), var(--wp-bg1));
  color: var(--wp-text);
  font-size: 12px;
  min-width: 0;
}
:root[data-theme='light'] .wp {
  --wp-bg0: #f5f8fd;
  --wp-bg1: #edf2fa;
  --wp-panel: #ffffff;
  --wp-panel2: #f0f4fb;
  --wp-inset: #f6f9fd;
  --wp-line: rgba(28, 60, 110, 0.14);
  --wp-line2: rgba(28, 60, 110, 0.3);
  --wp-text: #17253d;
  --wp-muted: #52658a;
  --wp-cyan: #0d9488;
  --wp-cyan2: #0891b2;
  --wp-purple: #7c3aed;
  --wp-rose: #e11d48;
  --wp-on-accent: #ffffff;
  --wp-c1: #0d9488;
  --wp-c2: #0284c7;
  --wp-c3: #d97706;
  --wp-c4: #ea580c;
  --wp-c5: #7c3aed;
  --wp-c6: #059669;
  --wp-c7: #64748b;
}
.wp :is(button, input, select, textarea):focus-visible {
  outline: 2px solid var(--wp-cyan2);
  outline-offset: 2px;
}

/* ── 参数卡 ── */
.wp-ctrl {
  display: flex;
  flex-direction: column;
  gap: 8px;
  border: 1px solid var(--wp-line);
  background: var(--wp-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.wp-row { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.wp-btn {
  height: 28px;
  padding: 0 14px;
  border: 1px solid var(--wp-line2);
  border-radius: 7px;
  background: transparent;
  color: var(--wp-text);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  transition: background-color .15s ease, border-color .15s ease, box-shadow .15s ease;
}
.wp-btn:hover:not(:disabled) { background: var(--wp-panel2); }
.wp-btn:disabled { opacity: .45; cursor: not-allowed; }
.wp-btn.primary {
  background: linear-gradient(135deg, var(--wp-cyan2), var(--wp-cyan));
  border-color: transparent;
  color: var(--wp-on-accent);
  font-weight: 700;
}
.wp-btn.primary:hover:not(:disabled) { box-shadow: 0 0 14px color-mix(in srgb, var(--wp-cyan2) 45%, transparent); }
.wp-btn.sm { height: 24px; padding: 0 8px; font-size: 11px; }
.wp-err {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin: 0;
  padding: 7px 10px;
  border-radius: 8px;
  font-size: 12px;
  color: var(--wp-rose);
  background: color-mix(in srgb, var(--wp-rose) 10%, transparent);
  border: 1px solid color-mix(in srgb, var(--wp-rose) 35%, transparent);
}
.wp-tip { margin: 0; font-size: 11px; color: var(--wp-muted); }

/* ── 面板 ── */
.wp-mid { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; align-items: stretch; }
.wp-panel {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
  border: 1px solid var(--wp-line);
  background: var(--wp-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.wp-sec {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 1px;
  text-transform: uppercase;
  color: var(--wp-muted);
}
.wp-count {
  margin-left: auto;
  padding: 1px 7px;
  border-radius: 999px;
  font-family: var(--font-mono, monospace);
  font-size: 10px;
  color: var(--wp-cyan2);
  background: color-mix(in srgb, var(--wp-cyan2) 12%, transparent);
}
.wp-empty {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  min-height: 72px;
  padding: 16px;
  color: var(--wp-muted);
  font-size: 12px;
}

/* ── 圆环 ── */
.wp-donut-wrap { flex: 1; display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 12px; }
.wp-donut { flex: none; width: 176px; height: 176px; }
.wp-donut-track { fill: none; stroke: color-mix(in srgb, var(--wp-c7) 25%, transparent); stroke-width: 18; }
.wp-donut-seg { fill: none; stroke-width: 18; }
.wp-donut-num { fill: var(--wp-text); font-family: var(--font-mono, monospace); font-size: 26px; font-weight: 700; }
.wp-donut-cap { fill: var(--wp-muted); font-size: 10px; }
.wp-legend { flex: 1; min-width: 118px; list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 5px; }
.wp-legend li { display: flex; align-items: center; gap: 6px; font-size: 11px; color: var(--wp-muted); }
.wp-legend i { flex: none; width: 8px; height: 8px; border-radius: 2px; }
.wp-legend b { margin-left: auto; font-family: var(--font-mono, monospace); color: var(--wp-text); }
.wp-legend small { font-family: var(--font-mono, monospace); font-size: 10px; }

/* ── 表格 ── */
.wp-scroll { max-height: 380px; overflow: auto; }
.wp-tbl { width: 100%; border-collapse: collapse; font-size: 12px; }
.wp-tbl th, .wp-tbl td {
  text-align: left;
  padding: 6px 8px;
  border-bottom: 1px solid var(--wp-line);
  vertical-align: top;
}
.wp-tbl th {
  color: var(--wp-muted);
  font-weight: 600;
  position: sticky;
  top: 0;
  background: var(--wp-panel);
  z-index: 1;
}
.wp-tbl td.pw { font-family: var(--font-mono, monospace); letter-spacing: .5px; word-break: break-all; }
.wp-ops { display: flex; flex-wrap: wrap; gap: 4px; }

/* ── 响应式 ── */
@media (max-width: 900px) {
  .wp-mid { grid-template-columns: 1fr; }
}

@media (prefers-reduced-motion: reduce) {
  .wp *, .wp *::before, .wp *::after {
    animation-duration: .01ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: .01ms !important;
  }
}
</style>