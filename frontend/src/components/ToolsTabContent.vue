<template>
  <div class="netops">
    <aside class="netops-side">
      <div v-for="g in groups" :key="g.name" class="netops-group">
        <button class="group-head" @click="collapsed[g.name] = !collapsed[g.name]">{{ g.name }}<span class="caret">{{ collapsed[g.name] ? '▸' : '▾' }}</span></button>
        <template v-if="!collapsed[g.name]">
          <div v-for="t in g.items" :key="t.key" class="netops-cat" :class="{ active: active === t.key }" @click="active = t.key">
            <span class="cat-ic">{{ t.icon }}</span>
            <span class="cat-label">{{ t.label }}</span>
          </div>
        </template>
      </div>
    </aside>
    <div class="netops-main">
      <div class="netops-head">
        <strong>{{ current.label }}</strong>
        <span class="desc">{{ current.desc }}</span>
      </div>

      <!-- ping (rich live UI) -->
      <div v-if="active === 'ping'" class="pane pane-flush"><PingTest /></div>

      <!-- host discovery (rich live UI) -->
      <div v-else-if="active === 'scan'" class="pane pane-flush"><HostDiscovery /></div>

      <!-- port scan (migrated from 网络扫描) -->
      <div v-else-if="active === 'portscan'" class="pane">
        <div class="form-row">
          <input v-model="psHost" class="inp" placeholder="主机 IP，如 192.168.0.1" @keydown.enter="run" />
          <input v-model="psPorts" class="inp" placeholder="端口（留空=常用），如 22,80,443,3389" @keydown.enter="run" />
          <input v-model.number="psTimeout" type="number" class="inp small" title="超时ms" />
          <button class="btn" :disabled="loading" @click="run">{{ current.btn }}</button>
        </div>
        <div class="form-row">
          <button v-for="p in portPresets" :key="p.label" class="chip" :class="{ active: psPorts === p.ports }" @click="psPorts = p.ports">{{ p.label }}</button>
        </div>
        <ResultPane :loading="loading" :error="error" :empty="!psResults.length">
          <table class="tbl">
            <tr><th>主机</th><th>端口</th><th>服务</th><th>状态</th></tr>
            <tr v-for="r in psResults" :key="r.port"><td>{{ r.host }}</td><td>{{ r.port }}</td><td>{{ r.service }}</td><td :class="r.state === 'open' ? 'ok' : 'muted'">{{ r.state }}</td></tr>
          </table>
        </ResultPane>
      </div>

      <!-- tracert -->
      <div v-else-if="active === 'tracert'" class="pane">
        <div class="form-row">
          <input v-model="host" class="inp" placeholder="主机或 IP" @keydown.enter="run" />
          <button class="btn" :disabled="loading" @click="run">{{ current.btn }}</button>
        </div>
        <ResultPane :loading="loading" :error="error" :empty="!result">
          <template v-if="result">
            <div class="kpi-row">
              <div class="kpi"><b>{{ (result.hops || []).length }}</b><span>跳数</span></div>
              <div class="kpi"><b>{{ traceAvg }}</b><span>平均 ms</span></div>
            </div>
            <svg viewBox="0 0 300 90" class="bars" v-if="traceBars.length">
              <line x1="20" y1="80" x2="295" y2="80" stroke="currentColor" stroke-opacity=".3" />
              <g v-for="(b, i) in traceBars" :key="i">
                <rect :x="24 + i * 14" :y="80 - b.h" width="9" :height="b.h" fill="currentColor" fill-opacity=".65" />
                <text :x="28 + i * 14" y="88" font-size="6" text-anchor="middle" fill="currentColor" fill-opacity=".5">{{ b.ttl }}</text>
              </g>
            </svg>
            <table class="tbl"><tr><th>TTL</th><th>IP</th><th>说明</th></tr>
              <tr v-for="h in result.hops" :key="h.ttl"><td>{{ h.ttl }}</td><td>{{ h.ip || '*' }}</td><td class="muted">{{ h.text }}</td></tr>
            </table>
            <details><summary>原始输出</summary><pre class="raw">{{ result.output }}</pre></details>
          </template>
        </ResultPane>
      </div>

      <!-- advanced 0-10 via embedded common-netops-toolbox CLI -->
      <div v-else-if="isPS" class="pane">
        <div class="form-row">
          <input v-model="advTarget" class="inp" :placeholder="current.targetHint || '目标（可空）'" @keydown.enter="run" />
          <input v-model="advExtra" class="inp" :placeholder="current.extraHint || '附加参数（可空）'" @keydown.enter="run" />
          <button class="btn" :disabled="loading" @click="run">{{ current.btn }}</button>
        </div>
        <div class="form-row" v-if="psPresets.length">
          <button v-for="p in psPresets" :key="p" class="chip" :class="{ active: advExtra === p }" @click="advExtra = p">{{ p || '默认' }}</button>
        </div>
        <ResultPane :loading="loading" :error="error" :empty="!result">
          <PsResult v-if="result" :action="current.action" :result="result" />
        </ResultPane>
      </div>

      <!-- 外网测速 -->
      <div v-else-if="active === 'speedwan'" class="pane">
        <div class="form-row">
          <input v-model="wanUrl" class="inp grow" placeholder="测速 URL（留空=国内镜像 CDN）" @keydown.enter="run" />
          <button class="btn" :disabled="loading" @click="run">{{ current.btn }}</button>
        </div>
        <ResultPane :loading="loading" :error="error" :empty="!result">
          <template v-if="result">
            <div class="kpi-row">
              <div class="kpi"><b class="ok">{{ kvNum('down_mbps') }}</b><span>下载 Mbps</span></div>
              <div class="kpi"><b>{{ kvNum('up_mbps') }}</b><span>上传 Mbps</span></div>
              <div class="kpi"><b>{{ result.kv?.download_node || '—' }}</b><span>节点</span></div>
            </div>
            <PsResult :action="'speed'" :result="result" />
          </template>
        </ResultPane>
      </div>

      <!-- 内网测速 -->
      <div v-else-if="active === 'speedlan'" class="pane">
        <div class="form-row">
          <input v-model="lanServer" class="inp" placeholder="对端 IP（需先运行 lanserver/iperf3 -s）" @keydown.enter="run" />
          <input v-model.number="lanPort" type="number" class="inp small" title="端口" />
          <input v-model.number="lanDuration" type="number" class="inp small" title="秒" />
          <input v-model.number="lanStreams" type="number" class="inp small" title="流数" />
          <button class="btn" :disabled="loading" @click="run">{{ current.btn }}</button>
        </div>
        <div class="muted">对端先运行：netops.ps1 lanserver（或 iperf3 -s）；本机再测。</div>
        <ResultPane :loading="loading" :error="error" :empty="!result">
          <template v-if="result">
            <div class="kpi-row">
              <div class="kpi"><b class="ok">{{ kvNum('down_mbps') }}</b><span>下载 Mbps</span></div>
              <div class="kpi"><b>{{ kvNum('up_mbps') }}</b><span>上传 Mbps</span></div>
            </div>
            <PsResult :action="'speed'" :result="result" />
          </template>
        </ResultPane>
      </div>

      <!-- 实用工具 group -->
      <div v-else-if="UTILITY.has(active)" class="pane pane-flush"><UtilityTools :tool="active" /></div>

      <!-- 网络服务 group -->
      <div v-else-if="active === 'localsrv'" class="pane">
        <div class="form-row"><button class="btn" @click="lsVisible = true">打开网络服务</button></div>
        <div class="muted">HTTP/FTP/TFTP/SSH/Telnet/S3/NFS 本地服务启停与配置。</div>
        <LocalServices v-model:visible="lsVisible" />
      </div>
      <div v-else-if="active === 'firewall'" class="pane">
        <div class="form-row"><button class="btn" @click="fwVisible = true">打开防火墙配置</button></div>
        <div class="muted">防火墙规则管理/开关/开机自启（需管理员）。</div>
        <FirewallTabContent v-model:visible="fwVisible" />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, h, ref } from 'vue'
