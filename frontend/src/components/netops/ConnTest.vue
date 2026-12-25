<template>
  <div class="nop">
    <div class="nop-bar">
      <button v-for="t in tabs" :key="t.key" class="nop-chip" :class="{ active: tab === t.key }" @click="tab = t.key">{{ t.label }}</button>
    </div>

    <!-- DNS 查询 -->
    <template v-if="tab === 'dns'">
      <div class="nop-bar">
        <input v-model="domain" class="nop-inp wide" placeholder="域名，如 www.baidu.com" @keyup.enter="dns" />
        <button class="nop-btn" :disabled="busy" @click="dns">{{ busy ? '查询中…' : '查询' }}</button>
        <button class="nop-btn ghost" :disabled="!dnsRes" @click="exp('DNS查询', dnsRes)">导出</button>
      </div>
      <template v-if="dnsRes">
        <div class="nop-verdict" :class="dnsRes.ok ? 'good' : 'bad'">域名 {{ dnsRes.domain }} · {{ dnsRes.elapsedMs.toFixed(1) }} ms · {{ dnsRes.message }}</div>
        <div class="nop-panel">
          <div class="nop-title">解析结果</div>
          <table class="nop-tbl">
            <tr><th>类型</th><th>记录</th></tr>
            <tr v-for="(r, i) in dnsRes.records" :key="i"><td>{{ r.type }}</td><td>{{ r.value }}</td></tr>
            <tr v-if="!dnsRes.records.length"><td colspan="2" class="nop-muted">无记录</td></tr>
          </table>
        </div>
      </template>
    </template>

    <!-- 站点连通 -->
    <template v-else-if="tab === 'site'">
      <div class="nop-bar">
        <input v-model="customHost" class="nop-inp wide" placeholder="自定义主机（可选），如 192.168.0.1:443" />
        <button class="nop-btn" :disabled="busy" @click="site">{{ busy ? '测试中…' : '开始测试' }}</button>
        <button class="nop-btn ghost" :disabled="!siteRes.length" @click="exp('站点连通', siteRes)">导出</button>
      </div>
      <template v-if="siteRes.length">
        <div class="nop-kpis">
          <div class="nop-kpi"><span>成功</span><b class="ok">{{ siteOk }}</b></div>
          <div class="nop-kpi"><span>失败</span><b :class="siteRes.length - siteOk ? 'bad' : ''">{{ siteRes.length - siteOk }}</b></div>
          <div class="nop-kpi"><span>平均延迟</span><b>{{ siteAvg.toFixed(1) }}<small style="font-size:10px"> ms</small></b></div>
          <div class="nop-kpi"><span>总览</span><b style="font-size:13px">{{ siteOk === siteRes.length ? '全通' : siteOk ? '有阻断' : '阻断' }}</b></div>
        </div>
        <div class="nop-panel">
          <div class="nop-title">延迟柱状</div>
          <svg viewBox="0 0 300 110" class="nop-bars">
            <line x1="20" y1="90" x2="295" y2="90" stroke="currentColor" stroke-opacity=".3" />
            <g v-for="(b, i) in siteBars" :key="i">
              <rect :x="26 + i * 44" :y="90 - b.h" width="30" :height="b.h" fill="currentColor" :fill-opacity="b.ok ? '.65' : '.2'" />
              <text :x="41 + i * 44" y="100" font-size="7" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ b.label }}</text>
            </g>
          </svg>
        </div>
        <div class="nop-panel nop-scroll">
          <table class="nop-tbl">
            <tr><th>项目</th><th>主机</th><th>端口</th><th>成功</th><th>时延 ms</th><th>详情</th></tr>
            <tr v-for="(r, i) in siteRes" :key="i">
              <td>{{ r.name }}</td><td>{{ r.host }}</td><td>{{ r.port }}</td>
              <td :class="r.ok ? 'ok' : 'bad'">{{ r.ok ? '是' : '否' }}</td>
              <td>{{ r.latencyMs.toFixed(1) }}</td><td class="nop-muted">{{ r.detail }}</td>
            </tr>
          </table>
        </div>
      </template>
    </template>

    <!-- Telnet 端口 -->
    <template v-else-if="tab === 'telnet'">
      <div class="nop-bar">
        <input v-model="telnetTarget" class="nop-inp wide" placeholder="主机，或 telnet 写法：www.baidu.com 80" @keyup.enter="telnet" />
        <label>超时秒<input v-model.number="telnetTimeout" type="number" class="nop-inp num" /></label>
        <button class="nop-btn" :disabled="busy" @click="telnet">{{ busy ? '测试中…' : '测试' }}</button>
        <button class="nop-btn ghost" :disabled="!telnetHistory.length" @click="exp('Telnet端口', telnetHistory)">导出</button>
      </div>
      <template v-if="telnetHistory.length">
        <div class="nop-verdict" :class="telnetHistory[0].ok ? 'good' : 'bad'">
          {{ telnetHistory[0].target }} · {{ telnetHistory[0].ok ? '连通' : '失败' }} · {{ telnetHistory[0].rttMs }} ms
        </div>
        <div class="nop-panel">
          <div class="nop-title">近期测试</div>
          <table class="nop-tbl">
            <tr><th>目标</th><th>状态</th><th>延迟 ms</th></tr>
            <tr v-for="(r, i) in telnetHistory" :key="i"><td>{{ r.target }}</td><td :class="r.ok ? 'ok' : 'bad'">{{ r.ok ? '连通' : '失败' }}</td><td>{{ r.rttMs }}</td></tr>
          </table>
        </div>
      </template>
    </template>

    <!-- MTU -->
    <template v-else-if="tab === 'mtu'">
      <div class="nop-bar">
        <input v-model="mtuHost" class="nop-inp wide" placeholder="目标主机" />
        <button class="nop-btn" :disabled="busy" @click="mtu">{{ busy ? '探测中…' : '开始测试' }}</button>
        <button class="nop-btn ghost" :disabled="!mtuRes" @click="exp('MTU探测', mtuRes)">导出</button>
      </div>
      <template v-if="mtuRes">
        <div class="nop-verdict" :class="mtuRes.maxMtu ? 'good' : 'bad'">目标 {{ mtuRes.host }} · 最大 MTU {{ mtuRes.maxMtu || '—' }} · {{ mtuRes.suggestion }}</div>
        <div class="nop-panel">
          <div class="nop-title">各 MTU 可达性</div>
          <svg viewBox="0 0 300 110" class="nop-bars">
            <line x1="20" y1="90" x2="295" y2="90" stroke="currentColor" stroke-opacity=".3" />
            <g v-for="(b, i) in mtuBars" :key="i">
              <rect :x="26 + i * 30" :y="90 - b.h" width="20" :height="b.h" fill="currentColor" :fill-opacity="b.ok ? '.7' : '.18'" />
              <text :x="36 + i * 30" y="100" font-size="6" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ b.mtu }}</text>
            </g>
          </svg>
        </div>
        <div class="nop-panel">
          <table class="nop-tbl">
            <tr><th>MTU</th><th>payload</th><th>结果</th></tr>
            <tr v-for="(r, i) in mtuRes.rows" :key="i"><td>{{ r.mtu }}</td><td>{{ r.payload }}</td><td :class="r.ok ? 'ok' : 'bad'">{{ r.ok ? '可达' : '不可达' }}</td></tr>
          </table>
        </div>
      </template>
    </template>

    <!-- SSL -->
    <template v-else-if="tab === 'ssl'">
      <div class="nop-bar">
        <input v-model="sslHost" class="nop-inp wide" placeholder="域名或 URL，如 www.baidu.com" @keyup.enter="ssl" />
        <button class="nop-btn" :disabled="busy" @click="ssl">{{ busy ? '检查中…' : '检查证书' }}</button>
        <button class="nop-btn ghost" :disabled="!sslRes" @click="exp('SSL证书', sslRes)">导出</button>
      </div>
      <template v-if="sslRes">
        <div v-if="sslRes.error" class="nop-err">{{ sslRes.error }}</div>
        <template v-else>
          <div class="nop-verdict" :class="sslRes.health === '健康' ? 'good' : sslRes.health === '已过期' ? 'bad' : 'warn'">
            {{ sslRes.host }} · {{ sslRes.health }} · 剩余 {{ sslRes.daysLeft }} 天 · {{ sslRes.protocol }}
          </div>
          <div class="nop-kpis">
            <div class="nop-kpi"><span>剩余天数</span><b :class="sslRes.daysLeft < 30 ? 'warn' : 'ok'">{{ sslRes.daysLeft }}</b></div>
            <div class="nop-kpi"><span>协议</span><b style="font-size:13px">{{ sslRes.protocol }}</b></div>
            <div class="nop-kpi"><span>颁发者</span><b style="font-size:12px">{{ sslRes.issuer }}</b></div>
          </div>
          <div class="nop-panel">
            <div class="nop-title">证书详情</div>
            <table class="nop-tbl">
              <tr><th>主题</th><td>{{ sslRes.subject }}</td></tr>
              <tr><th>有效期</th><td>{{ sslRes.notBefore }} ~ {{ sslRes.notAfter }}</td></tr>
              <tr><th>套件</th><td>{{ sslRes.cipher }}</td></tr>
              <tr><th>序列号</th><td class="nop-muted">{{ sslRes.serial }}</td></tr>
              <tr><th>DNS 名</th><td class="nop-muted">{{ (sslRes.dnsNames || []).join(', ') }}</td></tr>
            </table>
          </div>
        </template>
      </template>
    </template>

    <!-- 连接统计 -->
    <template v-else-if="tab === 'stats'">
      <div class="nop-bar">
        <button class="nop-btn" :disabled="busy" @click="stats">刷新统计</button>
        <button class="nop-btn ghost" :disabled="!statsRes" @click="exp('连接统计', statsRes)">导出</button>
      </div>
      <template v-if="statsRes">
        <div class="nop-kpis">
          <div class="nop-kpi"><span>总连接</span><b>{{ statsRes.total }}</b></div>
          <div class="nop-kpi"><span>远程 IP</span><b>{{ statsRes.uniqueRemote }}</b></div>
        </div>
        <div class="nop-grid">
          <div class="nop-panel">
            <div class="nop-title">状态分布</div>
            <table class="nop-tbl"><tr><th>状态</th><th>数量</th></tr>
              <tr v-for="(v, k) in statsRes.byState" :key="k"><td>{{ k }}</td><td>{{ v }}</td></tr>
            </table>
          </div>
          <div class="nop-panel">
            <div class="nop-title">Top 远程 IP</div>
            <table class="nop-tbl"><tr><th>远程 IP</th><th>连接数</th></tr>
              <tr v-for="r in statsRes.byRemote" :key="r.name"><td>{{ r.name }}</td><td>{{ r.count }}</td></tr>
            </table>
          </div>
        </div>
        <div class="nop-panel">
          <div class="nop-title">服务端口命中</div>
          <table class="nop-tbl"><tr><th>服务</th><th>数量</th></tr>
            <tr v-for="r in statsRes.byService" :key="r.name"><td>{{ r.name }}</td><td>{{ r.count }}</td></tr>
            <tr v-if="!statsRes.byService.length"><td colspan="2" class="nop-muted">无常见服务命中</td></tr>
          </table>
        </div>
      </template>
    </template>

    <!-- 端口进程 -->
    <template v-else-if="tab === 'ports'">
      <div class="nop-bar">
        <input v-model="portFilter" class="nop-inp" placeholder="端口筛选" />
        <label class="nop-chip" style="cursor:pointer"><input v-model="onlyListen" type="checkbox" /> 仅监听</label>
        <label class="nop-chip" style="cursor:pointer"><input v-model="onlyKnown" type="checkbox" /> 仅已识别</label>
        <button class="nop-btn" :disabled="busy" @click="ports">刷新</button>
        <button class="nop-btn ghost" :disabled="!portRows.length" @click="exp('端口进程', portShown)">导出</button>
      </div>
      <div class="nop-muted" v-if="portRows.length">共 {{ portRows.length }} · 识别 {{ knownCount }} · 显示 {{ portShown.length }}</div>
      <div class="nop-panel nop-scroll">
        <table class="nop-tbl">
          <tr><th>协议</th><th>端口</th><th>服务</th><th>分类</th><th>本地</th><th>状态</th><th>进程</th><th>风险</th></tr>
          <tr v-for="(r, i) in portShown" :key="i">
            <td>TCP</td><td>{{ r.localPort }}</td><td>{{ r.service }}</td><td>{{ r.category }}</td>
            <td class="nop-muted">{{ r.local }}</td><td>{{ r.state }}</td><td>{{ r.process || r.pid }}</td>
            <td :class="r.risk === '高' ? 'bad' : r.risk === '中' ? 'warn' : 'ok'">{{ r.risk }}</td>
          </tr>
          <tr v-if="!portShown.length"><td colspan="8" class="nop-muted">{{ busy ? '读取中…' : '无匹配数据' }}</td></tr>
        </table>
      </div>
    </template>

    <!-- 密码生成 -->
    <template v-else>
      <div class="nop-bar">
        <label>长度<input v-model.number="pwLen" type="number" class="nop-inp num" /></label>
        <label class="nop-chip" style="cursor:pointer"><input v-model="pwUpper" type="checkbox" /> 大写</label>
        <label class="nop-chip" style="cursor:pointer"><input v-model="pwLower" type="checkbox" /> 小写</label>
        <label class="nop-chip" style="cursor:pointer"><input v-model="pwDigit" type="checkbox" /> 数字</label>
        <label class="nop-chip" style="cursor:pointer"><input v-model="pwSpecial" type="checkbox" /> 特殊</label>
        <button class="nop-btn" @click="genPw">生成</button>
        <button class="nop-btn ghost" :disabled="!pw" @click="copy(pw)">复制</button>
      </div>
      <div v-if="pw" class="nop-panel">
        <div class="nop-title">强度 {{ pwStrength }} · 长度 {{ pw.length }} · 熵估计 {{ pwEntropy }} bit</div>
        <pre class="nop-log" style="font-size:15px">{{ pw }}</pre>
      </div>
      <div v-if="pwHistory.length" class="nop-panel">
        <div class="nop-title">最近生成</div>
        <table class="nop-tbl"><tr v-for="(p, i) in pwHistory" :key="i"><td>{{ p }}</td></tr></table>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NetopsDnsLookup, NetopsSiteTest, NetopsConnTest, NetopsMtuProbe, NetopsSslCheck, NetopsConnStats, NetopsPortProcess } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'
