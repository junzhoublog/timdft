<template>
  <div class="nop">
    <div class="nop-bar">
      <label>本机网卡<input v-model="iface" class="nop-inp" placeholder="留空=默认网卡" /></label>
      <label>等待(s)<input v-model.number="wait" type="number" class="nop-inp num" /></label>
      <button class="nop-btn ghost" :disabled="!result" @click="exportReport">导出</button>
      <button class="nop-btn" :disabled="loading" @click="run">{{ loading ? '检测中…' : '开始检测' }}</button>
    </div>
    <div class="nop-muted">指定网卡广播 Discover · 多 DHCP 服务器告警。Windows 绑定 UDP 68 才能收 Offer，普通权限会报 10013；未提权时依赖 Npcap 抓包。</div>

    <div v-if="error" class="nop-err">{{ error }}</div>
    <template v-if="d">
      <div class="nop-verdict" :class="d.bad ? 'bad' : d.warn ? 'warn' : 'good'">{{ d.verdict }}</div>
      <div class="nop-kpis">
        <div class="nop-kpi"><span>发现服务器</span><b :class="d.servers.length > 1 ? 'bad' : 'ok'">{{ d.servers.length }}</b></div>
        <div class="nop-kpi"><span>Offer 数</span><b>{{ d.offers.length }}</b></div>
        <div class="nop-kpi"><span>探测网卡</span><b style="font-size:12px">{{ iface || '默认' }}</b></div>
        <div class="nop-kpi"><span>分配 IP</span><b style="font-size:12px">{{ d.offers[0]?.offeredIp || '—' }}</b></div>
      </div>

      <div class="nop-grid">
        <div class="nop-panel">
          <div class="nop-title">服务器分布</div>
          <svg v-if="d.servers.length" viewBox="0 0 120 120" class="nop-ring" style="width:140px;height:140px">
            <g v-for="(s, i) in pie" :key="s.server">
              <path :d="s.path" fill="currentColor" :fill-opacity="0.25 + 0.5 * (i / Math.max(1, pie.length))" />
            </g>
            <circle cx="60" cy="60" r="26" fill="var(--el-bg-color, #fff)" />
            <text x="60" y="64" text-anchor="middle" font-size="14" font-weight="700" fill="currentColor">{{ d.servers.length }}</text>
          </svg>
          <div v-else class="nop-muted">开始后展示 DHCP 服务器占比</div>
          <table class="nop-tbl" v-if="d.servers.length">
            <tr><th>服务器</th><th>Offer 数</th></tr>
            <tr v-for="s in serverCounts" :key="s.server"><td>{{ s.server }}</td><td>{{ s.count }}</td></tr>
          </table>
        </div>
        <div class="nop-panel">
          <div class="nop-title">租约时长（小时）</div>
          <svg v-if="d.leaseHours.length" viewBox="0 0 300 110" class="nop-bars">
            <line x1="20" y1="90" x2="295" y2="90" stroke="currentColor" stroke-opacity=".3" />
            <g v-for="(b, i) in leaseBars" :key="i">
              <rect :x="26 + i * 40" :y="90 - b.h" width="24" :height="b.h" fill="currentColor" fill-opacity=".65" />
              <text :x="38 + i * 40" y="100" font-size="7" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ b.label }}</text>
              <text :x="38 + i * 40" :y="86 - b.h" font-size="7" text-anchor="middle" fill="currentColor">{{ b.hours }}</text>
            </g>
          </svg>
          <div v-else class="nop-muted">开始后展示各服务器租约（小时）</div>
        </div>
      </div>

      <div class="nop-panel">
        <div class="nop-title">Offer 明细 · {{ d.offers.length }} 条</div>
        <table class="nop-tbl">
          <tr><th>服务器</th><th>分配 IP</th><th>掩码</th><th>网关</th><th>DNS</th><th>租约秒</th><th>类型</th></tr>
          <tr v-for="(o, i) in d.offers" :key="i">
            <td>{{ o.serverId || o.from }}</td><td>{{ o.offeredIp }}</td><td>{{ o.mask }}</td>
            <td>{{ o.gateway }}</td><td>{{ o.dns }}</td><td>{{ o.lease }}</td><td>{{ o.type }}</td>
          </tr>
          <tr v-if="!d.offers.length"><td colspan="7" class="nop-muted">未收到 Offer。若出现多台服务器，请核实是否存在私接 DHCP。</td></tr>
        </table>
      </div>

      <div class="nop-panel" v-if="d.hints.length">
        <div class="nop-title">提示</div>
        <ul class="nop-sugs"><li v-for="(h, i) in d.hints" :key="i">{{ h.replace(/^\[dhcp\]\s*/, '') }}</li></ul>
      </div>
    </template>
    <div v-else-if="!loading" class="nop-muted">选择网卡后开始检测</div>

    <div class="nop-panel">
      <div class="nop-title">运行日志</div>
      <pre class="nop-log">{{ result?.raw || '发送 Discover…' }}</pre>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NetopsPSRun } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { parseDhcp } from './parse'