import {
  NetopsTracert, NetopsPSRun, NetopsPortScan,
} from '../../bindings/github.com/junzhoublog/timdft/app'
import PingTest from './PingTest.vue'
import HostDiscovery from './HostDiscovery.vue'
import PsResult from './PsResult.vue'
import UtilityTools from './UtilityTools.vue'
import LocalServices from './localsrv/LocalServices.vue'
import FirewallTabContent from './firewall/FirewallTabContent.vue'

const TOOLS = [
  { key: 'ping', group: '诊断检测', label: 'Ping 测试', icon: '⇄', desc: '丢包 / 时延 / 抖动', btn: '开始 Ping' },
  { key: 'tracert', group: '诊断检测', label: '路由追踪', icon: '⇢', desc: '逐跳 IP 与路径', btn: '开始追踪' },
  { key: 'portscan', group: '诊断检测', label: '端口扫描', icon: '⌗', desc: 'TCP 端口/服务/状态', btn: '开始扫描' },
  { key: 'scan', group: '诊断检测', label: '主机发现', icon: '⌕', desc: 'Ping/TCP/混合 · MAC/厂商 · 角色', action: 'scan', btn: '开始扫描', targetHint: 'CIDR 如 192.168.0.0/24', extraHint: '-Ports 80,443,554' },
  { key: 'port', group: '诊断检测', label: '终端端口', icon: '⤴', desc: 'LLDP/CDP 邻居与交换机端口', action: 'port', btn: '开始定位', targetHint: '（留空）', extraHint: '-Wait 40' },
  { key: 'loop', group: '故障检测', label: '单独环路检测', icon: '∞', desc: '广播/重复帧启发式', action: 'loop', btn: '开始检测', targetHint: '（留空）', extraHint: '-Duration 6' },
  { key: 'dhcp', group: '故障检测', label: 'DHCP 检测', icon: '⌘', desc: 'Offer / 私接小路由', action: 'dhcp', btn: '开始检测', targetHint: '（留空）', extraHint: '（留空）' },
  { key: 'conflict', group: '故障检测', label: 'IP 冲突检测', icon: '⚠', desc: 'SendARP + 快照 / 网关冒充', action: 'conflict', btn: '开始检测', targetHint: 'CIDR 或网关 IP', extraHint: '（留空）' },
  { key: 'speedwan', group: '速度测试', label: '外网测速', icon: '↓', desc: '公网 CDN 下载/上传', action: 'speed', btn: '开始测速' },
  { key: 'speedlan', group: '速度测试', label: '内网测速', icon: '⇄', desc: 'iperf3/内置打流 对端', action: 'speed', btn: '开始测速' },
  { key: 'session', group: '速度测试', label: '会话测试', icon: '≣', desc: '会话统计 / 最大应用连接数', action: 'session', btn: '开始测试', targetHint: '网关:80（可空）', extraHint: '-Step 10 -MaxConnections 20000 -ConfirmLoad' },
  { key: 'wifi', group: '无线和监控', label: 'WiFi 分析', icon: '⌁', desc: 'SSID / BSSID / 信号 / 信道', btn: '读取 WiFi' },
  { key: 'camera', group: '无线和监控', label: '摄像头扫描', icon: '◉', desc: 'ONVIF / 品牌 / 快照', action: 'camera', btn: '开始摄像头扫描', targetHint: 'IP 或 CIDR（可空）', extraHint: '-Auth admin:pass（可选）' },
  { key: 'subnet', group: '实用工具', label: '子网计算', icon: '⌗', desc: 'CIDR/掩码/广播/主机数' },
  { key: 'ipinfo', group: '实用工具', label: 'IP 信息检测', icon: '⌕', desc: '本机网卡 + 公网 IP' },
  { key: 'mac', group: '实用工具', label: 'MAC 地址', icon: '⌗', desc: 'OUI 厂商 + 本机 MAC' },
  { key: 'wifipass', group: '实用工具', label: 'WiFi 密码', icon: '⚿', desc: '已保存配置密钥（本机）' },
  { key: 'route', group: '实用工具', label: '路由表', icon: '⤳', desc: 'IPv4 路由表' },
  { key: 'conntest', group: '实用工具', label: '连接测试', icon: '⇄', desc: 'TCP 端口连通/时延' },
  { key: 'localset', group: '实用工具', label: '本机设置', icon: '⚙', desc: '网卡/IP/DNS + 维护动作' },
  { key: 'toolbox', group: '实用工具', label: '运维百宝箱', icon: '⚒', desc: '常用系统管理台' },
  { key: 'localsrv', group: '网络服务', label: '网络服务', icon: '⛁', desc: 'HTTP/FTP/TFTP/SSH/Telnet/S3/NFS 服务' },
  { key: 'firewall', group: '网络服务', label: '防火墙配置', icon: '⚿', desc: '防火墙规则/开关/自启' },
]
const UTILITY = new Set(['subnet', 'ipinfo', 'mac', 'wifipass', 'route', 'conntest', 'localset', 'toolbox'])
const GROUP_ORDER = ['诊断检测', '故障检测', '速度测试', '无线和监控', '实用工具', '网络服务']
const groups = computed(() => GROUP_ORDER.map(name => ({ name, items: TOOLS.filter(t => t.group === name) })))
const collapsed = ref<Record<string, boolean>>({})
const lsVisible = ref(false)
const fwVisible = ref(false)
const active = ref('ping')
const isPS = computed(() => PS_ACTIONS.has(active.value))
const PS_ACTIONS = new Set(['loop', 'conflict', 'dhcp', 'port', 'camera', 'session', 'wifi'])
const psPresets = computed(() => ({
  loop: ['', '-Duration 6', '-Duration 10'],
  conflict: [''],
  dhcp: ['', '-Wait 8'],
  port: ['', '-Wait 40', '-Wait 60'],
  camera: ['', '-Auth admin:admin'],
  session: ['', '-Step 10 -MaxConnections 20000 -ConfirmLoad', '-RandomPool -ConfirmLoad'],
  wifi: [''],
}[active.value] || []))
const portPresets = [
  { label: '常用', ports: '' },
  { label: 'Web', ports: '80,443,8080,8443' },
  { label: '远程', ports: '22,23,3389,5900' },
  { label: '数据库', ports: '1433,1521,3306,5432,6379,27017' },
  { label: '监控', ports: '554,8000,8080,3702' },
]
const psTimeout = ref(1500)
const current = computed(() => TOOLS.find(t => t.key === active.value) ?? TOOLS[0])