import './netops.css'

const tabs = [
  { key: 'dns', label: 'DNS查询' }, { key: 'site', label: '站点测试' }, { key: 'telnet', label: 'Telnet端口' },
  { key: 'mtu', label: 'MTU测试' }, { key: 'ssl', label: 'SSL检查' }, { key: 'stats', label: '连接统计' },
  { key: 'ports', label: '端口进程' }, { key: 'pw', label: '密码生成' },
]
const tab = ref('dns')
const busy = ref(false)
const domain = ref('www.baidu.com')
const dnsRes = ref<any>(null)
const customHost = ref('')
const siteRes = ref<any[]>([])
const telnetTarget = ref('www.baidu.com 80')
const telnetTimeout = ref(3)
const telnetHistory = ref<any[]>([])
const mtuHost = ref('www.baidu.com')
const mtuRes = ref<any>(null)
const sslHost = ref('www.baidu.com')
const sslRes = ref<any>(null)
const statsRes = ref<any>(null)
const portRows = ref<any[]>([])
const portFilter = ref('')
const onlyListen = ref(false)
const onlyKnown = ref(false)
const pwLen = ref(16)
const pwUpper = ref(true); const pwLower = ref(true); const pwDigit = ref(true); const pwSpecial = ref(true)
const pw = ref('')
const pwHistory = ref<string[]>([])