import { downloadText, stamp } from './export'
import './netops.css'

const iface = ref('')
const wait = ref(8)
const loading = ref(false)
const error = ref('')
const result = ref<any>(null)
const d = computed(() => (result.value && !result.value.error ? parseDhcp(result.value) : null))
const serverCounts = computed(() => {
  const m = new Map<string, number>()
  for (const o of d.value?.offers || []) {
    const k = o.serverId || o.from
    m.set(k, (m.get(k) || 0) + 1)
  }
  return [...m.entries()].map(([server, count]) => ({ server, count }))
})
const pie = computed(() => {
  const list = serverCounts.value
  const total = list.reduce((a, b) => a + b.count, 0) || 1
  let acc = 0
  return list.map(s => {
    const a0 = (acc / total) * Math.PI * 2 - Math.PI / 2
    acc += s.count
    const a1 = (acc / total) * Math.PI * 2 - Math.PI / 2
    const x0 = 60 + 52 * Math.cos(a0), y0 = 60 + 52 * Math.sin(a0)
    const x1 = 60 + 52 * Math.cos(a1), y1 = 60 + 52 * Math.sin(a1)
    const large = s.count / total > 0.5 ? 1 : 0
    return { server: s.server, path: `M60 60 L${x0.toFixed(2)} ${y0.toFixed(2)} A52 52 0 ${large} 1 ${x1.toFixed(2)} ${y1.toFixed(2)} Z` }
  })
})
const leaseBars = computed(() => {
  const list = (d.value?.leaseHours || []).slice(0, 6)
  const max = Math.max(1, ...list.map(l => l.hours))
  return list.map(l => ({ label: l.server.split('.').slice(-1)[0], hours: l.hours, h: Math.max(2, Math.round(70 * l.hours / max)) }))
})

async function run() {
  loading.value = true
  error.value = ''
  result.value = null
  try {
    const name = iface.value.trim().replace(/"/g, '')
    const seconds = Math.max(2, Math.min(60, wait.value || 8))
    const extra = `-Wait ${seconds}` + (name ? ` -Iface "${name}"` : '')
    const r = await NetopsPSRun('dhcp', '', extra)
    result.value = r
    if (r.error) error.value = r.error
  } catch (e: any) {
    error.value = e?.message || String(e)
  } finally {
    loading.value = false
  }
}

function exportReport() {
  if (!d.value) return
  const rows = d.value.offers.map(o => `${o.serverId || o.from}\t${o.offeredIp}\t${o.mask}\t${o.gateway}\t${o.dns}\t${o.lease}`).join('\n')
  downloadText(`DHCP检测-${stamp()}.txt`, `${d.value.verdict}\n\n服务器\t分配IP\t掩码\t网关\tDNS\t租约秒\n${rows}\n\n${result.value?.raw || ''}`)
}
</script>