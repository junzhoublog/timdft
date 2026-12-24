<template>
  <div class="ut">
    <!-- 子网计算 -->
    <template v-if="tool === 'subnet'">
      <div class="form-row"><input v-model="cidr" class="inp grow" placeholder="192.168.0.0/24" @keydown.enter="calcSubnet" /><button class="btn" @click="calcSubnet">计算</button></div>
      <table v-if="sub" class="tbl"><tr v-for="(v, k) in sub" :key="k"><td class="k">{{ k }}</td><td>{{ v }}</td></tr></table>
    </template>

    <!-- IP 信息检测 -->
    <template v-else-if="tool === 'ipinfo'">
      <div class="form-row"><button class="btn" :disabled="loading" @click="loadIP">检测</button></div>
      <div v-if="ip" class="panel"><div class="panel-title">公网 IP</div><div class="big">{{ ip.public || '—' }}</div></div>
      <div v-if="ip" class="panel"><div class="panel-title">本机网卡配置</div><pre class="log">{{ pretty(ip.local) }}</pre></div>
    </template>

    <!-- MAC 地址 -->
    <template v-else-if="tool === 'mac'">
      <div class="form-row"><input v-model="mac" class="inp grow" placeholder="MAC 或前 6 位 OUI" @keydown.enter="loadMac" /><button class="btn" @click="loadMac">查询</button></div>
      <table v-if="macRes" class="tbl"><tr v-for="(v, k) in macRes" :key="k"><td class="k">{{ k }}</td><td class="wrap">{{ v }}</td></tr></table>
    </template>

    <!-- WiFi 密码 -->
    <template v-else-if="tool === 'wifipass'">
      <div class="form-row"><button class="btn" :disabled="loading" @click="loadProfiles">读取已保存配置</button></div>
      <div class="chips"><button v-for="p in profiles" :key="p" class="chip" @click="loadPass(p)">{{ p }}</button></div>
      <div v-if="pass" class="panel"><div class="panel-title">{{ pass.ssid || '' }}</div><div class="big">{{ pass.password || '（无密码/开放）' }}</div><pre class="log">{{ pass.raw }}</pre></div>
      <div class="muted">仅读取本机已保存的 WiFi 配置，属敏感信息，请勿外传。</div>
    </template>

    <!-- 路由表 -->
    <template v-else-if="tool === 'route'">
      <div class="form-row"><button class="btn" :disabled="loading" @click="loadRoute">读取路由表</button></div>
      <table v-if="routes.length" class="tbl"><tr><th>目的网段</th><th>下一跳</th><th>跃点</th><th>接口</th></tr>
        <tr v-for="(r, i) in routes" :key="i"><td>{{ r.DestinationPrefix }}</td><td>{{ r.NextHop }}</td><td>{{ r.RouteMetric }}</td><td>{{ r.InterfaceAlias }}</td></tr></table>
    </template>

    <!-- 连接测试 -->
    <template v-else-if="tool === 'conntest'">
      <div class="form-row"><input v-model="ctHost" class="inp grow" placeholder="主机" /><input v-model.number="ctPort" type="number" class="inp small" placeholder="端口" /><button class="btn" @click="loadConn">测试</button></div>
      <div v-if="conn" class="kpi-row"><div class="kpi"><b :class="conn.state === 'open' ? 'ok' : 'bad'">{{ conn.state }}</b><span>{{ conn.target }}</span></div><div class="kpi"><b>{{ conn.rttMs || '—' }}</b><span>ms</span></div></div>
      <div v-if="conn && conn.error" class="muted">{{ conn.error }}</div>
    </template>

    <!-- 本机设置 -->
    <template v-else-if="tool === 'localset'">
      <div class="form-row">
        <button class="btn" :disabled="loading" @click="loadLocal">读取</button>
        <button class="btn ghost" @click="act('flush_dns')">刷新DNS</button>
        <button class="btn ghost" @click="act('dhcp_renew')">DHCP续租</button>
        <button class="btn ghost" @click="act('clear_proxy')">关代理</button>
      </div>
      <div v-if="actMsg" class="muted">{{ actMsg }}</div>
      <div v-if="local" class="panel"><div class="panel-title">网卡</div><pre class="log">{{ pretty(local.adapters) }}</pre></div>
      <div v-if="local" class="panel"><div class="panel-title">IP</div><pre class="log">{{ pretty(local.ip) }}</pre></div>
      <div v-if="local" class="panel"><div class="panel-title">DNS</div><pre class="log">{{ pretty(local.dns) }}</pre></div>
    </template>

    <!-- 运维百宝箱 -->
    <template v-else-if="tool === 'toolbox'">
      <div class="chips">
        <button v-for="t in sysTools" :key="t.key" class="chip" @click="openTool(t.key)">{{ t.label }}</button>
      </div>
      <div class="muted">打开常用系统管理台（网络连接/设备管理/服务/防火墙/任务管理器等）。</div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import {
  NetopsSubnetCalc, NetopsIPInfo, NetopsMacInfo, NetopsWifiProfiles, NetopsWifiPassword,
  NetopsRouteTable, NetopsConnTest, NetopsLocalSettings, NetopsNetAction, NetopsOpenSystemTool,
} from '../../bindings/github.com/junzhoublog/timdft/app'