const siteOk = computed(() => siteRes.value.filter(r => r.ok).length)
const siteAvg = computed(() => {
  const ok = siteRes.value.filter(r => r.ok)
  return ok.length ? ok.reduce((a, r) => a + r.latencyMs, 0) / ok.length : 0
})
const siteBars = computed(() => {
  const max = Math.max(1, ...siteRes.value.map(r => r.latencyMs))
  return siteRes.value.map(r => ({ label: r.name.slice(0, 5), ok: r.ok, h: Math.max(2, Math.round(70 * r.latencyMs / max)) }))
})
const mtuBars = computed(() => (mtuRes.value?.rows || []).map((r: any) => ({ mtu: r.mtu, ok: r.ok, h: r.ok ? 70 : 8 })))
const knownCount = computed(() => portRows.value.filter(r => r.service !== '未识别').length)
const portShown = computed(() => portRows.value.filter(r => {
  if (onlyListen.value && r.state !== 'Listen') return false
  if (onlyKnown.value && r.service === '未识别') return false
  if (portFilter.value && !String(r.localPort).includes(portFilter.value.trim())) return false
  return true
}))
const pwEntropy = computed(() => {
  let pool = 0
  if (pwUpper.value) pool += 26
  if (pwLower.value) pool += 26
  if (pwDigit.value) pool += 10
  if (pwSpecial.value) pool += 32
  return pool ? Math.round(pw.value.length * Math.log2(pool)) : 0
})
const pwStrength = computed(() => (pwEntropy.value >= 100 ? '强' : pwEntropy.value >= 60 ? '中' : '弱'))

