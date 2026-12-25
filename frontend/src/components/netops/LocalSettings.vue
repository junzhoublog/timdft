<template>
  <div class="nop">
    <div class="nop-bar">
      <button class="nop-btn" :disabled="loading" @click="load">读取</button>
      <button class="nop-btn ghost" :disabled="busy" @click="act('flush_dns')">刷新DNS</button>
      <button class="nop-btn ghost" :disabled="busy" @click="act('dhcp_renew')">DHCP续租</button>
      <button class="nop-btn ghost" :disabled="busy" @click="act('clear_proxy')">关代理</button>
      <button class="nop-btn ghost" :disabled="!data" @click="exportReport">导出</button>
    </div>
    <div v-if="msg" class="nop-verdict neutral">{{ msg }}</div>
    <div v-if="error" class="nop-err">{{ error }}</div>

    <template v-if="data">
      <div class="nop-panel nop-scroll">
        <div class="nop-title">网卡</div>
        <table class="nop-tbl">
          <tr><th>名称</th><th>描述</th><th>状态</th><th>速率</th><th>MAC</th></tr>
          <tr v-for="(a, i) in adapters" :key="i"><td>{{ a.Name }}</td><td class="nop-muted">{{ a.InterfaceDescription }}</td><td>{{ a.Status }}</td><td>{{ a.LinkSpeed }}</td><td>{{ a.MacAddress }}</td></tr>
          <tr v-if="!adapters.length"><td colspan="5" class="nop-muted">加载中…</td></tr>
        </table>
      </div>
      <div class="nop-grid">
        <div class="nop-panel nop-scroll">
          <div class="nop-title">IP</div>
          <table class="nop-tbl">
            <tr><th>接口</th><th>地址</th><th>前缀</th></tr>
            <tr v-for="(r, i) in ips" :key="i"><td>{{ r.InterfaceAlias }}</td><td>{{ r.IPAddress }}</td><td>/{{ r.PrefixLength }}</td></tr>
          </table>
        </div>
        <div class="nop-panel nop-scroll">
          <div class="nop-title">DNS</div>
          <table class="nop-tbl">
            <tr><th>接口</th><th>服务器</th></tr>
            <tr v-for="(r, i) in dns" :key="i"><td>{{ r.InterfaceAlias }}</td><td>{{ (r.ServerAddresses || []).join(', ') }}</td></tr>
          </table>
        </div>
      </div>
    </template>
    <div v-else-if="!loading" class="nop-muted">点击读取查看本机网卡 / IP / DNS 配置</div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { NetopsLocalSettings, NetopsNetAction } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'
import './netops.css'

const data = ref<any>(null)
const loading = ref(false)
const busy = ref(false)
const msg = ref('')
const error = ref('')
const parse = (s: string) => { try { const v = JSON.parse(s); return Array.isArray(v) ? v : v ? [v] : [] } catch { return [] } }
const adapters = computed(() => parse(data.value?.adapters || ''))
const ips = computed(() => parse(data.value?.ip || ''))
const dns = computed(() => parse(data.value?.dns || ''))
async function load() {
  loading.value = true
  error.value = ''
  try { data.value = await NetopsLocalSettings() } catch (e: any) { error.value = e?.message || String(e) }
  loading.value = false
}
async function act(a: string) {
  busy.value = true
  msg.value = ''
  error.value = ''
  try {
    const r = await NetopsNetAction(a)
    if (r.error) error.value = r.error
    else msg.value = r.result || ''
  } catch (e: any) { error.value = e?.message || String(e) }
  busy.value = false
}
function exportReport() {
  downloadText(`本机设置-${stamp()}.txt`, JSON.stringify(data.value, null, 2))
}
onMounted(load)
</script>