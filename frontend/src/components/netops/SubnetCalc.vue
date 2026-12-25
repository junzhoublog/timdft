<template>
  <div class="nop">
    <div class="nop-bar">
      <button v-for="t in tabs" :key="t.key" class="nop-chip" :class="{ active: tab === t.key }" @click="tab = t.key">{{ t.label }}</button>
      <span style="flex:1"></span>
      <button class="nop-btn ghost" :disabled="!hasResult" @click="exportReport">导出</button>
    </div>

    <!-- 子网计算 -->
    <template v-if="tab === 'calc'">
      <div class="nop-bar">
        <input v-model="cidr" class="nop-inp wide" placeholder="192.168.0.0/24 或 2001:db8::/32" @keyup.enter="calc" />
        <button class="nop-btn" @click="calc">计算</button>
      </div>
      <template v-if="detail">
        <div v-if="detail.error" class="nop-err">{{ detail.error }}</div>
        <template v-else>
          <div class="nop-verdict neutral">{{ detail.family }} · 网络 {{ detail.network }}<span v-if="detail.broadcast"> · 广播 {{ detail.broadcast }}</span></div>
          <div class="nop-kpis">
            <div class="nop-kpi"><span>前缀</span><b>/{{ detail.prefix }}</b></div>
            <div class="nop-kpi"><span>子网掩码</span><b style="font-size:13px">{{ detail.netmask || '—' }}</b></div>
            <div class="nop-kpi"><span>反掩码</span><b style="font-size:13px">{{ detail.wildcard || '—' }}</b></div>
            <div class="nop-kpi"><span>可用主机</span><b>{{ detail.usable }}</b></div>
            <div class="nop-kpi"><span>类别</span><b>{{ detail.class || '—' }}</b></div>
          </div>
          <div class="nop-panel">
            <div class="nop-title">地址构成</div>
            <table class="nop-tbl">
              <tr><th>网络地址</th><th>广播地址</th><th>首主机</th><th>末主机</th><th>总地址</th></tr>
              <tr><td>{{ detail.network }}</td><td>{{ detail.broadcast || '—' }}</td><td>{{ detail.first }}</td><td>{{ detail.last }}</td><td>{{ detail.totalHosts }}</td></tr>
            </table>
            <div v-if="detail.family === 'IPv4'" class="nop-muted" style="margin-top:8px">网络位 {{ detail.prefix }} 位 · 主机位 {{ 32 - detail.prefix }} 位</div>
            <div v-else class="nop-muted" style="margin-top:8px">压缩形式 {{ detail.compressed }}</div>
          </div>
        </template>
      </template>
    </template>

    <!-- 子网划分 / VLSM -->
    <template v-else-if="tab === 'split'">
      <div class="nop-bar">
        <label>基网 CIDR<input v-model="splitBase" class="nop-inp" placeholder="192.168.0.0/24" /></label>
        <label>新前缀<input v-model.number="splitPrefix" type="number" class="nop-inp num" /></label>
        <button class="nop-btn" @click="doSplit">划分</button>
      </div>
      <div class="nop-bar">
        <label>名称,主机数（每行一条）<textarea v-model="vlsmReqs" class="nop-inp" rows="3" style="flex:2;min-width:240px" placeholder="办公区,50&#10;监控,20&#10;访客,10"></textarea></label>
        <button class="nop-btn ghost" @click="doVLSM">VLSM 分配</button>
      </div>
      <div v-if="splitRows.length" class="nop-panel nop-scroll">
        <div class="nop-title">共 {{ splitRows.length }} 个子网</div>
        <table class="nop-tbl">
          <tr><th>序号</th><th>网络</th><th>广播</th><th>首主机</th><th>末主机</th><th>可用</th></tr>
          <tr v-for="(r, i) in splitRows.slice(0, 256)" :key="i"><td>{{ i + 1 }}</td><td>{{ r.network }}/{{ r.prefix }}</td><td>{{ r.broadcast }}</td><td>{{ r.first }}</td><td>{{ r.last }}</td><td>{{ r.usable }}</td></tr>
        </table>
      </div>
      <div v-if="vlsmRows.length" class="nop-panel">
        <div class="nop-title">地址空间占用</div>
        <table class="nop-tbl">
          <tr><th>名称</th><th>需求</th><th>分配</th><th>网络</th><th>广播</th><th>范围</th></tr>
          <tr v-for="(r, i) in vlsmRows" :key="i">
            <td>{{ r.name }}</td><td>{{ r.need }}</td><td>{{ r.alloc || r.error }}</td>
            <td>{{ r.network ? r.network + '/' + r.prefix : '—' }}</td><td>{{ r.broadcast || '—' }}</td><td class="nop-muted">{{ r.range || '—' }}</td>
          </tr>
        </table>
      </div>
    </template>

    <!-- 路由汇总 -->
    <template v-else-if="tab === 'sum'">
      <div class="nop-bar">
        <label>每行一条 IPv4 CIDR<textarea v-model="sumInput" class="nop-inp" rows="5" style="flex:2;min-width:260px" placeholder="192.168.0.0/24&#10;192.168.1.0/24&#10;192.168.2.0/24"></textarea></label>
        <button class="nop-btn" @click="doSum">汇总</button>
      </div>
      <div v-if="sumRows.length" class="nop-panel">
        <div class="nop-title">汇总路由</div>
        <table class="nop-tbl">
          <tr><th>汇总</th><th>前缀</th><th>覆盖条数</th><th>被覆盖网段</th></tr>
          <tr v-for="(r, i) in sumRows" :key="i"><td>{{ r.cidr }}</td><td>/{{ r.prefix }}</td><td>{{ r.count }}</td><td class="nop-muted">{{ r.covered.join(', ') }}</td></tr>
        </table>
      </div>
    </template>

    <!-- 掩码 / 反掩码 -->
    <template v-else>
      <div class="nop-bar">
        <input v-model="maskInput" class="nop-inp wide" placeholder="24 或 255.255.255.0" @keyup.enter="doMask" />
        <button class="nop-btn" @click="doMask">转换</button>
      </div>
      <div v-if="maskRes" class="nop-panel">
        <div class="nop-title">输入 {{ maskRes.input }}</div>
        <div v-if="maskRes.error" class="nop-err">{{ maskRes.error }}</div>
        <table v-else class="nop-tbl">
          <tr><th>前缀</th><th>子网掩码</th><th>反掩码</th></tr>
          <tr><td>/{{ maskRes.prefix }}</td><td>{{ maskRes.mask }}</td><td>{{ maskRes.wild }}</td></tr>
        </table>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NetopsSubnetDetail, NetopsSubnetSplit, NetopsVLSMAlloc, NetopsRouteSummarize, NetopsMaskConvert } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'