const host = ref('223.5.5.5')
const count = ref(4)
const ip = ref('192.168.0.1')
const url = ref('https://mirrors.aliyun.com/ubuntu-releases/24.04/ubuntu-24.04.1-desktop-amd64.iso')
const loading = ref(false)
const error = ref('')
const result = ref<any>(null)
const advTarget = ref('')
const advExtra = ref('')
const psHost = ref('192.168.0.1')
const psPorts = ref('')
const psResults = ref<any[]>([])
const wanUrl = ref('')
const lanServer = ref('')
const lanPort = ref(9527)
const lanDuration = ref(8)
const lanStreams = ref(4)
const kvNum = (k: string) => { const v = result.value?.kv?.[k]; return v === undefined || v === '' || v === 'skipped' ? '—' : v }

const fmt = (v: any, d = 1) => (v === undefined || v === null || Number.isNaN(Number(v)) ? '-' : Number(v).toFixed(d))
const traceRtts = computed(() => (result.value?.hops || []).map((h: any) => { const m = (h.text || '').match(/(\d+)\s*ms/); return m ? parseInt(m[1]) : null }).filter((x: any) => x !== null))
const traceAvg = computed(() => traceRtts.value.length ? Math.round(traceRtts.value.reduce((a: number, b: number) => a + b, 0) / traceRtts.value.length) : '-')
const traceBars = computed(() => { const hs = (result.value?.hops || []).slice(0, 20); const max = Math.max(1, ...traceRtts.value); return hs.map((h: any, i: number) => { const m = (h.text || '').match(/(\d+)\s*ms/); const v = m ? parseInt(m[1]) : 0; return { ttl: h.ttl, h: Math.max(2, Math.round(70 * v / max)) } }) })

