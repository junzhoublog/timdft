<template>
  <div class="nop">
    <div class="nop-bar">
      <button class="nop-btn" :disabled="loading" @click="load">{{ loading ? '刷新中…' : '查看路由表' }}</button>
      <button class="nop-btn ghost" :disabled="!v4.length" @click="exportReport">导出</button>
      <span class="nop-muted">活动 IPv4 / IPv6 路由 · 默认路由高亮 · 接口与跃点可视化</span>
    </div>
    <div v-if="error" class="nop-err">{{ error }}</div>

    <div class="nop-kpis">
      <div class="nop-kpi"><span>路由条目</span><b>{{ v4.length }}</b></div>
      <div class="nop-kpi"><span>默认路由</span><b>{{ defaultCount }}</b></div>
      <div class="nop-kpi"><span>IPv6 路由</span><b>{{ v6.length }}</b></div>
      <div class="nop-kpi"><span>IPv6 默认</span><b>{{ v6Default }}</b></div>
    </div>

    <div class="nop-grid">
      <div class="nop-panel">
        <div class="nop-title">路由类型</div>
        <svg v-if="typeBars.length" viewBox="0 0 300 110" class="nop-bars">
          <line x1="20" y1="90" x2="295" y2="90" stroke="currentColor" stroke-opacity=".3" />
          <g v-for="(b, i) in typeBars" :key="i">
            <rect :x="40 + i * 80" :y="90 - b.h" width="50" :height="b.h" fill="currentColor" fill-opacity=".65" />
            <text :x="65 + i * 80" y="100" font-size="8" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ b.label }}</text>
            <text :x="65 + i * 80" :y="86 - b.h" font-size="9" text-anchor="middle" fill="currentColor">{{ b.count }}</text>
          </g>
        </svg>
        <div v-else class="nop-muted">加载后显示</div>
      </div>
      <div class="nop-panel">
        <div class="nop-title">按接口聚合</div>
        <svg v-if="ifaceBars.length" viewBox="0 0 300 110" class="nop-bars">
          <line x1="20" y1="90" x2="295" y2="90" stroke="currentColor" stroke-opacity=".3" />
          <g v-for="(b, i) in ifaceBars" :key="i">
            <rect :x="26 + i * 44" :y="90 - b.h" width="30" :height="b.h" fill="currentColor" fill-opacity=".65" />
            <text :x="41 + i * 44" y="100" font-size="7" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ b.label }}</text>
            <text :x="41 + i * 44" :y="86 - b.h" font-size="8" text-anchor="middle" fill="currentColor">{{ b.count }}</text>
          </g>
        </svg>
        <div v-else class="nop-muted">加载后显示</div>
      </div>
    </div>

    <div class="nop-panel nop-scroll">
      <div class="nop-title">活动路由 · {{ v4.length }}</div>
      <table class="nop-tbl">
        <tr><th>网络目标</th><th>掩码</th><th>网关</th><th>接口</th><th>跃点</th><th>默认</th></tr>
        <tr v-for="(r, i) in v4" :key="i" :style="{ fontWeight: isDefault(r) ? 700 : 400 }">
          <td>{{ prefix(r.DestinationPrefix) }}</td><td>{{ maskOf(r.DestinationPrefix) }}</td>
          <td>{{ r.NextHop }}</td><td>{{ r.InterfaceAlias }}</td><td>{{ r.RouteMetric }}</td>
          <td>{{ isDefault(r) ? '是' : '否' }}</td>
        </tr>
        <tr v-if="!v4.length"><td colspan="6" class="nop-muted">{{ loading ? '解析路由表…' : '暂无数据' }}</td></tr>
      </table>
    </div>

    <div class="nop-panel nop-scroll">
      <div class="nop-title">IPv6 路由 · {{ v6.length }}</div>
      <table class="nop-tbl">
        <tr><th>目标前缀</th><th>网关</th><th>接口</th><th>跃点</th><th>类型</th><th>默认</th></tr>
        <tr v-for="(r, i) in v6" :key="i">
          <td>{{ r.DestinationPrefix }}</td><td>{{ r.NextHop }}</td><td>{{ r.InterfaceAlias }}</td><td>{{ r.RouteMetric }}</td>
          <td>{{ isDefault(r) ? '默认' : '远程' }}</td><td>{{ isDefault(r) ? '是' : '否' }}</td>
        </tr>
        <tr v-if="!v6.length"><td colspan="6" class="nop-muted">没有 IPv6 路由</td></tr>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { NetopsRouteTableFull } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'
import './netops.css'

const v4 = ref<any[]>([])
const v6 = ref<any[]>([])
const loading = ref(false)
const error = ref('')
const isDefault = (r: any) => String(r.DestinationPrefix || '').startsWith('0.0.0.0/0') || String(r.DestinationPrefix || '') === '::/0'
const defaultCount = computed(() => v4.value.filter(isDefault).length)
const v6Default = computed(() => v6.value.filter(isDefault).length)
const prefix = (p: string) => String(p || '').split('/')[0]
const maskOf = (p: string) => {
  const n = parseInt(String(p || '').split('/')[1] || '0', 10)
  if (Number.isNaN(n)) return '—'
  const m = n === 0 ? 0 : (0xffffffff << (32 - n)) >>> 0
  return [(m >>> 24) & 255, (m >>> 16) & 255, (m >>> 8) & 255, m & 255].join('.')
}
const typeBars = computed(() => {
  const d = defaultCount.value
  const list = [{ label: '默认路由', count: d }, { label: '远程网段', count: v4.value.length - d }]
  const max = Math.max(1, ...list.map(x => x.count))
  return list.map(x => ({ ...x, h: Math.max(2, Math.round(70 * x.count / max)) }))
})
const ifaceBars = computed(() => {
  const m = new Map<string, number>()
  for (const r of v4.value) m.set(r.InterfaceAlias || '?', (m.get(r.InterfaceAlias || '?') || 0) + 1)
  const list = [...m.entries()].map(([label, count]) => ({ label: label.length > 6 ? label.slice(0, 6) : label, count })).sort((a, b) => b.count - a.count).slice(0, 6)
  const max = Math.max(1, ...list.map(x => x.count))
  return list.map(x => ({ ...x, h: Math.max(2, Math.round(70 * x.count / max)) }))
})
async function load() {
  loading.value = true
  error.value = ''
  try {
    const r = await NetopsRouteTableFull()
    v4.value = r?.ipv4 || []
    v6.value = r?.ipv6 || []
  } catch (e: any) { error.value = e?.message || String(e) }
  loading.value = false
}
function exportReport() {
  const rows = v4.value.map(r => `${r.DestinationPrefix}\t${r.NextHop}\t${r.InterfaceAlias}\t${r.RouteMetric}`).join('\n')
  downloadText(`路由表-${stamp()}.txt`, `IPv4 ${v4.value.length} 条 · 默认 ${defaultCount.value} · IPv6 ${v6.value.length} 条\n\n目标\t网关\t接口\t跃点\n${rows}`)
}
onMounted(load)
</script>