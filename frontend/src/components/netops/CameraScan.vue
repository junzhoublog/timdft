<template>
  <div class="ca">
    <!-- 参数卡 -->
    <section class="ca-ctrl">
      <div class="ca-row">
        <label>网段<input v-model="target" class="ca-inp grow" placeholder="192.168.1.0/24（组播模式可不填）" :disabled="loading || mode === 'multicast'" @keyup.enter="run" /></label>
        <label>模式
          <select v-model="mode" class="ca-inp sel" :disabled="loading">
            <option value="multicast">组播发现</option>
            <option value="fast">快速（常用端口）</option>
            <option value="deep">深度（无凭证指纹）</option>
          </select>
        </label>
        <label>线程<input v-model.number="concurrency" type="number" min="1" max="256" class="ca-inp num" :disabled="loading || mode === 'multicast'" /></label>
        <label>超时<input v-model.number="timeout" type="number" min="100" max="10000" step="100" class="ca-inp num" :disabled="loading" /><span class="ca-unit">ms</span></label>
        <span class="ca-actions">
          <button type="button" class="ca-btn" :disabled="loading" @click="clear">清空</button>
          <button type="button" class="ca-btn" :disabled="!result" @click="exportReport">导出</button>
          <button type="button" class="ca-btn primary" :disabled="loading" @click="run">{{ loading ? '扫描中…' : '开始扫描' }}</button>
        </span>
      </div>
      <p class="ca-hint">网段 {{ target.trim() || '组播发现' }} · {{ modeLabel }}<template v-if="subnetHint"> · {{ subnetHint }}</template></p>
      <p v-if="mode === 'deep'" class="ca-tip">深度模式会读取公开登录页、认证挑战和 RTSP 协商响应；不会尝试账号、密码或修改设备配置。厂商操控 / 改密 / 批量升级属高风险写操作，需在设备侧逐台授权后另行执行。</p>
      <p v-if="error" class="ca-err" role="alert"><span aria-hidden="true">⚠</span>{{ error }}</p>
    </section>

    <!-- 进度条（一次性扫描：进行中为流动指示，完成后满格） -->
    <section class="ca-prog-sec">
      <div class="ca-prog" role="progressbar" aria-label="扫描进度" :aria-valuenow="loading ? undefined : result ? 100 : 0" aria-valuemin="0" aria-valuemax="100">
        <i :class="{ live: loading }" :style="{ width: loading || result ? '100%' : '0%' }"></i>
      </div>
    </section>

    <!-- KPI -->
    <section class="ca-kpis">
      <div class="ca-kpi"><span>发现</span><b class="ok">{{ d?.found ?? 0 }}</b></div>
      <div class="ca-kpi"><span>品牌数</span><b class="cyan">{{ d?.brandDist.length ?? 0 }}</b></div>
      <div class="ca-kpi"><span>RTSP 可达</span><b>{{ rtspCount }}</b><small>端口 554 或 RTSP 响应</small></div>
      <div class="ca-kpi"><span>耗时</span><b>{{ elapsedS }}<small> s</small></b></div>
    </section>

    <!-- 品牌筛选 chips -->
    <section class="ca-filters" aria-label="品牌筛选">
      <button type="button" class="ca-chip" :class="{ on: brandFilter === 'all' }" :aria-pressed="brandFilter === 'all'" @click="brandFilter = 'all'">全部 <b>{{ d?.found ?? 0 }}</b></button>
      <button v-for="b in brandChips" :key="b.name" type="button" class="ca-chip" :class="{ on: brandFilter === b.name }" :style="{ '--c': b.color }" :aria-pressed="brandFilter === b.name" @click="brandFilter = b.name">
        <i aria-hidden="true"></i>{{ b.name }} <b>{{ b.count }}</b>
      </button>
      <span class="ca-shown">当前显示 {{ shownDevices.length }}</span>
    </section>

    <!-- 三列主体：设备卡片墙 / 品牌分布+端口分布 / 设备详情+日志 -->
    <div class="ca-body">
      <section class="ca-panel ca-wall">
        <div class="ca-sec">设备卡片 · 点击查看详情<span class="ca-count">{{ shownDevices.length }}</span></div>
        <div v-if="shownDevices.length" class="ca-cards">
          <button v-for="cam in shownDevices" :key="cam.ip" type="button" class="ca-dev" :class="{ on: sel?.ip === cam.ip }" :style="{ '--accent': brandColor(cam.brand) }" :aria-pressed="sel?.ip === cam.ip" :aria-label="`设备 ${cam.ip} ${cam.brand}`" @click="sel = cam">
            <span class="ca-dev-top"><b class="ca-ip">{{ cam.ip }}</b><span class="ca-brand">{{ cam.brand }}</span></span>
            <span class="ca-model">{{ cam.name || cam.hardware || '—' }}</span>
            <span class="ca-meta"><span class="ca-ports">{{ cam.ports ? '端口 ' + cam.ports : cam.method }}</span><span :class="cam.online ? 'ok' : 'bad'">{{ cam.online ? '在线' : '离线' }}</span></span>
            <span class="ca-sub">{{ cam.method }}{{ cam.xaddr ? ' · ' + cam.xaddr : '' }}</span>
          </button>
        </div>
        <div v-else class="ca-empty">{{ emptyText }}</div>
      </section>

      <div class="ca-mid">
        <section class="ca-panel">
          <div class="ca-sec">品牌分布</div>
          <div v-if="donutSegs.length" class="ca-donut-wrap">
            <svg class="ca-donut" width="176" height="176" viewBox="0 0 176 176" role="img" :aria-label="`品牌分布，共 ${d?.found ?? 0} 台设备`">
              <circle class="ca-donut-track" cx="88" cy="88" r="64" />
              <circle v-for="s in donutSegs" :key="s.name" class="ca-donut-seg" cx="88" cy="88" r="64" :style="{ stroke: s.color }" :stroke-dasharray="s.dash" :transform="`rotate(${s.angle} 88 88)`" />
              <text class="ca-donut-num" x="88" y="86" text-anchor="middle">{{ d?.found ?? 0 }}</text>
              <text class="ca-donut-cap" x="88" y="103" text-anchor="middle">台设备</text>
            </svg>
            <ul class="ca-legend">
              <li v-for="s in donutSegs" :key="s.name"><i :style="{ background: s.color }" aria-hidden="true"></i>{{ s.name }}<b>{{ s.count }}</b><small>{{ s.pct }}%</small></li>
            </ul>
          </div>
          <div v-else class="ca-empty">{{ loading ? '扫描中…' : '暂无数据' }}</div>
        </section>

        <section class="ca-panel">
          <div class="ca-sec">端口分布<span class="ca-sec-note">开放端口命中</span></div>
          <div v-if="portDist.length" class="ca-ports">
            <div v-for="p in portDist" :key="p.port" class="ca-portrow">
              <span class="ca-portnum">{{ p.port }}</span>
              <span class="ca-portbar"><i :style="{ width: p.pct + '%' }"></i></span>
              <b>{{ p.count }}</b>
            </div>
          </div>
          <div v-else class="ca-empty">—</div>
        </section>
      </div>

      <section class="ca-panel ca-detail">
        <div class="ca-sec">设备详情</div>
        <template v-if="sel">
          <div class="ca-d-ip" :style="{ color: brandColor(sel.brand) }">{{ sel.ip }}</div>
          <div class="ca-d-brand">{{ sel.brand }}<template v-if="sel.name"> · {{ sel.name }}</template></div>
          <div class="ca-d-tags">
            <span class="ca-tag" :style="{ background: brandColor(sel.brand) }">{{ sel.brand }}</span>
            <span class="ca-tag" :class="sel.online ? 'ok' : 'bad'">{{ sel.online ? '在线' : '离线' }}</span>
            <span class="ca-tag mute">{{ sel.method }}</span>
          </div>
          <div class="ca-d-block"><div class="ca-k">开放端口</div><div class="ca-v">{{ sel.ports || '—' }}</div></div>
          <div class="ca-d-block"><div class="ca-k">硬件</div><div class="ca-v">{{ sel.hardware || '—' }}</div></div>
          <div class="ca-d-block"><div class="ca-k">XAddr</div><div class="ca-v mono">{{ sel.xaddr || '—' }}</div></div>
          <div class="ca-d-block"><div class="ca-k">HTTP Server</div><div class="ca-v">{{ sel.httpServer || '—' }}</div></div>
          <div class="ca-d-block"><div class="ca-k">RTSP Server</div><div class="ca-v">{{ sel.rtspServer || '—' }}</div></div>
        </template>
        <div v-else class="ca-empty">选择左侧设备卡片</div>
        <div class="ca-sec ca-logsec">运行日志</div>
        <pre class="ca-log">{{ result?.raw || '等待…' }}</pre>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NetopsPSRun } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { parseCamera, type Camera } from './parse'
