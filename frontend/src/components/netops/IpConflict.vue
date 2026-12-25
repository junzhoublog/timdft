<template>
  <div class="nop">
    <div class="nop-panel">
      <div class="nop-title">检测配置</div>
      <div class="nop-bar">
        <label>网卡<input v-model="iface" class="nop-inp" placeholder="自动" /></label>
        <label>IP 范围<input v-model="range" class="nop-inp wide" placeholder="192.168.1.0/24 或 192.168.1.1-254" /></label>
        <label>并发<input v-model.number="concurrency" type="number" class="nop-inp num" /></label>
        <label>超时(ms)<input v-model.number="timeout" type="number" class="nop-inp num" /></label>
        <button class="nop-btn ghost" :disabled="!result" @click="exportReport">导出</button>
        <button class="nop-btn" :disabled="loading" @click="run">{{ loading ? '检测中…' : '开始检测' }}</button>
      </div>
      <div class="nop-muted">同一 IP 出现多个 MAC，或本机 IP 的 ARP MAC 与网卡物理地址不一致时判定为冲突。SendARP + Ping 交叉探测，无需 Npcap。</div>
    </div>

    <div v-if="error" class="nop-err">{{ error }}</div>
    <template v-if="d">
      <div class="nop-verdict" :class="d.bad ? 'bad' : 'good'">{{ d.verdict }}</div>
      <div class="nop-kpis">
        <div class="nop-kpi"><span>冲突</span><b :class="d.count ? 'bad' : 'ok'">{{ d.count }}</b></div>
        <div class="nop-kpi"><span>有响应</span><b class="ok">{{ aliveCount }}</b></div>
        <div class="nop-kpi"><span>无响应 / 未测</span><b>{{ d.rows.length - aliveCount }}</b></div>
        <div class="nop-kpi"><span>共 IP 数</span><b>{{ d.targets || d.rows.length }}</b></div>
        <div class="nop-kpi"><span>已探测</span><b>{{ d.inspected || d.rows.length }}</b></div>
        <div class="nop-kpi"><span>网关 MAC 数</span><b :class="d.gatewayMacs > 1 ? 'bad' : ''">{{ d.gatewayMacs || '—' }}</b></div>
      </div>

      <div v-if="d.gwVerdict" class="nop-verdict" :class="d.gwBad ? 'bad' : 'neutral'">{{ d.gwVerdict }}</div>

      <div class="nop-bar">
        <span class="nop-muted">筛选</span>
        <button v-for="f in filters" :key="f" class="nop-chip" :class="{ active: filter === f }" @click="filter = f">{{ f }}</button>
        <span class="nop-muted">检测结果 {{ shown.length }} 条</span>
      </div>

      <div class="nop-panel nop-scroll">
        <table class="nop-tbl">
          <tr><th>IP</th><th>状态</th><th>存活</th><th>MAC</th><th>厂商 / 说明</th></tr>
          <tr v-for="r in shown" :key="r.ip">
            <td>{{ r.ip }}</td>
            <td :class="r.macs.length > 1 ? 'bad' : 'ok'">{{ r.macs.length > 1 ? '冲突' : (r.state || '正常') }}</td>
            <td>{{ r.alive }}</td>
            <td>{{ r.macs.join(' ') || '无 MAC' }}</td>
            <td class="nop-muted">{{ r.vendor || '—' }}</td>
          </tr>
          <tr v-if="!shown.length"><td colspan="5" class="nop-muted">当前筛选下没有结果</td></tr>
        </table>
      </div>
    </template>
    <div v-else-if="!loading" class="nop-muted">配置范围后开始检测</div>

    <div class="nop-panel">
      <div class="nop-title">运行日志</div>
      <pre class="nop-log">{{ result?.raw || '等待检测…' }}</pre>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NetopsPSRun } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { parseConflict } from './parse'
import { downloadText, stamp } from './export'
import './netops.css'

const iface = ref('')
const range = ref('')
const concurrency = ref(50)
const timeout = ref(1000)
const loading = ref(false)
const error = ref('')
const result = ref<any>(null)
const filter = ref('全部')
const filters = ['全部', '冲突', '正常', '仅存活']
const d = computed(() => (result.value && !result.value.error ? parseConflict(result.value) : null))
const aliveCount = computed(() => (d.value?.rows || []).filter(r => /true|yes|1/i.test(r.alive)).length)
const shown = computed(() => {
  const rows = d.value?.rows || []
  if (filter.value === '冲突') return rows.filter(r => r.macs.length > 1 || /冲突/.test(r.state))
  if (filter.value === '正常') return rows.filter(r => r.macs.length === 1)
  if (filter.value === '仅存活') return rows.filter(r => /true|yes|1/i.test(r.alive))
  return rows
})

async function run() {
  loading.value = true
  error.value = ''
  result.value = null
  try {
    const name = iface.value.trim().replace(/"/g, '')
    const workers = Math.max(1, Math.min(256, concurrency.value || 50))
    const timeoutMs = Math.max(50, Math.min(10000, timeout.value || 1000))
    const extra = `-Concurrency ${workers} -TimeoutMs ${timeoutMs}` + (name ? ` -Iface "${name}"` : '')
    const r = await NetopsPSRun('conflict', range.value.trim(), extra)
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
  const rows = d.value.rows.map(r => `${r.ip}\t${r.macs.length > 1 ? '冲突' : r.state}\t${r.alive}\t${r.macs.join(' ')}\t${r.vendor}`).join('\n')
  downloadText(`IP冲突检测-${stamp()}.txt`, `${d.value.verdict}\n网关：${d.value.gwVerdict}\n\nIP\t状态\t存活\tMAC\t厂商\n${rows}\n\n${result.value?.raw || ''}`)
}
</script>