async function run() {
  loading.value = true
  error.value = ''
  result.value = null
  try {
    if (isPS.value) {
      result.value = await NetopsPSRun(current.value.action || active.value, advTarget.value.trim(), advExtra.value.trim())
      return
    }
    switch (active.value) {
      case 'portscan': psResults.value = await NetopsPortScan(psHost.value.trim(), psPorts.value.trim(), psTimeout.value); result.value = psResults.value; break
      case 'speedwan': result.value = await NetopsPSRun('speed', '', wanUrl.value.trim() ? '-SpeedUrl ' + wanUrl.value.trim() : ''); break
      case 'speedlan': result.value = await NetopsPSRun('speed', lanServer.value.trim(), `-Duration ${lanDuration.value} -Streams ${lanStreams.value} -LanPort ${lanPort.value}`); break
      case 'tracert': result.value = await NetopsTracert(host.value.trim()); break
    }
  } catch (e: any) {
    error.value = e?.message || String(e)
  } finally {
    loading.value = false
  }
}

// Small presentational wrapper for result area (loading / error / empty).
const ResultPane = (props: any, { slots }: any) => {
  if (props.loading) return h('div', { class: 'muted' }, '执行中…')
  if (props.error) return h('div', { class: 'err' }, props.error)
  if (props.empty) return h('div', { class: 'muted' }, '输入目标后点击执行')
  return h('div', slots.default?.())
}
</script>