import { downloadText, stamp } from './export'

const target = ref('')
const mode = ref('multicast')
const concurrency = ref(50)
const timeout = ref(1500)
const loading = ref(false)
const error = ref('')
const result = ref<any>(null)
const sel = ref<Camera | null>(null)
const brandFilter = ref('all')
const elapsedMs = ref<number | null>(null)
const d = computed(() => (result.value && !result.value.error ? parseCamera(result.value) : null))
const MODE_LABELS: Record<string, string> = { multicast: '组播发现', fast: '快速', deep: '深度指纹' }
const modeLabel = computed(() => MODE_LABELS[mode.value] || mode.value)
const elapsedS = computed(() => (elapsedMs.value != null ? (elapsedMs.value / 1000).toFixed(1) : '—'))

const shownDevices = computed(() => {
  const list = d.value?.devices || []
  return brandFilter.value === 'all' ? list : list.filter(c => c.brand === brandFilter.value)
})
const emptyText = computed(() => {
  if (loading.value) return '扫描中，发现设备后展示…'
  if (!d.value) return '开始扫描后显示摄像头卡片'
  if (!d.value.found) return '未发现目标设备'
  return '当前品牌没有设备'
})
const rtspCount = computed(() =>
  (d.value?.devices || []).filter(c => (c.ports || '').split(',').map(s => s.trim()).includes('554') || !!c.rtspServer).length)