import './netops.css'

const tabs = [
  { key: 'calc', label: '子网计算' },
  { key: 'split', label: '子网划分 / VLSM' },
  { key: 'sum', label: '路由汇总' },
  { key: 'mask', label: '掩码 / 反掩码' },
]
const tab = ref('calc')
const cidr = ref('192.168.0.0/24')
const detail = ref<any>(null)
const splitBase = ref('192.168.0.0/24')
const splitPrefix = ref(26)
const splitRows = ref<any[]>([])
const vlsmReqs = ref('办公区,50\n监控,20\n访客,10')
const vlsmRows = ref<any[]>([])
const sumInput = ref('192.168.0.0/24\n192.168.1.0/24\n192.168.2.0/24\n192.168.3.0/24')
const sumRows = ref<any[]>([])
const maskInput = ref('24')
const maskRes = ref<any>(null)
const hasResult = computed(() => !!(detail.value || splitRows.value.length || vlsmRows.value.length || sumRows.value.length || maskRes.value))

async function calc() { detail.value = await NetopsSubnetDetail(cidr.value.trim()) }
async function doSplit() { splitRows.value = await NetopsSubnetSplit(splitBase.value.trim(), splitPrefix.value) }
async function doVLSM() {
  const reqs = vlsmReqs.value.split('\n').map(l => l.trim()).filter(Boolean).map(l => {
    const [name, n] = l.split(',')
    return { name: (name || '').trim(), hosts: parseInt((n || '0').trim(), 10) || 0 }
  }).filter(r => r.hosts > 0)
  vlsmRows.value = await NetopsVLSMAlloc(splitBase.value.trim(), reqs)
}
async function doSum() { sumRows.value = await NetopsRouteSummarize(sumInput.value.split('\n').map(l => l.trim()).filter(Boolean)) }
async function doMask() { maskRes.value = await NetopsMaskConvert(maskInput.value.trim()) }
function exportReport() {
  const parts: string[] = [`子网计算 · ${tabs.find(t => t.key === tab.value)?.label}`]
  if (detail.value) parts.push(JSON.stringify(detail.value, null, 2))
  if (splitRows.value.length) parts.push(`划分 ${splitRows.value.length} 个子网\n` + splitRows.value.map(r => `${r.network}/${r.prefix}\t${r.broadcast}\t${r.first}-${r.last}`).join('\n'))
  if (vlsmRows.value.length) parts.push('VLSM\n' + vlsmRows.value.map(r => `${r.name}\t需求${r.need}\t分配${r.alloc || r.error}\t${r.network || ''}/${r.prefix || ''}`).join('\n'))
  if (sumRows.value.length) parts.push('路由汇总\n' + sumRows.value.map(r => `${r.cidr}\t覆盖${r.count}\t${r.covered.join(',')}`).join('\n'))
  if (maskRes.value) parts.push(JSON.stringify(maskRes.value))
  downloadText(`子网计算-${stamp()}.txt`, parts.join('\n\n'))
}
</script>