<style scoped>
.netops { display: flex; height: 100%; min-height: 0; }
.netops-side { width: 148px; border-right: 1px solid var(--el-border-color, rgba(127,127,127,.25)); padding: 8px 4px; overflow-y: auto; flex: 0 0 auto; }
.netops-group { margin-bottom: 6px; }
.group-head { display: flex; justify-content: space-between; width: 100%; padding: 6px 10px; background: transparent; border: none; color: inherit; font-size: 12px; font-weight: 700; opacity: .8; cursor: pointer; }
.caret { opacity: .6; }
.netops-cat { display: flex; align-items: center; gap: 8px; padding: 7px 10px 7px 18px; border-radius: 6px; cursor: pointer; font-size: 13px; }
.netops-cat.active { background: var(--el-color-primary-light-9, rgba(64,158,255,.12)); color: var(--el-color-primary, #409eff); font-weight: 600; }
.cat-ic { width: 16px; text-align: center; opacity: .8; }
.netops-main { flex: 1; min-width: 0; padding: 14px 18px; overflow-y: auto; }
.netops-head { display: flex; align-items: baseline; gap: 10px; margin-bottom: 14px; }
.netops-head .desc { font-size: 12px; opacity: .6; }
.form-row { display: flex; gap: 8px; margin-bottom: 14px; }
.inp { flex: 1; min-width: 0; padding: 6px 10px; border: 1px solid var(--el-border-color, rgba(127,127,127,.35)); border-radius: 6px; background: var(--el-fill-color-blank, transparent); color: inherit; }
.inp.small { max-width: 90px; }
.btn { padding: 6px 16px; border: 1px solid var(--el-color-primary, #409eff); background: var(--el-color-primary, #409eff); color: #fff; border-radius: 6px; cursor: pointer; }
.btn:disabled { opacity: .6; cursor: default; }
.kpi-row { display: flex; flex-wrap: wrap; gap: 18px; margin-bottom: 12px; }
.kpi { display: flex; flex-direction: column; }
.kpi b { font-size: 18px; }
.kpi span { font-size: 11px; opacity: .6; }
.tbl { border-collapse: collapse; width: 100%; font-size: 12px; }
.tbl th, .tbl td { text-align: left; padding: 4px 10px; border-bottom: 1px solid var(--el-border-color, rgba(127,127,127,.15)); }
.pane-flush { padding: 0; }
.chip { padding: 3px 10px; border-radius: 999px; border: 1px solid var(--el-border-color, rgba(127,127,127,.3)); background: transparent; color: inherit; cursor: pointer; font-size: 11px; }
.chip.active { border-color: var(--el-color-primary, #10b981); }
.muted { opacity: .65; font-size: 12px; }
.err { color: var(--el-color-danger, #f56c6c); font-size: 12px; }
.raw { max-height: 260px; overflow: auto; font-size: 11px; white-space: pre-wrap; }
</style>