// 品牌色板：按品牌计数排序依次取色，深浅主题各一套（与圆环/卡片/筛选 chip 共用）
const BRAND_VARS = ['--ca-b1', '--ca-b2', '--ca-b3', '--ca-b4', '--ca-b5', '--ca-b6', '--ca-b7', '--ca-b8']
const brandColor = (name: string) => {
  const i = (d.value?.brandDist || []).findIndex(b => b.name === name)
  return `var(${BRAND_VARS[(i >= 0 ? i : 0) % BRAND_VARS.length]})`
}
const brandChips = computed(() => (d.value?.brandDist || []).map(b => ({ name: b.name, count: b.count, color: brandColor(b.name) })))

// 圆环：每段用 dasharray 画弧，rotate 累加角度从 12 点方向顺时针排布
const DONUT_R = 64
const DONUT_C = 2 * Math.PI * DONUT_R
const donutSegs = computed(() => {
  const list = d.value?.brandDist || []
  const total = list.reduce((s, b) => s + b.count, 0)
  if (!total) return []
  let acc = 0
  return list.map(b => {
    const frac = b.count / total
    const len = frac * DONUT_C
    const gap = list.length > 1 ? Math.min(2.5, len * 0.3) : 0
    const draw = Math.max(len - gap, 0.5)
    const seg = { name: b.name, count: b.count, color: brandColor(b.name), pct: Math.round(frac * 100), dash: `${draw} ${DONUT_C - draw}`, angle: acc * 360 - 90 }
    acc += frac
    return seg
  })
})

// 端口分布：当前筛选设备的开放端口命中计数 Top8
const portDist = computed(() => {
  const m = new Map<string, number>()
  for (const c of shownDevices.value) {
    for (const p of (c.ports || '').split(',')) {
      const t = p.trim()
      if (t) m.set(t, (m.get(t) || 0) + 1)
    }
  }
  const list = [...m.entries()].map(([port, count]) => ({ port, count }))
    .sort((a, b) => b.count - a.count || Number(a.port) - Number(b.port)).slice(0, 8)
  const max = Math.max(1, ...list.map(p => p.count))
  return list.map(p => ({ ...p, pct: Math.round((p.count / max) * 100) }))
})

