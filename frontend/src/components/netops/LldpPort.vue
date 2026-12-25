<template>
  <div class="nop">
    <div class="nop-bar">
      <label>监听网卡<input v-model="iface" class="nop-inp" placeholder="留空=默认网卡" /></label>
      <label>时长(秒)<input v-model.number="wait" type="number" class="nop-inp num" /></label>
      <button class="nop-btn ghost" :disabled="!result" @click="exportReport">导出</button>
      <button class="nop-btn" :disabled="loading" @click="run">{{ loading ? '正在监听 LLDP / CDP 通告…' : '开始扫描' }}</button>
    </div>
    <div class="nop-muted">交换机需开启 LLDP / CDP 通告（通常每 30s 一次）。被动监听，不发送任何报文；需 Npcap 抓包驱动。</div>

    <div v-if="error" class="nop-err">{{ error }}</div>
    <template v-if="d">
      <div class="nop-verdict" :class="d.located ? 'good' : d.npcapMissing ? 'bad' : 'warn'">{{ d.verdict }}</div>
      <div v-if="d.wireless" class="nop-verdict warn">当前默认网卡为无线（Wi-Fi）：AP 通常不透传 LLDP/CDP，建议有线接入或在交换机上按本机 MAC 查 MAC 表。</div>

      <div class="nop-kpis">
        <div class="nop-kpi"><span>邻居</span><b :class="d.neighbors.length ? 'ok' : ''">{{ d.neighbors.length }}</b></div>
        <div class="nop-kpi"><span>本机网卡</span><b style="font-size:12px">{{ d.iface || '—' }}</b></div>
        <div class="nop-kpi"><span>本机 IP</span><b style="font-size:12px">{{ d.localIp || '—' }}</b></div>
        <div class="nop-kpi"><span>链路速率</span><b style="font-size:12px">{{ d.linkSpeed || '—' }}</b></div>
        <div class="nop-kpi"><span>网关 MAC</span><b style="font-size:12px">{{ d.gatewayMac || '—' }}</b></div>
      </div>

      <div class="nop-panel">
        <div class="nop-title">接入拓扑</div>
        <div class="nop-topo">
          <div class="nop-node"><b>本机</b>{{ d.iface || '网卡' }}<br />{{ d.localIp }}<br /><span class="nop-muted">{{ d.mac }}</span></div>
          <span class="nop-arrow">──</span>
          <template v-if="d.neighbors.length">
            <div class="nop-node" v-for="(n, i) in d.neighbors" :key="i">
              <b>{{ n.sysname || '交换机' }}</b>{{ n.proto }} · {{ n.chassis || '—' }}<br />管理 IP：{{ n.mgmt || '—' }}
            </div>
            <span class="nop-arrow">──</span>
            <div class="nop-node">
              <b>接入端口</b>{{ d.neighbors[0].port || '—' }}<br /><span class="nop-muted">{{ d.neighbors[0].portdesc }}</span>
              <div style="margin-top:6px"><button class="nop-btn ghost" @click="copyPort">复制端口</button></div>
            </div>
          </template>
          <div v-else class="nop-node nop-muted">等待邻居…<br />未发现端口</div>
        </div>
      </div>

      <div class="nop-panel nop-scroll">
        <div class="nop-title">邻居详情</div>
        <table class="nop-tbl">
          <tr><th>协议</th><th>交换机</th><th>端口</th><th>机箱 ID</th><th>管理 IP</th><th>端口描述</th><th>系统描述</th></tr>
          <tr v-for="(n, i) in d.neighbors" :key="i">
            <td>{{ n.proto }}</td><td>{{ n.sysname || '—' }}</td><td>{{ n.port || '—' }}</td>
            <td>{{ n.chassis || '—' }}</td><td>{{ n.mgmt || '—' }}</td><td>{{ n.portdesc || '—' }}</td>
            <td class="nop-muted">{{ n.sysdesc || '—' }}</td>
          </tr>
          <tr v-if="!d.neighbors.length"><td colspan="7" class="nop-muted">正在被动监听，交换机发出 LLDP/CDP 后会自动显示。可用 -Wait 增大到 40-60。</td></tr>
        </table>
      </div>

      <div class="nop-panel" v-if="d.commands.length">
        <div class="nop-title">方式B：交换机侧核对命令</div>
        <pre class="nop-log">{{ d.commands.join('\n') }}</pre>
      </div>
    </template>
    <div v-else-if="!loading" class="nop-muted">点击开始扫描，定位本机接入端口。</div>

    <div class="nop-panel">
      <div class="nop-title">运行日志</div>
      <pre class="nop-log">{{ result?.raw || '等待…' }}</pre>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NetopsPSRun } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { parsePort } from './parse'
import { downloadText, stamp } from './export'
import './netops.css'

const iface = ref('')
const wait = ref(40)
const loading = ref(false)
const error = ref('')
const result = ref<any>(null)
const d = computed(() => (result.value && !result.value.error ? parsePort(result.value) : null))

async function run() {
  loading.value = true
  error.value = ''
  result.value = null
  try {
    const name = iface.value.trim().replace(/"/g, '')
    const seconds = Math.max(1, Math.min(60, wait.value || 40))
    const extra = `-Wait ${seconds}` + (name ? ` -Iface "${name}"` : '')
    const r = await NetopsPSRun('port', '', extra)
    result.value = r
    if (r.error) error.value = r.error
  } catch (e: any) {
    error.value = e?.message || String(e)
  } finally {
    loading.value = false
  }
}

async function copyPort() {
  const p = d.value?.neighbors?.[0]?.port || ''
  try { await navigator.clipboard.writeText(p) } catch { /* clipboard may be unavailable */ }
}

function exportReport() {
  if (!d.value) return
  const rows = d.value.neighbors.map(n => `${n.proto}\t${n.sysname}\t${n.port}\t${n.chassis}\t${n.mgmt}\t${n.portdesc}`).join('\n')
  downloadText(`终端端口-${stamp()}.txt`, `${d.value.verdict}\n本机：${d.value.iface} ${d.value.localIp} ${d.value.mac}\n\n协议\t交换机\t端口\t机箱ID\t管理IP\t端口描述\n${rows}\n\n${result.value?.raw || ''}`)
}
</script>