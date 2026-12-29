<template>
  <div class="pt">
    <!-- tab 条 -->
    <div class="pt-tabs" role="tablist" aria-label="Ping 模式">
      <button
        v-for="t in tabs"
        :key="t.key"
        class="pt-tab"
        :class="{ active: tab === t.key }"
        role="tab"
        :aria-selected="tab === t.key"
        @click="tab = t.key"
      >{{ t.label }}</button>
    </div>

    <!-- 参数卡 -->
    <div class="pt-ctrl card">
      <!-- 网段 Ping：网卡 + 网段 + 超时(秒) + 包数 + 并发（对齐参考程序 start_segment_ping 参数） -->
      <div v-if="tab === 'subnet'" class="row">
        <label for="pt-iface">网卡</label>
        <select id="pt-iface" v-model="iface" class="inp iface" :disabled="loading2" @change="applyIface">
          <option v-if="!ifaces.length" value="">未取到网卡，可手填网段</option>
          <option v-for="a in ifaces" :key="a.name" :value="a.name">{{ a.label }}</option>
        </select>
        <button class="btn ghost" :disabled="loading2" @click="loadAdapters">刷新</button>
        <label for="pt-subnet">网段</label>
        <input
          id="pt-subnet"
          v-model="target"
          class="inp grow"
          placeholder="192.168.1.0/24"
          :disabled="loading2"
          spellcheck="false"
          @keyup.enter="start"
        />
        <label for="pt-timeout-sec">超时</label>
        <input id="pt-timeout-sec" v-model.number="timeoutSec" type="number" min="1" max="10" class="inp num" :disabled="loading2" />
        <span class="unit">秒</span>
        <label for="pt-packets">包数</label>
        <input id="pt-packets" v-model.number="packets" type="number" min="1" max="100" class="inp num" :disabled="loading2" />
        <label for="pt-threads">并发</label>
        <input id="pt-threads" v-model.number="threads" type="number" min="1" max="256" class="inp num" :disabled="loading2" />
        <div class="actions">
          <button class="btn ghost" @click="exportCsv">导出</button>
          <button v-if="!loading2" class="btn" @click="start">开始扫描</button>
          <button v-else class="btn danger" @click="stop">停止</button>
        </div>
      </div>

      <template v-else>
      <div class="row">
        <label for="pt-target">目标</label>
        <textarea
          v-if="tab === 'batch'"
          id="pt-target"
          v-model="target"
          class="inp area"
          :placeholder="targetHint"
          :disabled="loading2"
          spellcheck="false"
        ></textarea>
        <input
          v-else
          id="pt-target"
          v-model="target"
          class="inp grow"
          :placeholder="targetHint"
          :disabled="st.running || loading2"
          @keyup.enter="start"
        />
        <template v-if="tab === 'tcp'">
          <label for="pt-port">端口</label>
          <input id="pt-port" v-model.number="tcpPort" type="number" min="1" max="65535" class="inp num" :disabled="st.running" />
          <label for="pt-tcp-count">次数</label>
          <input id="pt-tcp-count" v-model.number="tcpCount" type="number" min="1" max="1000" class="inp num" :disabled="st.running" />
          <label for="pt-tcp-timeout">超时</label>
          <input id="pt-tcp-timeout" v-model.number="tcpTimeoutSec" type="number" min="1" max="30" class="inp num" :disabled="st.running" />
          <span class="unit">秒</span>
        </template>
        <template v-else>
          <label for="pt-count">次数</label>
          <input id="pt-count" v-model.number="count" type="number" min="1" max="100" class="inp num" :disabled="tab === 'cont' || st.running || loading2" />
          <label for="pt-timeout">超时</label>
          <input id="pt-timeout" v-model.number="timeout" type="number" min="100" class="inp num" :disabled="st.running || loading2" />
          <span class="unit">ms</span>
        </template>
        <template v-if="isMulti">
          <label for="pt-conc">并发</label>
          <input id="pt-conc" v-model.number="concurrency" type="number" min="1" max="256" class="inp num" :disabled="loading2" />
        </template>
        <div class="actions">
          <button class="btn ghost" :disabled="st.running || loading2" @click="clear">清空</button>
          <button class="btn ghost" @click="exportCsv">导出</button>
          <button class="btn ghost" :disabled="!canExportLog" title="没有可导出的日志时禁用" @click="exportLog">导出日志</button>
          <button v-if="isMulti" class="btn ghost" :disabled="loading2 || !multiResults.length" @click="start">刷新</button>
          <button v-if="!st.running" class="btn" :disabled="loading2" @click="start">{{ loading2 ? '扫描中…' : startLabel }}</button>
          <button v-else class="btn danger" @click="stop">停止</button>
        </div>
      </div>

      <div class="row">
        <template v-if="tab !== 'tcp'">
          <label for="pt-size">包大小</label>
          <input id="pt-size" v-model.number="size" type="number" min="0" class="inp num" :disabled="st.running || loading2" />
          <span class="unit">B</span>
          <button v-for="p in [32, 1024, 4096, 8192]" :key="p" class="chip" :class="{ on: size === p }" :disabled="st.running || loading2" @click="size = p">{{ p >= 1024 ? (p / 1024) + 'KB' : p + 'B' }}</button>
        </template>
        <template v-if="tab === 'single' || tab === 'cont'">
          <label for="pt-interval">间隔</label>
          <input id="pt-interval" v-model.number="interval" type="number" min="100" max="10000" class="inp num" :disabled="st.running" />
          <span class="unit">ms</span>
        </template>
        <span class="spacer"></span>
        <template v-if="tab === 'tcp'">
          <button v-for="p in tcpPorts" :key="p" class="chip" :class="{ on: tcpPort === p }" :disabled="st.running" @click="tcpPort = p">{{ p }}</button>
        </template>
        <template v-else>
          <button v-for="q in quick" :key="q.ip" class="chip" :disabled="st.running || loading2" @click="target = q.ip">{{ q.label }}</button>
        </template>
      </div>
      </template>

      <p v-if="error" class="err" role="alert">{{ error }}</p>
      <p v-if="tab === 'subnet'" class="hint">下拉包含 VPN/虚拟网卡（排在物理网卡之后），扫描前请确认网段；每主机包数 1-3 可提高丢包链路的检出率</p>
      <p v-if="tab === 'subnet' && loading2" class="hint">扫描中 {{ multiResults.length }}/{{ multiTotal }} · 当前 {{ currentTarget || '—' }}</p>
      <p v-else-if="isMulti" class="hint">{{ multiHint }}</p>
      <p v-if="statusNote" class="hint">{{ statusNote }}</p>
    </div>

    <!-- 单个 / 持续 / TCP：实时探测 -->
    <template v-if="!isMulti">
      <div class="metrics" :class="{ cont: tab === 'cont' }">
        <div v-for="k in kpis" :key="k.label" class="metric">
          <span>{{ k.label }}</span>
          <b :class="k.cls">{{ k.value }}<small v-if="k.unit">{{ k.unit }}</small></b>
        </div>
      </div>

      <!-- 单个 Ping -->
      <div v-if="tab === 'single'" class="viz-single">
        <div class="viz-top">
          <section class="card quality">
            <div class="sec">链路质量</div>
            <div class="gauge-wrap">
              <RingGauge :value="quality" :center="st.sent ? String(quality) : '—'" :label="qualityGrade" :color="st.sent ? qualityColor : '#64748b'" :size="150" />
            </div>
            <p class="tip">{{ qualityNote }}</p>
          </section>
          <section class="card latency">
            <div class="sec-row">
              <div class="sec">时延曲线</div>
              <div class="legend">
                <i class="lg green"></i>&lt;30 <i class="lg cyan"></i>&lt;80 <i class="lg amber"></i>&lt;150 <i class="lg rose"></i>超时
              </div>
            </div>
            <RttCurve v-if="samples.length" :samples="samples" :avg-ms="st.avgMs" :max-points="60" />
            <div v-else class="empty">开始后实时绘制 RTT 曲线，虚线为平均值</div>
          </section>
          <section class="card success">
            <div class="sec">成功率</div>
            <div class="ring-wrap">
              <RingGauge :value="successPct" :center="fmt(successPct, 0) + '%'" :label="successLabel" :sub="`${st.received}/${st.sent}`" color="#34d399" :size="130" />
            </div>
            <div class="pulse" :class="{ on: st.running }"><span class="dot"></span>{{ st.running ? '探测中' : samples.length ? '已完成' : '待机' }}</div>
          </section>
        </div>
        <div class="viz-bottom">
          <section class="card bars">
            <div class="sec">逐包时延 · 色阶质量</div>
            <template v-if="samples.length">
              <Bars :bars="perPacketBars" />
              <PulseStrip :samples="samples" />
            </template>
            <div v-else class="empty">每跳一柱，颜色随 RTT 变化</div>
          </section>
          <section class="card log">
            <div class="sec-row">
              <div class="sec">原始输出</div>
              <div v-if="okCount >= 2" class="sec-sub">抖动趋势</div>
            </div>
            <RttCurve v-if="okCount >= 2" class="jitter-mini" jitter compact :samples="samples" :max-points="60" />
            <pre ref="logEl" class="log-body">{{ (st.log || []).join('\n') || '等待开始…' }}</pre>
          </section>
        </div>
      </div>

      <!-- 持续 Ping -->
      <div v-else-if="tab === 'cont'" class="viz-cont">
        <section class="card main">
          <div class="sec">实时时延（最近 120 点）</div>
          <template v-if="samples.length">
            <RttCurve :samples="samples" :avg-ms="st.avgMs" :max-points="120" />
            <PulseStrip :samples="samples" :max-points="120" />
          </template>
          <div v-else class="empty">开始后滚动绘制</div>
        </section>
        <section class="card side">
          <div class="sec">成功率</div>
          <RingGauge :value="successPct" :center="fmt(successPct, 0) + '%'" label="可达" :sub="st.running ? '监测中' : '—'" color="#34d399" :size="120" />
          <div v-if="okCount >= 2" class="jitter-block">
            <div class="sec jitter-sec">抖动趋势</div>
            <RttCurve jitter compact :samples="samples" :max-points="120" />
          </div>
          <pre class="log-body small">{{ (st.log || []).slice(-12).join('\n') || '等待…' }}</pre>
        </section>
      </div>

      <!-- TCP Ping -->
      <div v-else-if="tab === 'tcp'" class="viz-tcp">
        <section class="card quality">
          <div class="sec">连接质量</div>
          <div class="gauge-wrap">
            <RingGauge :value="quality" :center="st.sent ? String(quality) : '—'" :label="tcpGrade" :color="st.sent ? qualityColor : '#64748b'" :size="140" />
          </div>
        </section>
        <section class="card main">
          <div class="sec">握手时延曲线</div>
          <RttCurve v-if="samples.length" :samples="samples" :avg-ms="st.avgMs" :max-points="60" />
          <div v-else class="empty">TCP connect 时延将实时绘制</div>
        </section>
        <section class="card side">
          <div class="sec">成功率</div>
          <RingGauge :value="successPct" :center="fmt(successPct, 0) + '%'" label="连通" :sub="`${target}:${tcpPort}`" color="#34d399" :size="130" />
          <pre class="log-body small">{{ (st.log || []).join('\n') || '等待…' }}</pre>
        </section>
      </div>
    </template>

    <!-- 批量 / 网段：多主机结果 -->
    <template v-else>
      <div v-if="tab === 'batch' && loading2 && !pendingHosts.length" class="state-loading"><span class="spinner"></span>扫描中…</div>
      <div v-else-if="hostMap.length" class="pt-multi">
        <template v-if="tab === 'subnet' || multiResults.length">
        <div class="metrics">
          <div v-for="k in multiKpis" :key="k.label" class="metric">
            <span>{{ k.label }}</span>
            <b :class="k.cls">{{ k.value }}<small v-if="k.unit">{{ k.unit }}</small></b>
          </div>
        </div>
        </template>

        <div class="card grid-card" :class="{ subnet: tab === 'subnet' }">
          <div class="sec-row">
            <div class="sec">主机地图 · 1–255</div>
            <div class="legend"><i class="lg green"></i>绿=在线 <i class="lg rose"></i>红=离线 <i class="lg gray"></i>灰=待测/跳过 · 点击查看详情</div>
            <div v-if="selHost" class="cell-detail">{{ selHost }} · {{ selHostInfo }}</div>
          </div>
          <div class="grid-255">
            <button
              v-for="h in hostMap"
              :key="h.ip"
              class="cell"
              :class="[h.pending ? 'pending' : h.alive ? 'alive' : 'dead', { sel: selHost === h.ip }]"
              :title="cellTitle(h)"
              :aria-label="h.ip + (h.pending ? ' 待测/跳过' : h.alive ? ' 在线' : ' 离线')"
              @click="selHost = h.ip"
            >{{ h.n }}</button>
          </div>
        </div>

        <template v-if="multiResults.length">
        <div class="viz" :class="{ batch: tab === 'batch' }">
          <div class="card charts">
            <div class="chart-block">
              <div class="sec">在线分布</div>
              <div class="ring-wrap">
                <RingGauge :value="onlinePct" :center="String(onlineCount)" :label="`/ ${multiResults.length} 在线`" color="#34d399" :size="130" />
              </div>
            </div>
            <div class="chart-block">
              <div class="sec">在线主机时延</div>
              <Bars v-if="multiBars.length" :bars="multiBars" />
              <div v-else class="empty">无在线主机</div>
            </div>
          </div>
          <div class="card side">
            <div class="sec">在线率</div>
            <RingGauge :value="onlinePct" :center="fmt(onlinePct, 0) + '%'" :label="onlineCount ? '可达' : '离线'" :sub="`${onlineCount}/${multiResults.length}`" color="#2dd4bf" :size="150" />
          </div>
        </div>

        <div class="card table-card">
          <div class="sec">主机结果 · {{ multiResults.length }}</div>
          <div class="table-wrap">
            <table class="tbl">
              <thead>
                <tr><th>序号</th><th>主机</th><th>在线</th><th>平均ms</th><th>最小ms</th><th>最大ms</th><th>丢失%</th><th>状态</th></tr>
              </thead>
              <tbody>
                <tr v-for="(r, i) in multiResults" :key="r.target" :class="r.alive ? 'online' : 'offline'">
                  <td>{{ i + 1 }}</td>
                  <td>{{ r.target }}</td>
                  <td>{{ r.alive ? '是' : '否' }}</td>
                  <td>{{ fmt(r.avgMs, 0) }}</td>
                  <td>{{ fmt(r.minMs, 0) }}</td>
                  <td>{{ fmt(r.maxMs, 0) }}</td>
                  <td>{{ fmt(r.lossPct, 0) }}</td>
                  <td>{{ r.alive ? '在线' : '离线' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
        </template>
      </div>
      <div v-else class="state-empty">{{ tab === 'batch' ? '输入主机列表后开始批量 Ping（# 开头为注释）' : '输入网段后开始扫描' }}</div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, defineComponent, h, onUnmounted, ref, watch, type PropType } from 'vue'
import { NetopsPingStart, NetopsPingStatus, NetopsPingStop, NetopsPingMulti, NetopsPingMultiStart, NetopsPingMultiStatus, NetopsPingMultiStop, NetopsLocalSettings } from '../../bindings/github.com/junzhoublog/timdft/app'

interface Sample { seq: number; rttMs: number; ok: boolean }
interface PingState {
  id?: string; target?: string; mode?: string; count: number
  sent: number; received: number; lossPct: number
  minMs: number; maxMs: number; avgMs: number; jitterMs: number
  running: boolean; elapsedMs?: number; samples: Sample[]; log: string[]
}
interface HostSummary {
  target: string; sent: number; received: number; lossPct: number
  minMs: number; maxMs: number; avgMs: number; jitterMs: number; alive: boolean
}
interface Bar { label: string | number; value: number; color: string; title?: string }

const emptyState = (): PingState => ({
  count: 0, sent: 0, received: 0, lossPct: 0, minMs: 0, maxMs: 0,
  avgMs: 0, jitterMs: 0, running: false, samples: [], log: [],
})

/* ---- 共享色阶 / 工具 ---- */
const clamp = (v: number, lo = 0, hi = 100) => Math.max(lo, Math.min(hi, v))
const rttColor = (ms: number, ok: boolean) => !ok ? '#fb7185' : ms < 30 ? '#34d399' : ms < 80 ? '#2dd4bf' : ms < 150 ? '#fbbf24' : '#fb7185'
const ringColor = (v: number) => v >= 90 ? '#34d399' : v >= 75 ? '#2dd4bf' : v >= 60 ? '#fbbf24' : v >= 40 ? '#fb923c' : '#fb7185'
const lastOctet = (t: string) => String(t).split('.').pop() || t

/* ---- 全圆环仪表 ---- */
const RingGauge = defineComponent({
  name: 'RingGauge',
  props: {
    value: { type: Number, default: 0 },
    center: { type: String, default: '' },
    label: { type: String, default: '' },
    sub: { type: String, default: '' },
    color: { type: String, default: '' },
    size: { type: Number, default: 140 },
  },
  setup(p) {
    return () => {
      const v = clamp(p.value || 0)
      const r = 50
      const c = 2 * Math.PI * r
      const dash = (c * v) / 100
      const col = p.color || ringColor(v)
      const centerTxt = p.center || String(Math.round(v))
      const s = p.size
      return h('div', { class: 'pt-ring', style: { width: s + 'px' } }, [
        h('svg', { width: s, height: s, viewBox: '0 0 120 120', class: 'pt-ring-svg', role: 'img', 'aria-label': `${centerTxt} ${p.label}`.trim() }, [
          h('circle', { cx: 60, cy: 60, r, fill: 'none', stroke: 'currentColor', 'stroke-opacity': 0.12, 'stroke-width': 9 }),
          h('circle', { cx: 60, cy: 60, r, fill: 'none', stroke: col, 'stroke-width': 9, 'stroke-linecap': 'round', 'stroke-dasharray': `${dash.toFixed(2)} ${c.toFixed(2)}`, transform: 'rotate(-90 60 60)', class: 'pt-ring-arc' }),
          h('text', { x: 60, y: p.label ? 54 : 60, 'text-anchor': 'middle', 'dominant-baseline': 'middle', class: 'pt-ring-num', fill: 'currentColor' }, centerTxt),
          p.label ? h('text', { x: 60, y: 78, 'text-anchor': 'middle', class: 'pt-ring-label', fill: col }, p.label) : null,
        ]),
        p.sub ? h('div', { class: 'pt-ring-sub' }, p.sub) : null,
      ])
    }
  },
})

/* ---- 宽曲线 / 抖动迷你曲线 ---- */
const RttCurve = defineComponent({
  name: 'RttCurve',
  props: {
    samples: { type: Array as PropType<Sample[]>, default: () => [] },
    avgMs: { type: Number, default: 0 },
    maxPoints: { type: Number, default: 60 },
    compact: { type: Boolean, default: false },
    jitter: { type: Boolean, default: false },
  },
  setup(p) {
    return () => {
      const W = 600
      const H = p.compact ? 60 : 200
      const padL = 34, padR = 10, padT = 12, padB = p.compact ? 8 : 22
      const plotW = W - padL - padR
      const plotH = H - padT - padB
      const base = padT + plotH
      let arr = p.samples.slice(-p.maxPoints)
      if (p.jitter) {
        const ok = arr.filter(s => s.ok)
        const j: Sample[] = []
        for (let i = 1; i < ok.length; i++) j.push({ seq: ok[i].seq, rttMs: Math.abs(ok[i].rttMs - ok[i - 1].rttMs), ok: true })
        arr = j
      }
      const n = arr.length
      const okRtt = arr.filter(s => s.ok).map(s => s.rttMs)
      const maxY = Math.max(p.jitter ? 5 : 30, ...okRtt, p.jitter ? 0 : (p.avgMs || 0)) * 1.15
      const x = (i: number) => padL + (n <= 1 ? plotW / 2 : (plotW * i) / (n - 1))
      const y = (ms: number) => base - Math.min(plotH, (plotH * ms) / maxY)
      const pts = arr.map((s, i) => ({ x: x(i), y: s.ok ? y(s.rttMs) : padT, color: rttColor(s.rttMs, s.ok), ok: s.ok, seq: s.seq, rtt: s.rttMs }))
      const poly = pts.filter(pt => pt.ok).map(pt => `${pt.x.toFixed(1)},${pt.y.toFixed(1)}`).join(' ')
      const kids: any[] = []
      ;[0, 0.33, 0.66, 1].forEach(f => {
        const gy = base - plotH * f
        kids.push(h('line', { x1: padL, x2: W - padR, y1: gy, y2: gy, stroke: 'currentColor', 'stroke-opacity': 0.1 }))
        if (!p.compact) kids.push(h('text', { x: padL - 5, y: gy + 3, 'text-anchor': 'end', class: 'pt-axis', fill: 'currentColor' }, String(Math.round(maxY * f))))
      })
      if (!p.compact && !p.jitter && p.avgMs > 0) {
        kids.push(h('line', { x1: padL, x2: W - padR, y1: y(p.avgMs), y2: y(p.avgMs), style: { stroke: 'var(--pt-cyan)' }, 'stroke-opacity': 0.55, 'stroke-dasharray': '4 4', 'stroke-width': 1 }))
      }
      if (poly) kids.push(h('polyline', { points: poly, fill: 'none', style: { stroke: 'var(--pt-cyan)' }, 'stroke-width': 1.6, 'stroke-linejoin': 'round', 'stroke-linecap': 'round' }))
      pts.forEach(pt => kids.push(h('circle', { cx: pt.x, cy: pt.y, r: p.compact ? 1.5 : 2.6, fill: pt.color }, [h('title', {}, `#${pt.seq} · ${pt.ok ? pt.rtt + ' ms' : '超时'}`)])))
      kids.push(h('line', { x1: padL, x2: W - padR, y1: base, y2: base, stroke: 'currentColor', 'stroke-opacity': 0.25 }))
      return h('svg', { width: W, height: H, viewBox: `0 0 ${W} ${H}`, preserveAspectRatio: 'none', class: ['pt-curve', p.compact ? 'compact' : ''], role: 'img', 'aria-label': p.jitter ? '抖动趋势' : '时延曲线' }, kids)
    }
  },
})

/* ---- 逐包脉冲条 ---- */
const PulseStrip = defineComponent({
  name: 'PulseStrip',
  props: {
    samples: { type: Array as PropType<Sample[]>, default: () => [] },
    maxPoints: { type: Number, default: 60 },
  },
  setup(p) {
    return () => {
      const arr = p.samples.slice(-p.maxPoints)
      if (!arr.length) return h('div', { class: 'pt-pulse' }, [h('span', { class: 'pt-pulse-empty' }, '等待数据…')])
      const maxY = Math.max(30, ...arr.filter(s => s.ok).map(s => s.rttMs)) * 1.1
      return h('div', { class: 'pt-pulse', role: 'img', 'aria-label': '逐包脉冲' },
        arr.map(s => h('i', {
          class: ['pt-pulse-cell', s.ok ? '' : 'fail'],
          style: { height: (s.ok ? Math.max(12, Math.round(100 * s.rttMs / maxY)) : 100) + '%', background: rttColor(s.rttMs, s.ok) },
          title: `#${s.seq} · ${s.ok ? s.rttMs + ' ms' : '超时'}`,
        })))
    }
  },
})

/* ---- 柱状图（逐包 / 在线主机） ---- */
const Bars = defineComponent({
  name: 'Bars',
  props: { bars: { type: Array as PropType<Bar[]>, default: () => [] } },
  setup(p) {
    return () => {
      const arr = p.bars
      const W = 600, H = 150, padL = 30, padR = 8, padT = 10, padB = 20
      const plotW = W - padL - padR, plotH = H - padT - padB, base = padT + plotH
      const max = Math.max(1, ...arr.map(b => b.value))
      const n = Math.max(1, arr.length)
      const slot = plotW / n
      const bw = Math.min(26, slot * 0.62)
      const kids: any[] = []
      ;[0, 0.5, 1].forEach(f => {
        const gy = base - plotH * f
        kids.push(h('line', { x1: padL, x2: W - padR, y1: gy, y2: gy, stroke: 'currentColor', 'stroke-opacity': 0.1 }))
        kids.push(h('text', { x: padL - 5, y: gy + 3, 'text-anchor': 'end', class: 'pt-axis', fill: 'currentColor' }, String(Math.round(max * f))))
      })
      arr.forEach((b, i) => {
        const cx = padL + slot * i + slot / 2
        const bh = Math.max(2, plotH * b.value / max)
        kids.push(h('rect', { x: cx - bw / 2, y: base - bh, width: bw, height: bh, rx: 2, fill: b.color, 'fill-opacity': 0.85 }, [h('title', {}, b.title || `${b.label}: ${b.value}`)]))
        kids.push(h('text', { x: cx, y: base + 13, 'text-anchor': 'middle', class: 'pt-axis', fill: 'currentColor' }, String(b.label)))
      })
      kids.push(h('line', { x1: padL, x2: W - padR, y1: base, y2: base, stroke: 'currentColor', 'stroke-opacity': 0.25 }))
      return h('svg', { width: W, height: H, viewBox: `0 0 ${W} ${H}`, preserveAspectRatio: 'none', class: 'pt-bars', role: 'img', 'aria-label': '柱状图' }, kids)
    }
  },
})

/* ---- 状态 ---- */
const tabs = [
  { key: 'single', label: '单个 Ping' },
  { key: 'cont', label: '持续 Ping' },
  { key: 'batch', label: '批量 Ping' },
  { key: 'subnet', label: '网段 Ping' },
  { key: 'tcp', label: 'TCP Ping' },
]
const quick = [
  { label: '阿里 DNS', ip: '223.5.5.5' },
  { label: '腾讯 DNS', ip: '119.29.29.29' },
  { label: '百度', ip: 'www.baidu.com' },
  { label: '本机', ip: '127.0.0.1' },
]
const tab = ref('single')
const target = ref('223.5.5.5')
const count = ref(4)
const interval = ref(1000)
const concurrency = ref(32)
const timeout = ref(3000)
const size = ref(32)
const tcpPort = ref(443)
/* TCP Ping 专用参数（对齐 start_tcp_ping：host / port / count / timeoutSec） */
const tcpCount = ref(10)
const tcpTimeoutSec = ref(3)
const tcpPorts = [80, 443, 22, 3389, 3306, 6379]
/* 网段 Ping 专用参数（对齐参考 start_segment_ping：network / timeoutSec / packets / threads） */
const timeoutSec = ref(2)
const packets = ref(1)
const threads = ref(50)
interface Iface { name: string; label: string; ip: string }
const ifaces = ref<Iface[]>([])
const iface = ref('')
const currentTarget = ref('')
const multiJobId = ref('')
const multiTotal = ref(0)
let multiTimer: ReturnType<typeof setInterval> | null = null
const jobId = ref('')
const multiResults = ref<HostSummary[]>([])
const st = ref<PingState>(emptyState())
const error = ref('')
const loading2 = ref(false)
const selHost = ref('')
const logEl = ref<HTMLPreElement | null>(null)
let timer: ReturnType<typeof setInterval> | null = null

const isMulti = computed(() => tab.value === 'batch' || tab.value === 'subnet')
const targetHint = computed(() =>
  tab.value === 'batch' ? '192.168.0.1\n192.168.0.10\n192.168.0.20'
  : tab.value === 'subnet' ? '192.168.0.0/24'
  : tab.value === 'tcp' ? '192.168.0.1'
  : '223.5.5.5')
const multiHint = computed(() =>
  tab.value === 'batch' ? '每行一个主机，也可用逗号 / 空格 / 分号分隔，最多 256 个。'
  : '填写 CIDR（如 192.168.0.0/24），自动展开网段内主机，最多 256 个。')
const startLabel = computed(() =>
  tab.value === 'cont' ? '开始持续 Ping'
  : tab.value === 'tcp' ? '开始 TCP Ping'
  : tab.value === 'batch' ? '开始批量 Ping'
  : tab.value === 'subnet' ? '开始扫描'
  : '开始 Ping')

const fmt = (v: any, d = 1) => (v === undefined || v === null || Number.isNaN(Number(v)) ? '-' : Number(v).toFixed(d))
const samples = computed<Sample[]>(() => st.value.samples || [])
const okCount = computed(() => samples.value.filter(s => s.ok).length)
const successPct = computed(() => st.value.sent ? 100 * st.value.received / st.value.sent : 0)
const successLabel = computed(() => st.value.running ? '探测中' : st.value.received ? '可达' : st.value.sent ? '完成' : '待机')

/* 链路质量评分（与原程序一致：丢包/时延/抖动加权，五档分级） */
const quality = computed(() => {
  if (!st.value.sent) return 0
  let q = 100
  q -= st.value.lossPct * 0.9
  const a = st.value.avgMs
  if (a >= 300) q -= 35; else if (a >= 150) q -= 22; else if (a >= 80) q -= 12; else if (a >= 40) q -= 5
  const j = st.value.jitterMs
  if (j >= 80) q -= 18; else if (j >= 40) q -= 10; else if (j >= 20) q -= 5
  return clamp(Math.round(q))
})
const qualityGrade = computed(() => {
  if (!st.value.sent) return '待命'
  const q = quality.value
  return q < 40 ? '差' : q < 60 ? '较差' : q < 75 ? '一般' : q < 90 ? '良好' : '优秀'
})
const qualityNote = computed(() => {
  if (!st.value.sent) return '填写目标后开始探测'
  const q = quality.value
  return q < 40 ? '丢包或时延严重，建议排查路由与链路质量'
    : q < 60 ? '质量一般，注意抖动与丢包'
    : q < 75 ? '可用但不够理想，可换节点对比'
    : q < 90 ? '整体正常，偶发抖动可接受'
    : '链路稳定，时延与丢包表现良好'
})
const qualityColor = computed(() => ringColor(quality.value))
const tcpGrade = computed(() => st.value.sent ? qualityGrade.value : samples.value.length ? '探测中' : '待命')

const maxY = computed(() => Math.max(30, ...samples.value.map(s => s.ok ? s.rttMs : 0)) * 1.2)
const perPacketBars = computed<Bar[]>(() => samples.value.slice(-24).map(s => ({
  label: s.seq,
  value: s.ok ? s.rttMs : maxY.value,
  color: rttColor(s.rttMs, s.ok),
  title: `#${s.seq} · ${s.ok ? s.rttMs + ' ms' : '超时'}`,
})))

const statusNote = computed(() => {
  if (isMulti.value || st.value.running || !st.value.sent) return ''
  if (tab.value === 'cont') return `已停止：共探测 ${st.value.sent} 次`
  if (st.value.count > 0 && st.value.sent < st.value.count) return `已提前停止：计划 ${st.value.count} 次，实际观测 ${st.value.sent} 次（丢包率按已观测包计算）`
  return ''
})

/* KPI 行 */
interface Kpi { label: string; value: string; unit?: string; cls?: string }
const kpis = computed<Kpi[]>(() => {
  const s = st.value
  const fail = s.sent - s.received
  const state = s.running ? '运行中' : s.sent ? '已停止' : '待命'
  if (tab.value === 'cont') return [
    { label: '已发送', value: String(s.sent) },
    { label: '成功', value: String(s.received), cls: 'ok' },
    { label: '失败', value: String(fail), cls: fail > 0 ? 'bad' : '' },
    { label: '平均', value: fmt(s.avgMs, 0), unit: 'ms' },
    { label: '最小 / 最大', value: `${fmt(s.minMs, 0)} / ${fmt(s.maxMs, 0)}`, unit: 'ms' },
    { label: '抖动', value: fmt(s.jitterMs, 0), unit: 'ms', cls: s.jitterMs >= 40 ? 'warn' : '' },
    { label: '状态', value: state, cls: s.running ? 'ok' : '' },
  ]
  if (tab.value === 'tcp') return [
    { label: '发送', value: String(s.sent) },
    { label: '成功', value: String(s.received), cls: 'ok' },
    { label: '失败', value: String(fail), cls: fail > 0 ? 'bad' : '' },
    { label: '平均', value: fmt(s.avgMs, 0), unit: 'ms' },
    { label: '质量', value: s.sent ? qualityGrade.value : (s.running ? '测试中' : '—') },
    { label: '状态', value: state, cls: s.running ? 'ok' : '' },
  ]
  const lossCls = s.lossPct >= 50 ? 'bad' : s.lossPct > 0 ? 'warn' : 'ok'
  return [
    { label: '发送', value: String(s.sent) },
    { label: '接收', value: String(s.received), cls: 'ok' },
    { label: '丢包', value: fmt(s.lossPct, 0), unit: '%', cls: lossCls },
    { label: '平均', value: fmt(s.avgMs, 0), unit: 'ms' },
    { label: '最小 / 最大', value: `${fmt(s.minMs, 0)} / ${fmt(s.maxMs, 0)}`, unit: 'ms' },
    { label: '抖动', value: fmt(s.jitterMs, 0), unit: 'ms' },
  ]
})

/* 多主机统计 */
const onlineCount = computed(() => multiResults.value.filter(r => r.alive).length)
const onlinePct = computed(() => multiResults.value.length ? 100 * onlineCount.value / multiResults.value.length : 0)
const multiKpis = computed<Kpi[]>(() => {
  const alive = onlineCount.value
  const scanned = multiResults.value.length
  if (tab.value === 'subnet') {
    // 网段：目标=当前正在探测的主机，已扫=已完成主机数，在线率按已扫计算（未开始全 0）
    return [
      { label: '网段', value: target.value.trim() || '—' },
      { label: '目标', value: currentTarget.value || '—' },
      { label: '已扫', value: String(scanned) },
      { label: '在线', value: String(alive), cls: 'ok' },
      { label: '离线', value: String(scanned - alive), cls: scanned - alive > 0 ? 'bad' : '' },
      { label: '在线率', value: fmt(scanned ? 100 * alive / scanned : 0, 0), unit: '%' },
    ]
  }
  return [
    { label: '网段', value: scanned ? String(scanned) : '—' },
    { label: '目标', value: scanned ? String(scanned) : '—' },
    { label: '已扫', value: String(scanned) },
    { label: '在线', value: String(alive), cls: 'ok' },
    { label: '离线', value: String(scanned - alive), cls: scanned - alive > 0 ? 'bad' : '' },
    { label: '在线率', value: fmt(onlinePct.value, 0), unit: '%' },
  ]
})
const multiBars = computed<Bar[]>(() => {
  const on = multiResults.value.filter(r => r.alive).slice(0, 16)
  return on.map(r => ({ label: lastOctet(r.target), value: r.avgMs, color: '#34d399', title: `${r.target} · ${fmt(r.avgMs, 0)} ms` }))
})
// 批量列表：过滤空行与 # 注释行（与参考程序一致）
const batchLines = computed(() => target.value.split(/\r?\n/).map(s => s.trim()).filter(s => s && !s.startsWith('#')))
// 扫描进行中：批量页签先以待测灰格展示主机地图
const pendingHosts = computed(() => (loading2.value && tab.value === 'batch' ? batchLines.value : []).map(ip => ({ n: lastOctet(ip), ip, alive: false, avg: 0, pending: true })))
// CIDR 展开为主机地图单元（/24 及更小，最多 255 格，与参考一致）
function expandCidr(c: string): string[] {
  const m = c.match(/^(\d{1,3}(?:\.\d{1,3}){3})\/(\d{1,2})$/)
  if (!m) return []
  const p = Number(m[2])
  if (p < 24) return []
  const parts = m[1].split('.').map(Number)
  if (parts.some(n => !Number.isFinite(n) || n < 0 || n > 255)) return []
  const base = (((parts[0] << 24) >>> 0) + (parts[1] << 16) + (parts[2] << 8) + parts[3]) >>> 0
  const size = Math.pow(2, 32 - p)
  const out: string[] = []
  for (let i = 1; i < size - 1 && out.length < 255; i++) {
    const n = (base + i) >>> 0
    out.push([(n >>> 24) & 255, (n >>> 16) & 255, (n >>> 8) & 255, n & 255].join('.'))
  }
  return out
}
// 网段主机地图：固定 1-255 格，未列入本次 CIDR 的格子保持「待测/跳过」灰态，结果按 IP 回填
const subnetCells = computed(() => {
  const ips = expandCidr(target.value.trim())
  if (!ips.length) return []
  const prefix = ips[0].split('.').slice(0, 3).join('.')
  const candidates = new Set(ips)
  const done = new Map(multiResults.value.map(r => [r.target, r]))
  return Array.from({ length: 255 }, (_, i) => {
    const n = i + 1
    const ip = `${prefix}.${n}`
    const r = done.get(ip)
    return {
      n: String(n),
      ip,
      alive: r?.alive || false,
      avg: Math.round(r?.avgMs || 0),
      pending: !r,
      skip: !r && !candidates.has(ip),
    }
  })
})
const hostMap = computed(() => {
  if (tab.value === 'subnet') return subnetCells.value
  return multiResults.value.length
    ? multiResults.value.map(r => ({ n: lastOctet(r.target), ip: r.target, alive: r.alive, avg: Math.round(r.avgMs), pending: false }))
    : pendingHosts.value
})
function cellTitle(h: any) {
  if (h.pending) return `${h.ip} · ${h.skip ? '不在本次网段范围（跳过）' : '待测'}`
  return `${h.ip} · ${h.alive ? `在线 · 平均 ${h.avg} ms` : '离线'}`
}
const selHostInfo = computed(() => {
  if (!selHost.value) return ''
  const r = multiResults.value.find(x => x.target === selHost.value)
  if (r) return r.alive ? `在线 · 平均 ${Math.round(r.avgMs)} ms · 丢包 ${Math.round(r.lossPct)}%` : '离线'
  return tab.value === 'subnet' ? '待测/跳过' : ''
})

/* ---- 网卡下拉（复用 NetopsLocalSettings 快照，物理网卡在前、VPN/虚拟网卡在后） ---- */
const parseJsonList = (s: string) => { try { const v = JSON.parse(s); return Array.isArray(v) ? v : v ? [v] : [] } catch { return [] } }
const VIRTUAL_RE = /(vpn|tap|tun|virtual|vmware|virtualbox|hyper-v|loopback|zerotier|tailscale|wireguard|ppp|bluetooth|蓝牙|虚拟)/i
const WIRELESS_RE = /(wi-?fi|wlan|wireless|无线)/i
async function loadAdapters() {
  try {
    const s = await NetopsLocalSettings()
    const ad = parseJsonList(s.adapters)
    const ip = parseJsonList(s.ip)
    const rows = ad.map((a: any) => {
      const r = ip.find((x: any) => x.InterfaceAlias === a.Name)
      const desc = String(a.InterfaceDescription || '')
      const name = String(a.Name || '')
      return {
        name,
        ip: r?.IPAddress || '',
        up: a.Status === 'Up',
        virt: VIRTUAL_RE.test(desc) || VIRTUAL_RE.test(name),
        wifi: WIRELESS_RE.test(desc) || WIRELESS_RE.test(name),
      }
    }).filter((a: any) => a.name)
    // 物理网卡优先，其次 VPN/虚拟；同组内已连接且有 IPv4 的优先
    rows.sort((a: any, b: any) => Number(a.virt) - Number(b.virt) || Number(b.up) - Number(a.up) || Number(!!b.ip) - Number(!!a.ip))
    const mainName = rows.find((a: any) => !a.virt && a.up && a.ip)?.name || rows.find((a: any) => a.ip)?.name || ''
    ifaces.value = rows.map((a: any) => ({
      name: a.name,
      ip: a.ip,
      label: `${a.virt ? '[虚拟]' : a.wifi ? '[无线]' : '[有线]'} ${a.name}${a.ip ? ` (${a.ip})` : ''}${a.name === mainName ? ' · 主' : ''}`,
    }))
    if (!ifaces.value.some(a => a.name === iface.value)) iface.value = mainName || ifaces.value[0]?.name || ''
    applyIface()
  } catch { /* 网卡快照不可用时保留手填网段 */ }
}
function applyIface() {
  const a = ifaces.value.find(x => x.name === iface.value)
  if (a?.ip) target.value = `${a.ip.split('.').slice(0, 3).join('.')}.0/24`
}
watch(tab, v => {
  if (v === 'subnet' && !ifaces.value.length) loadAdapters()
  // TCP Ping 参考默认目标为域名；从网段/空白切来时给出可直连示例
  if (v === 'tcp' && (!target.value.trim() || target.value.includes('/') || target.value.trim() === '223.5.5.5')) target.value = 'www.baidu.com'
})

/* ---- 探测控制（保留原有调用与清理逻辑） ---- */
async function poll() {
  if (!jobId.value) return
  try {
    st.value = await NetopsPingStatus(jobId.value)
    if (!st.value.running && timer) { clearInterval(timer); timer = null }
    if (logEl.value) logEl.value.scrollTop = logEl.value.scrollHeight
  } catch (e: any) {
    error.value = e?.message || String(e)
    if (timer) { clearInterval(timer); timer = null }
    st.value.running = false
  }
}
/* 网段扫描：后端 NetopsPingMultiStart 作业（对应参考 sping:cell/progress），前端轮询回填 */
async function pollMulti() {
  if (!multiJobId.value) return
  try {
    const s = await NetopsPingMultiStatus(multiJobId.value)
    multiResults.value = s.results || []
    multiTotal.value = s.total || 0
    currentTarget.value = s.current || ''
    if (s.error) error.value = s.error
    if (!s.running) {
      if (multiTimer) { clearInterval(multiTimer); multiTimer = null }
      loading2.value = false
      if (s.stopped) error.value = `已停止：已扫 ${s.scanned}/${s.total} 台`
    }
  } catch (e: any) {
    error.value = e?.message || String(e)
    if (multiTimer) { clearInterval(multiTimer); multiTimer = null }
    loading2.value = false
  }
}
async function startSubnet() {
  const ips = expandCidr(target.value.trim())
  clear()
  if (!ips.length) { error.value = '网段格式错误，例：192.168.1.0/24（仅支持 /24~/32，且网段内需有可扫描主机）'; return }
  loading2.value = true
  try {
    const pk = Math.max(1, Math.min(100, packets.value || 1))
    const tm = Math.max(1, Math.min(10, timeoutSec.value || 2)) * 1000
    const conc = Math.max(1, Math.min(256, threads.value || 50))
    multiJobId.value = await NetopsPingMultiStart(target.value.trim(), pk, tm, size.value, conc)
    multiTimer = setInterval(pollMulti, 400)
    await pollMulti()
  } catch (e: any) {
    error.value = e?.message || String(e)
    loading2.value = false
  }
}
async function start() {
  if (tab.value === 'subnet') { await startSubnet(); return }
  clear()
  const multiPayload = tab.value === 'batch' ? batchLines.value.join('\n') : target.value.trim()
  if (!multiPayload) {
    error.value = tab.value === 'batch' ? '请输入主机列表（每行一个，# 开头为注释）' : tab.value === 'subnet' ? '请输入网段（如 192.168.1.0/24）' : '请输入目标主机'
    return
  }
  if (!isMulti.value && tab.value !== 'cont' && tab.value !== 'tcp' && (count.value < 1 || count.value > 100)) { error.value = '次数需在 1–100'; return }
  if (tab.value === 'tcp' && (!tcpPort.value || tcpPort.value < 1 || tcpPort.value > 65535)) { error.value = '端口无效（1–65535）'; return }
  if (tab.value === 'tcp' && (!tcpCount.value || tcpCount.value < 1 || tcpCount.value > 1000)) { error.value = '次数需在 1–1000'; return }
  try {
    if (isMulti.value) {
      loading2.value = true
      multiResults.value = await NetopsPingMulti(multiPayload, count.value, timeout.value, size.value, concurrency.value)
      return
    }
    const c = tab.value === 'cont' ? 0 : tab.value === 'tcp' ? tcpCount.value : count.value
    const port = tab.value === 'tcp' ? tcpPort.value : 0
    const gap = Math.max(100, Math.min(10000, interval.value || 1000))
    const toMs = tab.value === 'tcp' ? Math.max(1, Math.min(30, tcpTimeoutSec.value || 3)) * 1000 : timeout.value
    jobId.value = await NetopsPingStart(target.value.trim(), c, gap, toMs, size.value, port)
    st.value.running = true
    timer = setInterval(poll, 500)
    await poll()
  } catch (e: any) {
    error.value = e?.message || String(e)
    st.value.running = false
  } finally {
    loading2.value = false
  }
}
function stop() {
  if (multiJobId.value) NetopsPingMultiStop(multiJobId.value).catch((e: any) => { error.value = e?.message || String(e) })
  if (jobId.value) NetopsPingStop(jobId.value).catch((e: any) => { error.value = e?.message || String(e) })
}
function clear() {
  if (timer) { clearInterval(timer); timer = null }
  if (multiTimer) { clearInterval(multiTimer); multiTimer = null }
  if (jobId.value) NetopsPingStop(jobId.value).catch(() => {})
  if (multiJobId.value) NetopsPingMultiStop(multiJobId.value).catch(() => {})
  jobId.value = ''
  multiJobId.value = ''
  multiTotal.value = 0
  error.value = ''
  loading2.value = false
  selHost.value = ''
  currentTarget.value = ''
  multiResults.value = []
  st.value = emptyState()
}
function exportCsv() {
  const rows: string[][] = isMulti.value
    ? [['target', 'alive', 'sent', 'received', 'lossPct', 'avgMs', 'minMs', 'maxMs'], ...multiResults.value.map(r => [r.target, String(r.alive), String(r.sent), String(r.received), String(r.lossPct), String(r.avgMs), String(r.minMs), String(r.maxMs)])]
    : [['seq', 'rttMs', 'ok'], ...samples.value.map(s => [String(s.seq), String(s.rttMs), String(s.ok)])]
  const blob = new Blob(['\uFEFF' + rows.map(r => r.join(',')).join('\n')], { type: 'text/csv' })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = 'ping.csv'
  a.click()
  URL.revokeObjectURL(a.href)
}
const canExportLog = computed(() => (isMulti.value ? multiResults.value.length > 0 : ((st.value.log || []).length > 0 || samples.value.length > 0)))
function exportLog() {
  if (!canExportLog.value) return
  const text = isMulti.value
    ? multiResults.value.map(r => `${r.target}\t${r.alive ? '在线' : '离线'}\t平均${fmt(r.avgMs, 0)}ms\t丢包${fmt(r.lossPct, 0)}%`).join('\n')
    : (st.value.log || []).join('\n')
  const blob = new Blob(['\uFEFF' + text], { type: 'text/plain' })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = 'ping-日志.txt'
  a.click()
  URL.revokeObjectURL(a.href)
}
onUnmounted(() => {
  if (timer) clearInterval(timer)
  if (multiTimer) clearInterval(multiTimer)
  if (jobId.value) NetopsPingStop(jobId.value).catch(() => {})
  if (multiJobId.value) NetopsPingMultiStop(multiJobId.value).catch(() => {})
})
</script>

<style scoped>
/* 深色海军蓝 + 青绿色仪表配色；浅色主题自动适配 */
.pt {
  --pt-bg1: #0b1220;
  --pt-panel: #111c30;
  --pt-panel-2: #182741;
  --pt-line: rgba(148, 163, 184, .18);
  --pt-line-soft: rgba(148, 163, 184, .10);
  --pt-text: #e6edf7;
  --pt-muted: #8fa3bf;
  --pt-cyan: #2dd4bf;
  --pt-cyan-dim: rgba(45, 212, 191, .12);
  --pt-green: #34d399;
  --pt-amber: #fbbf24;
  --pt-rose: #fb7185;
  --pt-font: var(--font-mono, 'JetBrains Mono Variable', monospace);
  display: flex;
  flex-direction: column;
  gap: 8px;
  height: 100%;
  min-height: 0;
  overflow-y: auto;
  padding: 2px;
  color: var(--pt-text);
}
:root[data-theme="light"] .pt {
  --pt-bg1: #f4f6fa;
  --pt-panel: #ffffff;
  --pt-panel-2: #eef2f7;
  --pt-line: rgba(15, 23, 42, .14);
  --pt-line-soft: rgba(15, 23, 42, .08);
  --pt-text: #0f172a;
  --pt-muted: #5b6b82;
  --pt-cyan: #0d9488;
  --pt-cyan-dim: rgba(13, 148, 136, .10);
  --pt-green: #059669;
  --pt-amber: #d97706;
  --pt-rose: #e11d48;
}

/* tab 条 */
.pt-tabs { display: flex; gap: 6px; flex-wrap: wrap; flex: 0 0 auto; }
.pt-tab {
  padding: 6px 14px; border-radius: 8px; border: 1px solid var(--pt-line);
  background: transparent; color: var(--pt-muted); cursor: pointer; font-size: 13px;
  transition: background-color .15s ease, color .15s ease, border-color .15s ease;
}
.pt-tab:hover { color: var(--pt-text); border-color: rgba(45, 212, 191, .4); }
.pt-tab.active { background: var(--pt-cyan-dim); border-color: var(--pt-cyan); color: var(--pt-text); font-weight: 600; }

/* 卡片 / 参数 */
.card { border: 1px solid var(--pt-line); border-radius: 10px; background: var(--pt-panel); padding: 10px 12px; display: flex; flex-direction: column; min-height: 0; overflow: hidden; }
.pt-ctrl { gap: 8px; flex: 0 0 auto; }
.row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.row label { font-size: 12px; color: var(--pt-muted); white-space: nowrap; }
.inp { border: 1px solid var(--pt-line); background: var(--pt-panel-2); color: var(--pt-text); border-radius: 8px; padding: 6px 10px; font-size: 13px; outline: none; min-width: 0; }
.inp:focus { border-color: var(--pt-cyan); }
.inp.grow { flex: 1; min-width: 140px; }
.inp.iface { max-width: 320px; }
.inp.num { width: 72px; }
.inp.area { width: 100%; min-height: 88px; resize: vertical; font-family: var(--pt-font); font-size: 12px; line-height: 1.45; }
.inp:disabled { opacity: .55; cursor: not-allowed; }
.unit { font-size: 11px; color: var(--pt-muted); }
.spacer { flex: 1; }
.actions { display: flex; gap: 8px; margin-left: auto; }
.chip { border: 1px solid var(--pt-line); background: transparent; color: var(--pt-muted); border-radius: 999px; padding: 4px 10px; font-size: 11px; cursor: pointer; transition: background-color .15s ease, color .15s ease, border-color .15s ease; }
.chip:hover:not(:disabled), .chip.on { color: var(--pt-text); border-color: rgba(45, 212, 191, .4); background: var(--pt-cyan-dim); }
.chip:disabled { opacity: .45; cursor: not-allowed; }
.btn { padding: 6px 16px; border-radius: 8px; border: 1px solid var(--pt-cyan); background: var(--pt-cyan); color: #042f2e; font-weight: 600; cursor: pointer; white-space: nowrap; transition: box-shadow .15s ease, background-color .15s ease; }
.btn:hover:not(:disabled) { box-shadow: 0 0 10px rgba(45, 212, 191, .35); }
.btn.ghost { background: transparent; color: var(--pt-text); border-color: var(--pt-line); font-weight: 400; }
.btn.ghost:hover:not(:disabled) { border-color: var(--pt-muted); box-shadow: none; }
.btn.danger { background: var(--pt-rose); border-color: var(--pt-rose); color: #fff; }
.btn:disabled { opacity: .55; cursor: not-allowed; box-shadow: none; }
.err { margin: 0; color: var(--pt-rose); font-size: 12px; }
.hint { margin: 0; color: var(--pt-muted); font-size: 11px; word-break: break-all; }

/* KPI 行 */
.metrics { flex: 0 0 auto; display: grid; grid-template-columns: repeat(6, 1fr); gap: 8px; }
.metrics.cont { grid-template-columns: repeat(7, 1fr); }
.metric { padding: 8px 10px; border-radius: 10px; border: 1px solid var(--pt-line); background: var(--pt-panel); display: flex; flex-direction: column; gap: 2px; min-width: 0; }
.metric span { font-size: 10px; color: var(--pt-muted); letter-spacing: .5px; text-transform: uppercase; }
.metric b { font-size: 15px; font-family: var(--pt-font); white-space: nowrap; }
.metric b small { margin-left: 2px; font-size: 11px; color: var(--pt-muted); font-weight: 500; }
.metric b.ok { color: var(--pt-green); }
.metric b.bad { color: var(--pt-rose); }
.metric b.warn { color: var(--pt-amber); }

/* 区块标题 / 图例 */
.sec { flex: 0 0 auto; font-family: var(--pt-font); font-size: 10px; letter-spacing: 1px; text-transform: uppercase; color: var(--pt-muted); margin-bottom: 6px; }
.sec-row { flex: 0 0 auto; display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-bottom: 4px; flex-wrap: wrap; }
.sec-row .sec { margin-bottom: 0; }
.sec-sub { font-size: 10px; color: var(--pt-muted); font-family: var(--pt-font); letter-spacing: .5px; }
.legend { display: flex; align-items: center; gap: 6px; font-size: 10px; color: var(--pt-muted); font-family: var(--pt-font); }
.lg { display: inline-block; width: 8px; height: 8px; border-radius: 2px; margin-right: 2px; }
.lg.green { background: #34d399; }
.lg.cyan { background: #2dd4bf; }
.lg.amber { background: #fbbf24; }
.lg.rose { background: #fb7185; }
.lg.gray { background: #94a3b8; }
.tip { flex: 0 0 auto; margin: 0; text-align: center; font-size: 11px; color: var(--pt-muted); line-height: 1.4; }
.empty { flex: 1; display: flex; align-items: center; justify-content: center; color: var(--pt-muted); font-size: 12px; text-align: center; padding: 8px; }

/* 可视化布局 */
.viz-single { display: flex; flex-direction: column; gap: 8px; flex: 1; min-height: 0; }
.viz-top { display: grid; grid-template-columns: 180px 1fr 170px; gap: 8px; flex: 1.15; min-height: 180px; }
.viz-bottom { display: grid; grid-template-columns: 1.35fr 1fr; gap: 8px; flex: 1; min-height: 160px; }
.viz-cont { display: grid; grid-template-columns: 1fr 200px; gap: 8px; flex: 1; min-height: 240px; }
.viz-tcp { display: grid; grid-template-columns: 170px 1fr 200px; gap: 8px; flex: 1; min-height: 220px; }
.gauge-wrap, .ring-wrap { flex: 1; min-height: 0; display: flex; align-items: center; justify-content: center; }
.latency .pt-curve, .viz-cont .main .pt-curve, .viz-tcp .main .pt-curve { flex: 1; min-height: 0; }
.bars .pt-bars { flex: 1; min-height: 0; }
.jitter-mini { flex: 0 0 64px; margin-bottom: 4px; }
.jitter-block { flex: 0 0 76px; width: 100%; min-height: 0; display: flex; flex-direction: column; margin-top: 4px; }
.jitter-sec { margin-bottom: 2px; }

/* 运行指示 */
.pulse { flex: 0 0 auto; display: flex; align-items: center; justify-content: center; gap: 6px; font-size: 11px; color: var(--pt-muted); font-family: var(--pt-font); }
.pulse .dot { width: 7px; height: 7px; border-radius: 50%; background: var(--pt-muted); }
.pulse.on { color: var(--pt-cyan); }
.pulse.on .dot { background: var(--pt-cyan); box-shadow: 0 0 10px var(--pt-cyan); animation: pt-blink 1s ease infinite; }
@keyframes pt-blink { 50% { opacity: .35; } }

/* 原始输出 */
.log-body { flex: 1; min-height: 80px; margin: 0; padding: 10px; overflow: auto; border-radius: 8px; border: 1px solid var(--pt-line); background: var(--pt-bg1); color: var(--pt-text); font-family: var(--pt-font); font-size: 12px; line-height: 1.5; white-space: pre-wrap; word-break: break-all; }
.log-body.small { font-size: 11px; min-height: 60px; max-height: 180px; }

/* 多主机 */
.pt-multi { display: flex; flex-direction: column; gap: 8px; flex: 1; min-height: 0; }
.viz { display: grid; grid-template-columns: 1fr 200px; gap: 8px; flex: 0 0 auto; min-height: 200px; }
.viz.batch { grid-template-columns: 1.2fr 1fr; }
.charts { display: grid; grid-template-rows: 1fr 1.2fr; gap: 8px; }
.chart-block { display: flex; flex-direction: column; min-height: 0; }
.chart-block .pt-bars { flex: 1; min-height: 0; }
.viz .side { align-items: center; }
.grid-card { flex: 0 0 auto; }
.grid-card.subnet { flex: 1; min-height: 0; }
.grid-card.subnet .grid-255 { flex: 1; max-height: none; grid-auto-rows: minmax(24px, 1fr); }
.grid-card.subnet .cell { font-size: 11px; }
.grid-255 { display: grid; grid-template-columns: repeat(32, minmax(0, 1fr)); grid-auto-rows: 22px; gap: 2px; padding: 2px; max-height: 220px; overflow: auto; }
.cell { min-height: 0; border-radius: 3px; border: 1px solid var(--pt-line-soft); background: var(--pt-panel-2); font-size: 9px; font-family: var(--pt-font); color: var(--pt-muted); display: flex; align-items: center; justify-content: center; cursor: pointer; padding: 0; transition: transform .12s ease, background-color .15s ease; }
.cell.alive { background: linear-gradient(135deg, #34d399d9, #2dd4bfb3); color: #042f2e; border-color: transparent; font-weight: 700; }
.cell.dead { background: rgba(251, 113, 133, .18); color: var(--pt-rose); }
.cell.pending { background: rgba(148, 163, 184, .14); color: var(--pt-muted); }
.cell:hover { transform: scale(1.12); z-index: 2; }
.cell.sel { outline: 1px solid var(--pt-cyan); outline-offset: 1px; z-index: 3; }
.cell-detail { padding: 4px 10px; border-radius: 6px; border: 1px solid rgba(45, 212, 191, .35); background: var(--pt-cyan-dim); color: var(--pt-text); font-size: 11px; font-family: var(--pt-font); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 320px; }
.table-card { flex: 1; min-height: 160px; }
.table-wrap { flex: 1; min-height: 0; overflow: auto; border: 1px solid var(--pt-line); border-radius: 8px; }
.tbl { width: 100%; border-collapse: collapse; font-size: 12px; }
.tbl th, .tbl td { padding: 7px 10px; border-bottom: 1px solid var(--pt-line-soft); text-align: left; white-space: nowrap; }
.tbl th { position: sticky; top: 0; background: var(--pt-panel-2); color: var(--pt-muted); font-weight: 600; font-size: 11px; z-index: 1; }
.tbl tr.online td:nth-child(3) { color: var(--pt-green); font-weight: 700; }
.tbl tr.offline td:nth-child(3) { color: var(--pt-rose); font-weight: 700; }
.tbl tbody tr:hover td { background: var(--pt-cyan-dim); }

/* 空 / 加载态 */
.state-loading, .state-empty { flex: 1; display: flex; align-items: center; justify-content: center; gap: 10px; color: var(--pt-muted); font-size: 13px; padding: 40px 8px; }
.spinner { width: 16px; height: 16px; border-radius: 50%; border: 2px solid var(--pt-line); border-top-color: var(--pt-cyan); animation: pt-spin .8s linear infinite; }
@keyframes pt-spin { to { transform: rotate(360deg); } }

/* 内联图表组件（:deep 穿透 scoped） */
.pt :deep(.pt-ring) { display: flex; flex-direction: column; align-items: center; gap: 4px; color: var(--pt-text); }
.pt :deep(.pt-ring-svg) { display: block; overflow: visible; }
.pt :deep(.pt-ring-arc) { transition: stroke-dasharray .3s ease; }
.pt :deep(.pt-ring-num) { font-size: 26px; font-weight: 700; font-family: var(--pt-font); }
.pt :deep(.pt-ring-label) { font-size: 13px; font-weight: 600; }
.pt :deep(.pt-ring-sub) { font-size: 11px; color: var(--pt-muted); font-family: var(--pt-font); text-align: center; }
.pt :deep(.pt-curve) { width: 100%; height: 100%; min-height: 0; color: var(--pt-muted); display: block; }
.pt :deep(.pt-curve.compact) { min-height: 40px; }
.pt :deep(.pt-bars) { width: 100%; height: 100%; min-height: 0; color: var(--pt-muted); display: block; }
.pt :deep(.pt-axis) { font-size: 9px; font-family: var(--pt-font); fill-opacity: .6; }
.pt :deep(.pt-pulse) { display: flex; align-items: flex-end; gap: 1px; width: 100%; height: 40px; min-height: 28px; padding: 4px 6px; border-radius: 8px; background: var(--pt-line-soft); border: 1px solid var(--pt-line-soft); box-sizing: border-box; margin-top: 4px; flex: 0 0 auto; }
.pt :deep(.pt-pulse-cell) { flex: 1 1 0; min-width: 2px; max-width: 24px; border-radius: 3px 3px 1px 1px; transition: height .22s ease, background-color .15s ease; }
.pt :deep(.pt-pulse-cell.fail) { opacity: .85; }
.pt :deep(.pt-pulse-cell:hover) { filter: brightness(1.12); }
.pt :deep(.pt-pulse-empty) { flex: 1; display: flex; align-items: center; justify-content: center; font-size: 11px; color: var(--pt-muted); font-family: var(--pt-font); }

/* 键盘焦点 */
.pt :focus-visible { outline: 2px solid var(--pt-cyan); outline-offset: 2px; }
.pt .inp:focus-visible { outline: none; border-color: var(--pt-cyan); box-shadow: 0 0 0 3px var(--pt-cyan-dim); }

/* 响应式 */
@media (max-width: 980px) {
  .viz-top { grid-template-columns: 1fr 1fr; }
  .viz-top .latency { grid-column: 1 / -1; order: -1; min-height: 180px; }
  .viz-tcp { grid-template-columns: 1fr 1fr; }
  .viz-tcp .main { grid-column: 1 / -1; order: -1; min-height: 180px; }
  .metrics, .metrics.cont { grid-template-columns: repeat(auto-fit, minmax(110px, 1fr)); }
}
@media (max-width: 640px) {
  .viz-top, .viz-bottom, .viz-cont, .viz-tcp, .viz, .viz.batch { grid-template-columns: 1fr; }
  .viz-top .latency, .viz-tcp .main { order: 0; }
  .grid-255 { grid-template-columns: repeat(16, minmax(0, 1fr)); }
  .actions { margin-left: 0; width: 100%; }
  .actions .btn { flex: 1; }
}

/* 减少动效 */
@media (prefers-reduced-motion: reduce) {
  .pt *, .pt :deep(*) { animation: none !important; transition: none !important; }
}
</style>