// 网段范围提示：CIDR → 网络号/可用主机范围（与参考工具一致，/31、/32 特判）
const ipToInt = (s: string): number | null => {
  const p = s.trim().split('.')
  if (p.length !== 4) return null
  const n = p.map(Number)
  if (n.some(x => !Number.isInteger(x) || x < 0 || x > 255)) return null
  return (((n[0] << 24) >>> 0) + (n[1] << 16) + (n[2] << 8) + n[3]) >>> 0
}
const intToIp = (v: number) => [(v >>> 24) & 255, (v >>> 16) & 255, (v >>> 8) & 255, v & 255].join('.')
const subnetHint = computed(() => {
  if (mode.value === 'multicast') return ''
  const s = target.value.trim()
  if (!s) return ''
  if (!s.includes('/')) return ipToInt(s) != null ? `${s}/32 · 单台主机` : ''
  const [ip, m] = s.split('/')
  const bits = Number(m)
  const v = ipToInt(ip)
  if (v == null || !Number.isInteger(bits) || bits < 0 || bits > 32) return ''
  const mask = bits === 0 ? 0 : (0xFFFFFFFF << (32 - bits)) >>> 0
  const net = (v & mask) >>> 0
  const bcast = (net | (~mask >>> 0)) >>> 0
  const first = bits >= 31 ? net : net + 1
  const last = bits >= 31 ? bcast : bcast - 1
  const count = bits >= 31 ? bcast - net + 1 : bcast - net - 1
  const range = `${intToIp(first)} – ${intToIp(last)}，共 ${count} 台`
  return net !== v ? `按掩码实际扫描 ${intToIp(net)}/${bits}（${range}）` : range
})

function clear() {
  result.value = null
  sel.value = null
  error.value = ''
  brandFilter.value = 'all'
  elapsedMs.value = null
}

async function run() {
  if (mode.value !== 'multicast' && !target.value.trim()) {
    error.value = '快速/深度模式请输入摄像头 IP 或网段'
    return
  }
  loading.value = true
  error.value = ''
  result.value = null
  sel.value = null
  brandFilter.value = 'all'
  const t0 = Date.now()
  try {
    const workers = Math.max(1, Math.min(256, concurrency.value || 50))
    const timeoutMs = Math.max(100, Math.min(10000, timeout.value || 1500))
    let extra = `-Concurrency ${workers} -TimeoutMs ${timeoutMs}`
    if (mode.value === 'deep') extra += ' -Ports 80,443,554,8000,8080,3702,8899,9000'
    else if (mode.value === 'fast') extra += ' -Ports 80,554,8000,8080'
    const t = mode.value === 'multicast' ? '' : target.value.trim()
    const r = await NetopsPSRun('camera', t, extra)
    result.value = r
    if (r.error) error.value = r.error
    else sel.value = d.value?.devices[0] || null
  } catch (e: any) {
    error.value = e?.message || String(e)
  } finally {
    loading.value = false
    elapsedMs.value = Date.now() - t0
  }
}

function exportReport() {
  if (!d.value) return
  const rows = d.value.devices.map(c => `${c.ip}\t${c.brand}\t${c.name}\t${c.ports}\t${c.method}`).join('\n')
  downloadText(`摄像头扫描-${stamp()}.txt`, `发现 ${d.value.found} 台\n\nIP\t品牌\t名称\t端口\t发现方式\n${rows}\n\n${result.value?.raw || ''}`)
}
</script>

<style scoped>
/* 深色海军蓝 + 青绿/紫；浅色主题经 :root[data-theme='light'] 覆盖同一组变量 */
.ca {
  --ca-bg0: #0d1b31;
  --ca-bg1: #0a1424;
  --ca-panel: #10203a;
  --ca-panel2: #16294a;
  --ca-inset: #0b1830;
  --ca-line: rgba(126, 166, 222, 0.16);
  --ca-line2: rgba(126, 166, 222, 0.32);
  --ca-text: #e9f1fc;
  --ca-muted: #92a9ca;
  --ca-cyan: #2dd4bf;
  --ca-cyan2: #22d3ee;
  --ca-cyan-soft: rgba(45, 212, 191, 0.13);
  --ca-purple: #a78bfa;
  --ca-purple-soft: rgba(167, 139, 250, 0.16);
  --ca-green: #34d399;
  --ca-amber: #fbbf24;
  --ca-rose: #fb7185;
  --ca-btn-text: #0b1322;
  --ca-on-tag: #071322;
  --ca-b1: #38bdf8;
  --ca-b2: #fbbf24;
  --ca-b3: #fb7185;
  --ca-b4: #34d399;
  --ca-b5: #a78bfa;
  --ca-b6: #fb923c;
  --ca-b7: #2dd4bf;
  --ca-b8: #94a3b8;

  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--ca-line);
  border-radius: 12px;
  background: linear-gradient(180deg, var(--ca-bg0), var(--ca-bg1));
  color: var(--ca-text);
  font-size: 12px;
  min-width: 0;
}
:root[data-theme='light'] .ca {
  --ca-bg0: #f5f8fd;
  --ca-bg1: #edf2fa;
  --ca-panel: #ffffff;
  --ca-panel2: #f0f4fb;
  --ca-inset: #f6f9fd;
  --ca-line: rgba(28, 60, 110, 0.14);
  --ca-line2: rgba(28, 60, 110, 0.3);
  --ca-text: #17253d;
  --ca-muted: #52658a;
  --ca-cyan: #0d9488;
  --ca-cyan2: #0891b2;
  --ca-cyan-soft: rgba(13, 148, 136, 0.1);
  --ca-purple: #7c3aed;
  --ca-purple-soft: rgba(124, 58, 237, 0.1);
  --ca-green: #047857;
  --ca-amber: #b45309;
  --ca-rose: #e11d48;
  --ca-btn-text: #ffffff;
  --ca-on-tag: #ffffff;
  --ca-b1: #0284c7;
  --ca-b2: #b45309;
  --ca-b3: #be123c;
  --ca-b4: #047857;
  --ca-b5: #6d28d9;
  --ca-b6: #c2410c;
  --ca-b7: #0f766e;
  --ca-b8: #475569;
}

