<template>
  <div class="psr">
    <div v-if="result && result.error" class="verdict bad">{{ result.error }}</div>
    <div v-if="verdict" class="verdict-row">
      <svg viewBox="0 0 100 60" class="gauge">
        <path d="M10 55 A40 40 0 0 1 90 55" fill="none" stroke="currentColor" stroke-opacity=".15" stroke-width="8" stroke-linecap="round" />
        <path d="M10 55 A40 40 0 0 1 90 55" fill="none" :stroke="gaugeColor" stroke-width="8" stroke-linecap="round" :stroke-dasharray="`${gaugeVal * 1.256} 200`" />
      </svg>
      <div class="verdict" :class="verdictClass">{{ verdict }}</div>
    </div>

    <div v-if="numKv.length" class="psr-kpis">
      <div v-for="k in numKv.slice(0, 8)" :key="k.key" class="kpi"><span>{{ k.key }}</span><b>{{ k.val }}</b></div>
    </div>

    <div v-if="numKv.length" class="panel">
      <div class="panel-title">数值指标</div>
      <svg viewBox="0 0 300 90" class="bars">
        <line x1="20" y1="80" x2="295" y2="80" stroke="currentColor" stroke-opacity=".3" />
        <g v-for="(b, i) in barKv" :key="b.key">
          <rect :x="24 + i * 26" :y="80 - b.h" width="16" :height="b.h" fill="currentColor" fill-opacity=".65" />
          <text :x="32 + i * 26" y="88" font-size="6" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ short(b.key) }}</text>
        </g>
      </svg>
    </div>

    <div v-for="sec in sections" :key="sec.title" class="panel">
      <div class="panel-title">{{ sec.title }}</div>
      <table class="tbl">
        <tr><th v-for="c in sec.cols" :key="c">{{ c }}</th></tr>
        <tr v-for="(row, i) in sec.rows" :key="i"><td v-for="(cell, j) in row" :key="j">{{ cell }}</td></tr>
      </table>
    </div>

    <div class="panel">
      <div class="panel-title">明细（key = value）</div>
      <table class="tbl">
        <tr v-for="(v, k) in result.kv" :key="k"><td class="k">{{ k }}</td><td>{{ v }}</td></tr>
      </table>
    </div>

    <div class="panel">
      <div class="panel-title">原始输出</div>
      <pre class="log">{{ result.raw || '—' }}</pre>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
const props = defineProps<{ action: string; result: any }>()

const kv = computed(() => props.result?.kv || {})
const raw = computed(() => props.result?.raw || '')
const lines = computed(() => raw.value.split('\n').map(l => l.trim()).filter(Boolean))

const verdict = computed(() => {
  for (const k of Object.keys(kv.value)) if (/verdict|state|summary|判定/.test(k)) return kv.value[k]
  return ''
})
const verdictClass = computed(() => /冲突|冒充|疑似|风暴|环路|私接|异常|fail|error/.test(verdict.value) ? 'bad' : /未发现|正常|ok|未见/.test(verdict.value) ? 'good' : 'neutral')
const gaugeVal = computed(() => verdictClass.value === 'good' ? 100 : verdictClass.value === 'bad' ? 25 : 60)
const gaugeColor = computed(() => verdictClass.value === 'good' ? '#10b981' : verdictClass.value === 'bad' ? '#ef4444' : '#f59e0b')
const numKv = computed(() => Object.entries(kv.value)
  .filter(([, v]) => v !== '' && /^-?[\d.]+$/.test(String(v).trim()))
  .map(([key, v]) => ({ key, val: String(v), num: parseFloat(String(v)) })))
const barKv = computed(() => {
  const list = numKv.value.slice(0, 10)
  const max = Math.max(1, ...list.map(k => Math.abs(k.num)))
  return list.map(k => ({ key: k.key, h: Math.max(2, Math.round(70 * Math.abs(k.num) / max)) }))
})
const short = (k: string) => k.length > 8 ? k.slice(0, 7) + '…' : k