async function guard(fn: () => Promise<void>) { busy.value = true; try { await fn() } finally { busy.value = false } }
const dns = () => guard(async () => { dnsRes.value = await NetopsDnsLookup(domain.value.trim()) })
const site = () => guard(async () => { siteRes.value = await NetopsSiteTest(customHost.value.trim()) })
async function telnet() {
  const f = telnetTarget.value.trim().split(/\s+/)
  const host = f[0]
  const port = parseInt(f[1] || '80', 10) || 80
  await guard(async () => {
    const r = await NetopsConnTest(host, port, telnetTimeout.value * 1000)
    telnetHistory.value.unshift({ target: r.target, ok: r.state === 'open', rttMs: r.rttMs || '—' })
    if (telnetHistory.value.length > 12) telnetHistory.value.pop()
  })
}
const mtu = () => guard(async () => { mtuRes.value = await NetopsMtuProbe(mtuHost.value.trim()) })
const ssl = () => guard(async () => { sslRes.value = await NetopsSslCheck(sslHost.value.trim()) })
const stats = () => guard(async () => { statsRes.value = await NetopsConnStats() })
const ports = () => guard(async () => { portRows.value = await NetopsPortProcess() })
function genPw() {
  let pool = ''
  if (pwUpper.value) pool += 'ABCDEFGHJKLMNPQRSTUVWXYZ'
  if (pwLower.value) pool += 'abcdefghijkmnopqrstuvwxyz'
  if (pwDigit.value) pool += '23456789'
  if (pwSpecial.value) pool += '!@#$%^&*()-_=+[]{}'
  if (!pool) return
  const arr = new Uint32Array(pwLen.value)
  crypto.getRandomValues(arr)
  pw.value = Array.from(arr, v => pool[v % pool.length]).join('')
  pwHistory.value.unshift(pw.value)
  if (pwHistory.value.length > 6) pwHistory.value.pop()
}
async function copy(t: string) { try { await navigator.clipboard.writeText(t) } catch { /* ignore */ } }
function exp(name: string, data: any) { downloadText(`${name}-${stamp()}.txt`, JSON.stringify(data, null, 2)) }
</script>