.ca :is(button, input, select):focus-visible {
  outline: 2px solid var(--ca-cyan2);
  outline-offset: 2px;
}

/* ── 参数卡 ── */
.ca-ctrl {
  border: 1px solid var(--ca-line);
  background: var(--ca-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.ca-row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.ca-row label { display: flex; align-items: center; gap: 5px; font-size: 11px; color: var(--ca-muted); white-space: nowrap; }
.ca-inp {
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--ca-line2);
  border-radius: 7px;
  background: var(--ca-panel2);
  color: var(--ca-text);
  font-size: 12px;
  font-family: inherit;
  outline: none;
  min-width: 0;
}
.ca-inp:focus { border-color: var(--ca-cyan2); }
.ca-inp:disabled { opacity: .5; cursor: not-allowed; }
.ca-inp.grow { flex: 1 1 180px; width: auto; min-width: 150px; }
.ca-inp.sel { width: 150px; }
.ca-inp.num { width: 64px; }
.ca-unit { font-size: 11px; color: var(--ca-muted); }
.ca-actions { display: inline-flex; gap: 6px; margin-left: auto; }
.ca-btn {
  height: 28px;
  padding: 0 14px;
  border: 1px solid var(--ca-line2);
  border-radius: 7px;
  background: transparent;
  color: var(--ca-text);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  transition: background-color .15s ease, border-color .15s ease, box-shadow .15s ease;
}
.ca-btn:hover:not(:disabled) { background: var(--ca-panel2); }
.ca-btn:disabled { opacity: .45; cursor: not-allowed; }
.ca-btn.primary {
  background: linear-gradient(135deg, var(--ca-purple), var(--ca-cyan));
  border-color: transparent;
  color: var(--ca-btn-text);
  font-weight: 700;
}
.ca-btn.primary:hover:not(:disabled) { box-shadow: 0 0 14px color-mix(in srgb, var(--ca-cyan) 45%, transparent); }
.ca-hint { margin: 8px 0 0; font-size: 11px; color: var(--ca-muted); }
.ca-tip { margin: 6px 0 0; font-size: 11px; line-height: 1.5; color: var(--ca-muted); }
.ca-err {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin: 8px 0 0;
  padding: 7px 10px;
  border-radius: 8px;
  font-size: 12px;
  color: var(--ca-rose);
  background: color-mix(in srgb, var(--ca-rose) 10%, transparent);
  border: 1px solid color-mix(in srgb, var(--ca-rose) 35%, transparent);
}

/* ── 进度 ── */
.ca-prog-sec { padding: 0 2px; }
.ca-prog { height: 6px; border-radius: 3px; background: var(--ca-panel2); border: 1px solid var(--ca-line); overflow: hidden; }
.ca-prog i {
  position: relative;
  display: block;
  height: 100%;
  border-radius: 3px;
  background: linear-gradient(90deg, var(--ca-purple), var(--ca-cyan));
  transition: width .4s ease;
  overflow: hidden;
}
.ca-prog i.live::after {
  content: '';
  position: absolute;
  inset: 0;
  background: linear-gradient(90deg, transparent, rgba(255, 255, 255, .35), transparent);
  transform: translateX(-100%);
  animation: ca-sweep 1.6s ease-in-out infinite;
}
@keyframes ca-sweep { to { transform: translateX(100%); } }

/* ── KPI ── */
.ca-kpis { display: grid; grid-template-columns: repeat(4, 1fr); gap: 8px; }
.ca-kpi {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 10px;
  border: 1px solid var(--ca-line);
  border-radius: 10px;
  background: var(--ca-panel);
  min-width: 0;
}
.ca-kpi span { font-size: 10px; letter-spacing: .5px; color: var(--ca-muted); }
.ca-kpi b { font-size: 17px; font-family: var(--font-mono); line-height: 1.2; }
.ca-kpi small { font-size: 10px; font-family: var(--font-mono); color: var(--ca-muted); }
.ca-kpi b.ok { color: var(--ca-green); }
.ca-kpi b.cyan { color: var(--ca-cyan2); }

/* ── 品牌筛选 chips ── */
.ca-filters { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.ca-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border: 1px solid var(--ca-line2);
  border-radius: 999px;
  background: var(--ca-panel);
  color: var(--ca-muted);
  font-size: 11px;
  cursor: pointer;
  transition: background-color .15s ease, border-color .15s ease, color .15s ease;
}
.ca-chip i { width: 8px; height: 8px; border-radius: 50%; background: var(--c, var(--ca-cyan2)); }
.ca-chip b { font-family: var(--font-mono); font-weight: 600; }
.ca-chip.on { color: var(--ca-text); border-color: var(--c, var(--ca-cyan2)); background: color-mix(in srgb, var(--c, var(--ca-cyan2)) 16%, transparent); }
.ca-shown { margin-left: auto; font-size: 11px; color: var(--ca-muted); }

/* ── 面板通用 ── */
.ca-panel {
  display: flex;
  flex-direction: column;
  min-width: 0;
  border: 1px solid var(--ca-line);
  background: var(--ca-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.ca-sec {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 8px;
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 1px;
  text-transform: uppercase;
  color: var(--ca-muted);
}
.ca-sec-note { margin-left: auto; font-size: 10px; font-weight: 400; letter-spacing: 0; text-transform: none; }
.ca-count {
  margin-left: auto;
  padding: 1px 7px;
  border-radius: 999px;
  font-family: var(--font-mono);
  font-size: 10px;
  color: var(--ca-cyan2);
  background: color-mix(in srgb, var(--ca-cyan2) 12%, transparent);
}
.ca-empty {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  min-height: 96px;
  padding: 16px;
  color: var(--ca-muted);
  font-size: 12px;
}

/* ── 三列主体 ── */
.ca-body { display: grid; grid-template-columns: 1.35fr .85fr .95fr; gap: 10px; align-items: stretch; }
.ca-cards {
  flex: 1;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(168px, 1fr));
  gap: 8px;
  align-content: start;
  max-height: 360px;
  overflow-y: auto;
  padding: 4px;
}
.ca-dev {
  display: flex;
  flex-direction: column;
  gap: 2px;
  text-align: left;
  padding: 8px 10px;
  border: 1px solid var(--ca-line);
  border-left: 3px solid var(--accent, var(--ca-cyan));
  border-radius: 10px;
  background: var(--ca-panel2);
  color: var(--ca-text);
  font-size: 12px;
  cursor: pointer;
  overflow: hidden;
  transition: border-color .15s ease, background-color .15s ease, box-shadow .15s ease;
}
.ca-dev:hover { border-color: color-mix(in srgb, var(--accent) 50%, var(--ca-line)); background: color-mix(in srgb, var(--accent) 10%, var(--ca-panel2)); }
.ca-dev.on { border-color: var(--accent); background: color-mix(in srgb, var(--accent) 14%, var(--ca-panel2)); box-shadow: 0 4px 14px color-mix(in srgb, var(--accent) 22%, transparent); }
.ca-dev-top { display: flex; justify-content: space-between; align-items: baseline; gap: 6px; }
.ca-ip { font-family: var(--font-mono); font-size: 13px; font-weight: 700; }
.ca-brand { font-size: 10px; font-weight: 700; color: var(--accent); white-space: nowrap; }
.ca-model { margin-top: 3px; font-size: 12px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.ca-meta { display: flex; justify-content: space-between; gap: 6px; margin-top: 4px; font-size: 10.5px; color: var(--ca-muted); }
.ca-ports { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ca-meta .ok { color: var(--ca-green); white-space: nowrap; }
.ca-meta .bad { color: var(--ca-rose); white-space: nowrap; }
.ca-sub { margin-top: 3px; font-size: 10px; color: var(--ca-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

.ca-mid { display: flex; flex-direction: column; gap: 10px; min-width: 0; }
.ca-mid .ca-panel { flex: 1; }

/* ── 品牌圆环 ── */
.ca-donut-wrap { flex: 1; display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 12px; }
.ca-donut { flex: none; width: 176px; height: 176px; }
.ca-donut-track { fill: none; stroke: color-mix(in srgb, var(--ca-b8) 25%, transparent); stroke-width: 18; }
.ca-donut-seg { fill: none; stroke-width: 18; }
.ca-donut-num { fill: var(--ca-text); font-family: var(--font-mono); font-size: 26px; font-weight: 700; }
.ca-donut-cap { fill: var(--ca-muted); font-size: 10px; }
.ca-legend { flex: 1; min-width: 118px; list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 5px; }
.ca-legend li { display: flex; align-items: center; gap: 6px; font-size: 11px; color: var(--ca-muted); }
.ca-legend i { flex: none; width: 8px; height: 8px; border-radius: 2px; }
.ca-legend b { margin-left: auto; font-family: var(--font-mono); color: var(--ca-text); }
.ca-legend small { font-family: var(--font-mono); font-size: 10px; }

/* ── 端口分布 ── */
.ca-ports { display: flex; flex-direction: column; gap: 6px; }
.ca-portrow { display: grid; grid-template-columns: 44px 1fr 26px; align-items: center; gap: 8px; font-size: 11px; }
.ca-portnum { font-family: var(--font-mono); color: var(--ca-muted); }
.ca-portbar { height: 8px; border-radius: 4px; background: var(--ca-panel2); border: 1px solid var(--ca-line); overflow: hidden; }
.ca-portbar i { display: block; height: 100%; border-radius: 4px; background: linear-gradient(90deg, var(--ca-cyan2), var(--ca-purple)); }
.ca-portrow b { font-family: var(--font-mono); text-align: right; color: var(--ca-text); }

/* ── 设备详情 ── */
.ca-d-ip { font-family: var(--font-mono); font-size: 22px; font-weight: 800; line-height: 1.1; }
.ca-d-brand { margin: 2px 0 8px; font-size: 13px; }
.ca-d-tags { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 10px; }
.ca-tag { padding: 3px 8px; border-radius: 999px; font-size: 10.5px; font-weight: 700; color: var(--ca-on-tag); }
.ca-tag.ok { background: var(--ca-green); }
.ca-tag.bad { background: var(--ca-rose); }
.ca-tag.mute { background: var(--ca-panel2); color: var(--ca-muted); border: 1px solid var(--ca-line2); font-weight: 500; }
.ca-d-block { margin-bottom: 8px; }
.ca-k { margin-bottom: 2px; font-size: 10px; letter-spacing: .5px; color: var(--ca-muted); }
.ca-v { font-size: 12px; line-height: 1.5; word-break: break-all; user-select: text; -webkit-user-select: text; }
.ca-v.mono { font-family: var(--font-mono); font-size: 11px; }
.ca-logsec { margin-top: 10px; }
.ca-log {
  flex: 1;
  margin: 0;
  padding: 8px;
  border: 1px solid var(--ca-line);
  border-radius: 8px;
  background: var(--ca-inset);
  font-family: var(--font-mono);
  font-size: 10.5px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-all;
  min-height: 120px;
  max-height: 220px;
  overflow-y: auto;
  color: var(--ca-text);
  user-select: text;
  -webkit-user-select: text;
}

/* ── 响应式 ── */
@media (max-width: 1100px) {
  .ca-body { grid-template-columns: 1fr 1fr; }
  .ca-wall { grid-column: 1 / -1; }
}
@media (max-width: 900px) {
  .ca-kpis { grid-template-columns: repeat(2, 1fr); }
  .ca-actions { margin-left: 0; }
}
@media (max-width: 720px) {
  .ca-body { grid-template-columns: 1fr; }
  .ca-wall { grid-column: auto; }
  .ca-shown { margin-left: 0; flex-basis: 100%; }
}

@media (prefers-reduced-motion: reduce) {
  .ca *, .ca *::before, .ca *::after {
    animation-duration: .01ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: .01ms !important;
  }
}
</style>