// Per-action structured sections parsed from the CLI raw output.
const sections = computed(() => {
  const out: { title: string; cols: string[]; rows: string[][] }[] = []
  const a = props.action
  if (a === 'session') {
    const rem = lines.value.filter(l => /^remote\s/.test(l)).map(l => l.split(/\s+/).slice(1))
    if (rem.length) out.push({ title: 'Top 远端', cols: ['远端', 'established'], rows: rem })
    const proc = lines.value.filter(l => /^process\s/.test(l)).map(l => { const m = l.match(/^process\s+(.*?)\s+\(pid\s+(\d+)\)\s+established=(\d+)/); return m ? [m[1], m[2], m[3]] : l.split(/\s+/) })
    if (proc.length) out.push({ title: 'Top 进程', cols: ['进程', 'PID', 'established'], rows: proc })
  } else if (a === 'camera') {
    const disc = lines.value.filter(l => /discovered ip=|candidate ip=/.test(l)).map(l => {
      const ip = (l.match(/ip=([\d.]+)/) || [])[1] || ''
      const name = (l.match(/name=(\S+)/) || [])[1] || ''
      const ports = (l.match(/open_ports=\[([^\]]*)\]/) || [])[1] || ''
      const brand = (l.match(/brand_guess=(\S+)/) || [])[1] || ''
      return [ip, name, ports, brand]
    })
    if (disc.length) out.push({ title: '发现设备', cols: ['IP', '名称', '端口', '品牌'], rows: disc })
  } else if (a === 'dhcp') {
    const off = lines.value.filter(l => /^offer from=/.test(l)).map(l => {
      const g = (re: RegExp) => (l.match(re) || [])[1] || ''
      return [g(/from=([\d.]+)/), g(/server_id=([\d.]+)/), g(/offered_ip=([\d.]+)/), g(/gateway=([\d.]+)/), g(/lease_secs=(\d+)/)]
    })
    if (off.length) out.push({ title: 'DHCP Offer', cols: ['来源', 'server_id', '分配IP', '网关', '租期s'], rows: off })
  } else if (a === 'port') {
    const nb = lines.value.filter(l => /chassis=|lldp|cdp/i.test(l) && /=/.test(l)).map(l => [l])
    if (nb.length) out.push({ title: 'LLDP/CDP 邻居', cols: ['邻居信息'], rows: nb })
  } else if (a === 'loop') {
    const tt = (kv.value['pcap_top_talkers'] || '').split(/\s+/).filter(Boolean).map(t => t.split('×'))
    if (tt.length) out.push({ title: 'Top Talkers', cols: ['MAC', '帧数'], rows: tt })
  } else if (a === 'conflict') {
    const rows = lines.value.filter(l => /macs=\[/.test(l)).map(l => {
      const ip = (l.match(/^([\d.]+)/) || [])[1] || ''
      const macs = (l.match(/macs=\[([^\]]*)\]/) || [])[1] || ''
      const vendor = (l.match(/vendor=(.*)$/) || [])[1] || ''
      return [ip, macs, vendor]
    })
    if (rows.length) out.push({ title: 'IP / MAC / 厂商', cols: ['IP', 'MACs', '厂商'], rows })
  } else if (a === 'wifi') {
    const bs = lines.value.filter(l => /BSSID|bssid/.test(l) && /信号|signal|信道|channel/i.test(l)).map(l => [l])
    if (bs.length) out.push({ title: '周边 BSSID', cols: ['信息'], rows: bs })
  }
  return out
})
</script>

<style scoped>
.psr { display: flex; flex-direction: column; gap: 12px; }
.verdict-row { display: flex; align-items: center; gap: 14px; }
.gauge { width: 90px; flex: none; color: var(--el-color-primary, #10b981); }
.verdict { padding: 10px 14px; border-radius: 8px; font-size: 13px; font-weight: 600; border: 1px solid; flex: 1; }
.verdict.good { color: var(--el-color-success, #10b981); border-color: var(--el-color-success, #10b981); background: var(--el-color-success-light-9, rgba(16,185,129,.1)); }
.verdict.bad { color: var(--el-color-danger, #ef4444); border-color: var(--el-color-danger, #ef4444); background: var(--el-color-danger-light-9, rgba(239,68,68,.1)); }
.verdict.neutral { color: inherit; border-color: var(--el-border-color, rgba(127,127,127,.35)); }
.psr-kpis { display: grid; grid-template-columns: repeat(auto-fit, minmax(110px, 1fr)); gap: 10px; }
.kpi { border: 1px solid var(--el-border-color, rgba(127,127,127,.2)); border-radius: 8px; padding: 8px 12px; display: flex; flex-direction: column; }
.kpi span { font-size: 10px; opacity: .6; word-break: break-all; }
.kpi b { font-size: 16px; }
.panel { border: 1px solid var(--el-border-color, rgba(127,127,127,.2)); border-radius: 8px; padding: 12px; }
.panel-title { font-size: 12px; font-weight: 600; opacity: .8; margin-bottom: 8px; }
.bars { width: 100%; color: var(--el-color-primary, #10b981); }
.tbl { border-collapse: collapse; width: 100%; font-size: 12px; }
.tbl th, .tbl td { padding: 4px 10px; border-bottom: 1px solid var(--el-border-color, rgba(127,127,127,.15)); vertical-align: top; text-align: left; }
.tbl td.k { opacity: .6; white-space: nowrap; }
.log { max-height: 240px; overflow-y: auto; font-size: 11px; opacity: .8; white-space: pre-wrap; background: var(--el-fill-color, rgba(127,127,127,.08)); border-radius: 6px; padding: 8px; }
</style>