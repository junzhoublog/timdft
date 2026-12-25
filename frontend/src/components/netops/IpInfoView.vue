<template>
  <div class="nop">
    <div class="nop-bar">
      <button class="nop-btn" :disabled="loading" @click="load">刷新全部</button>
      <button class="nop-btn ghost" :disabled="!info" @click="exportReport">导出</button>
      <span class="nop-muted">本机地址 · 公网出口 IP · 归属地与运营商定位</span>
    </div>
    <div v-if="error" class="nop-err">{{ error }}</div>
    <template v-if="info">
      <div class="nop-kpis">
        <div class="nop-kpi"><span>主机名</span><b style="font-size:13px">{{ info.hostname || '—' }}</b></div>
        <div class="nop-kpi"><span>本机主 IP</span><b style="font-size:13px">{{ info.primaryIp || '—' }}</b></div>
        <div class="nop-kpi"><span>公网 IP</span><b style="font-size:13px">{{ info.publicIp || '获取中…' }}</b></div>
        <div class="nop-kpi"><span>地址数</span><b>{{ (info.addresses || []).length }}</b></div>
      </div>

      <div class="nop-grid">
        <div class="nop-panel">
          <div class="nop-title">公网出口 · 归属地</div>
          <template v-if="info.publicGeo">
            <table class="nop-tbl">
              <tr><th>国家/地区</th><th>省份</th><th>城市</th><th>运营商</th></tr>
              <tr><td>{{ info.publicGeo.country || '—' }}</td><td>{{ info.publicGeo.region || '—' }}</td><td>{{ info.publicGeo.city || '—' }}</td><td>{{ info.publicGeo.isp || '—' }}</td></tr>
            </table>
            <div class="nop-muted" style="margin-top:6px">{{ info.publicGeo.label || info.publicGeo.note || '无归属信息' }}<span v-if="info.publicGeo.as"> · {{ info.publicGeo.as }}</span></div>
            <svg v-if="info.publicGeo.lat" viewBox="0 0 200 100" style="width:100%;height:110px;color:var(--el-color-primary,#10b981)">
              <rect x="1" y="1" width="198" height="98" fill="none" stroke="currentColor" stroke-opacity=".25" />
              <line x1="100" y1="1" x2="100" y2="99" stroke="currentColor" stroke-opacity=".15" />
              <line x1="1" y1="50" x2="199" y2="50" stroke="currentColor" stroke-opacity=".15" />
              <circle :cx="100 + info.publicGeo.lon / 1.8" :cy="50 - info.publicGeo.lat / 0.9" r="4" fill="currentColor" />
              <text x="6" y="94" font-size="8" fill="currentColor" fill-opacity=".6">经度 {{ info.publicGeo.lon }} · 纬度 {{ info.publicGeo.lat }}</text>
            </svg>
          </template>
          <div v-else class="nop-muted">点击刷新获取</div>
        </div>
        <div class="nop-panel">
          <div class="nop-title">地址类型分布</div>
          <svg v-if="typeBars.length" viewBox="0 0 300 110" class="nop-bars">
            <line x1="20" y1="90" x2="295" y2="90" stroke="currentColor" stroke-opacity=".3" />
            <g v-for="(b, i) in typeBars" :key="i">
              <rect :x="40 + i * 70" :y="90 - b.h" width="44" :height="b.h" fill="currentColor" fill-opacity=".65" />
              <text :x="62 + i * 70" y="100" font-size="8" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ b.label }}</text>
              <text :x="62 + i * 70" :y="86 - b.h" font-size="9" text-anchor="middle" fill="currentColor">{{ b.count }}</text>
            </g>
          </svg>
          <div v-else class="nop-muted">加载本机地址…</div>
        </div>
      </div>

      <div class="nop-panel nop-scroll">
        <div class="nop-title">本机 IPv4 / IPv6 列表</div>
        <table class="nop-tbl">
          <tr><th>网卡</th><th>地址</th><th>类型</th><th>范围</th></tr>
          <tr v-for="(a, i) in info.addresses" :key="i"><td>{{ a.iface }}</td><td>{{ a.ip }}</td><td>{{ a.type }}</td><td>{{ a.scope }}</td></tr>
          <tr v-if="!(info.addresses || []).length"><td colspan="4" class="nop-muted">暂无地址</td></tr>
        </table>
      </div>
    </template>

    <div class="nop-panel">
      <div class="nop-title">查询任意 IP</div>
      <div class="nop-bar">
        <input v-model="queryIp" class="nop-inp wide" placeholder="例如 8.8.8.8" @keyup.enter="query" />
        <button class="nop-btn" :disabled="querying" @click="query">{{ querying ? '查询中…' : '查询' }}</button>
      </div>
      <template v-if="queryRes">
        <div class="nop-verdict" :class="queryRes.isPrivate ? 'neutral' : 'good'">
          {{ queryRes.ip }} · {{ queryRes.isPrivate ? '私有/内网' : '公网地址' }}
        </div>
        <table class="nop-tbl" v-if="queryRes.geo">
          <tr><th>归属</th><th>省份</th><th>城市</th><th>运营商</th><th>AS</th></tr>
          <tr><td>{{ queryRes.geo.country || '—' }}</td><td>{{ queryRes.geo.region || '—' }}</td><td>{{ queryRes.geo.city || '—' }}</td><td>{{ queryRes.geo.isp || '—' }}</td><td>{{ queryRes.geo.as || '—' }}</td></tr>
        </table>
        <div class="nop-muted">{{ queryRes.geo?.label || queryRes.geo?.note || '无归属信息' }}</div>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { NetopsIPInfoDetail, NetopsIPQuery } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'
import './netops.css'

const info = ref<any>(null)
const loading = ref(false)
const error = ref('')
const queryIp = ref('')
const queryRes = ref<any>(null)
const querying = ref(false)
const typeBars = computed(() => {
  const m = new Map<string, number>()
  for (const a of info.value?.addresses || []) m.set(a.scope, (m.get(a.scope) || 0) + 1)
  const list = [...m.entries()].map(([label, count]) => ({ label, count }))
  const max = Math.max(1, ...list.map(x => x.count))
  return list.map(x => ({ ...x, h: Math.max(2, Math.round(70 * x.count / max)) }))
})
async function load() {
  loading.value = true
  error.value = ''
  try { info.value = await NetopsIPInfoDetail() } catch (e: any) { error.value = e?.message || String(e) }
  loading.value = false
}
async function query() {
  if (!queryIp.value.trim()) return
  querying.value = true
  try { queryRes.value = await NetopsIPQuery(queryIp.value.trim()) } catch (e: any) { error.value = e?.message || String(e) }
  querying.value = false
}
function exportReport() {
  if (!info.value) return
  const rows = (info.value.addresses || []).map((a: any) => `${a.iface}\t${a.ip}\t${a.type}\t${a.scope}`).join('\n')
  downloadText(`IP信息-${stamp()}.txt`, `主机 ${info.value.hostname} · 主 IP ${info.value.primaryIp} · 公网 ${info.value.publicIp}\n归属 ${JSON.stringify(info.value.publicGeo || {})}\n\n网卡\t地址\t类型\t范围\n${rows}`)
}
onMounted(load)
</script>