const props = defineProps<{ tool: string }>()
const loading = ref(false)
const cidr = ref('192.168.0.0/24')
const sub = ref<any>(null)
const ip = ref<any>(null)
const mac = ref('')
const macRes = ref<any>(null)
const profiles = ref<string[]>([])
const pass = ref<any>(null)
const routes = ref<any[]>([])
const ctHost = ref('192.168.0.1')
const ctPort = ref(80)
const conn = ref<any>(null)
const local = ref<any>(null)
const actMsg = ref('')
const sysTools = [
  { key: 'ncpa', label: '网络连接' }, { key: 'devmgmt', label: '设备管理' }, { key: 'services', label: '服务' },
  { key: 'firewall', label: '防火墙' }, { key: 'taskmgr', label: '任务管理' }, { key: 'cmd', label: 'CMD' },
  { key: 'ps', label: 'PowerShell' }, { key: 'calc', label: '计算器' },
]
const pretty = (s: string) => { try { return JSON.stringify(JSON.parse(s), null, 2) } catch { return s || '—' } }

async function calcSubnet() { sub.value = await NetopsSubnetCalc(cidr.value.trim()) }
async function loadIP() { loading.value = true; ip.value = await NetopsIPInfo(); loading.value = false }
async function loadMac() { macRes.value = await NetopsMacInfo(mac.value.trim()) }
async function loadProfiles() { loading.value = true; profiles.value = await NetopsWifiProfiles(); loading.value = false }
async function loadPass(p: string) { pass.value = await NetopsWifiPassword(p) }
async function loadRoute() { loading.value = true; try { routes.value = JSON.parse(await NetopsRouteTable()) } catch { routes.value = [] } loading.value = false }
async function loadConn() { conn.value = await NetopsConnTest(ctHost.value.trim(), ctPort.value, 2000) }
async function loadLocal() { loading.value = true; local.value = await NetopsLocalSettings(); loading.value = false }
async function act(a: string) { const r = await NetopsNetAction(a); actMsg.value = r.result || r.error || '' }
async function openTool(k: string) { try { await NetopsOpenSystemTool(k) } catch (e: any) { actMsg.value = e?.message || String(e) } }
</script>

<style scoped>
.ut { display: flex; flex-direction: column; gap: 12px; }
.form-row { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
.inp { padding: 6px 10px; border: 1px solid var(--el-border-color, rgba(127,127,127,.35)); border-radius: 6px; background: var(--el-fill-color-blank, transparent); color: inherit; }
.inp.grow { flex: 1; min-width: 160px; }
.inp.small { width: 90px; }
.btn { padding: 6px 16px; border-radius: 6px; border: 1px solid var(--el-color-primary, #10b981); background: var(--el-color-primary, #10b981); color: #fff; cursor: pointer; }
.btn.ghost { background: transparent; color: inherit; border-color: var(--el-border-color, rgba(127,127,127,.35)); }
.panel { border: 1px solid var(--el-border-color, rgba(127,127,127,.2)); border-radius: 8px; padding: 12px; }
.panel-title { font-size: 12px; font-weight: 600; opacity: .8; margin-bottom: 8px; }
.big { font-size: 20px; font-weight: 700; }
.tbl { border-collapse: collapse; width: 100%; font-size: 12px; }
.tbl th, .tbl td { padding: 4px 10px; border-bottom: 1px solid var(--el-border-color, rgba(127,127,127,.15)); text-align: left; vertical-align: top; }
.tbl td.k { opacity: .6; white-space: nowrap; }
.tbl td.wrap { word-break: break-all; }
.log { max-height: 220px; overflow-y: auto; font-size: 11px; opacity: .8; white-space: pre-wrap; background: var(--el-fill-color, rgba(127,127,127,.08)); border-radius: 6px; padding: 8px; }
.chips { display: flex; gap: 8px; flex-wrap: wrap; }
.chip { padding: 4px 12px; border-radius: 999px; border: 1px solid var(--el-border-color, rgba(127,127,127,.3)); background: transparent; color: inherit; cursor: pointer; font-size: 12px; }
.kpi-row { display: flex; gap: 16px; }
.kpi { display: flex; flex-direction: column; border: 1px solid var(--el-border-color, rgba(127,127,127,.2)); border-radius: 8px; padding: 8px 14px; }
.kpi b { font-size: 18px; }
.kpi b.ok { color: var(--el-color-success, #10b981); }
.kpi b.bad { color: var(--el-color-danger, #ef4444); }
.kpi span { font-size: 11px; opacity: .6; }
.muted { opacity: .65; font-size: 12px; }
</style>