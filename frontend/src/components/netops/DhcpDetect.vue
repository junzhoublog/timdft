<template>
  <div class="dh">
    <!-- 标题行右侧：判定徽标 + 操作 -->
    <Teleport to=".netops-head-acts">
      <span class="dh-pill" :class="riskState">{{ riskLabel }}</span>
      <span class="dh-pill" :class="adminPill.tone">{{ adminPill.text }}</span>
      <span v-if="d" class="dh-pill cyan">{{ d.servers.length }} 台服务器</span>
      <button v-if="showElevate" type="button" class="dh-ghost" title="以管理员身份重启 TIMDFT（UAC）" @click="elevate">以管理员身份重启</button>
      <button type="button" class="dh-ghost" :disabled="loading" @click="refresh">刷新</button>
      <button type="button" class="dh-ghost" :disabled="!result" @click="exportReport">导出</button>
      <button type="button" class="dh-run" :disabled="loading" @click="run">{{ loading ? '检测中…' : '开始检测' }}</button>
    </Teleport>

    <!-- 权限/抓包说明（信息提示，非操作） -->
    <div v-if="elevated" class="dh-notice warn"><b>已请求以管理员身份重启</b><span>UAC 通过后请关闭当前实例，使用新启动的管理员实例。</span></div>
    <div class="dh-notice" :class="{ warn: blocked, ok: d && !d.bad && d.offers.length }">
      <b>{{ blocked ? '本次未能绑定 UDP 68' : 'DHCP 探测说明' }}</b>
      <span>Windows 绑定 UDP 68 才能收 Offer，普通权限会报 10013；未提权时依赖 Npcap 抓包。指定网卡广播 Discover，多台服务器即告警。</span>
    </div>

    <!-- 参数卡 -->
    <div class="dh-panel dh-ctrl">
      <label class="dh-field">本机网卡
        <select v-model="iface" class="dh-inp" :disabled="loading">
          <option value="">自动（默认网卡）</option>
          <option v-for="n in ifaces" :key="n.name" :value="n.name">{{ n.label }}</option>
        </select>
      </label>
      <label class="dh-field sm">等待(s)
        <input v-model.number="wait" type="number" min="2" max="60" class="dh-inp" :disabled="loading" />
      </label>
      <div class="dh-msg">
        <p v-if="error" class="dh-err">{{ error }}</p>
        <p v-else-if="loading" class="dh-ok">发送 Discover，等待 Offer…</p>
        <p v-else class="dh-hint">共 {{ ifaces.length }} 个地址可选（含虚拟/VPN/未连接）。选真实业务网卡；若出现多台服务器，请核实是否存在私接 DHCP。</p>
      </div>
    </div>

    <div v-if="loading" class="dh-prog"><i></i></div>

    <!-- KPI -->
    <div class="dh-kpis">
      <div class="dh-kpi" :class="riskState"><span>风险判定</span><b>{{ riskLabel }}</b></div>
      <div class="dh-kpi"><span>发现服务器</span><b :class="{ bad: d && d.servers.length > 1 }">{{ d?.servers.length ?? '—' }}</b></div>
      <div class="dh-kpi"><span>Offer 数</span><b>{{ d?.offers.length ?? '—' }}</b></div>
      <div class="dh-kpi"><span>探测网卡</span><b class="small">{{ iface || '默认' }}</b></div>
      <div class="dh-kpi"><span>耗时</span><b class="small">{{ elapsed ? elapsed + ' s' : '—' }}</b></div>
    </div>

    <div v-if="loading && !d" class="dh-loading"><i></i>正在广播 Discover 并监听 Offer…</div>

    <template v-if="d">
      <div class="dh-verdict" :class="d.bad ? 'bad' : d.warn ? 'warn' : 'good'">{{ d.verdict }}</div>

      <!-- 图表 -->
      <div class="dh-body">
        <section class="dh-panel">
          <div class="dh-sec">服务器分布</div>
          <div v-if="donut.length" class="dh-donutwrap">
            <svg width="160" height="160" viewBox="0 0 120 120" role="img" :aria-label="`DHCP 服务器分布，共 ${d.servers.length} 台`">
              <circle cx="60" cy="60" r="54" fill="none" stroke="var(--line)" stroke-width="16" />
              <circle v-for="s in donut" :key="s.server" cx="60" cy="60" r="54" fill="none" :stroke="s.color" stroke-width="16"
                :stroke-dasharray="`${s.dash} ${s.gap}`" :stroke-dashoffset="-s.offset" transform="rotate(-90 60 60)" />
              <text x="60" y="58" text-anchor="middle" font-size="22" font-weight="800" fill="var(--text)">{{ d.servers.length }}</text>
              <text x="60" y="74" text-anchor="middle" font-size="9" fill="var(--muted)">台服务器</text>
            </svg>
            <table class="dh-tbl">
              <thead><tr><th>服务器</th><th>Offer 数</th></tr></thead>
              <tbody>
                <tr v-for="(s, i) in serverCounts" :key="s.server">
                  <td><i class="dh-dot" :style="{ background: palette[i % palette.length] }"></i><span class="mono">{{ s.server }}</span></td>
                  <td class="mono">{{ s.count }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <div v-else class="dh-empty">开始后展示 DHCP 服务器占比</div>
        </section>
        <section class="dh-panel">
          <div class="dh-sec">租约时长（小时）</div>
          <svg v-if="leaseBars.length" width="300" height="120" viewBox="0 0 300 120" class="dh-bars" role="img" aria-label="各服务器租约时长柱状图">
            <line x1="20" y1="92" x2="295" y2="92" stroke="var(--line)" stroke-width="1" />
            <g v-for="(b, i) in leaseBars" :key="i">
              <rect :x="26 + i * 44" :y="92 - b.h" width="28" :height="b.h" rx="3" fill="var(--teal)" fill-opacity=".8" />
              <text :x="40 + i * 44" y="106" font-size="8" text-anchor="middle" fill="var(--muted)">{{ b.label }}</text>
              <text :x="40 + i * 44" :y="88 - b.h" font-size="8" text-anchor="middle" fill="var(--text)">{{ b.hours }}</text>
            </g>
          </svg>
          <div v-else class="dh-empty">开始后展示各服务器租约（小时）</div>
        </section>
      </div>

      <!-- Offer 卡片 -->
      <div class="dh-cards">
        <div v-for="(o, i) in d.offers" :key="i" class="dh-card" :class="{ multi: d.servers.length > 1 }">
          <div class="dh-ct"><span>DHCP #{{ i + 1 }}</span><em class="mono">{{ o.serverId || o.from || '未知服务器' }}</em></div>
          <div class="dh-row"><span>分配 IP</span><b class="mono">{{ o.offeredIp || '—' }}</b></div>
          <div class="dh-row"><span>掩码</span><b class="mono">{{ o.mask || '—' }}</b></div>
          <div class="dh-row"><span>网关</span><b class="mono">{{ o.gateway || '—' }}</b></div>
          <div class="dh-row"><span>DNS</span><b class="mono">{{ o.dns || '—' }}</b></div>
          <div class="dh-row"><span>租约</span><b class="mono">{{ o.lease ? `${o.lease}s (${(o.lease / 3600).toFixed(1)}h)` : '—' }}</b></div>
        </div>
        <div v-if="!d.offers.length" class="dh-empty-wide">未收到 Offer。若出现多台服务器，请核实是否存在私接 DHCP。</div>
      </div>

      <!-- 提示 -->
      <section v-if="d.hints.length" class="dh-panel">
        <div class="dh-sec">提示</div>
        <ul class="dh-sugs"><li v-for="(h, i) in d.hints" :key="i">{{ h.replace(/^\[dhcp\]\s*/, '') }}</li></ul>
      </section>
    </template>

    <section v-else-if="!loading && !error" class="dh-panel">
      <div class="dh-sec">Offer 明细</div>
      <div class="dh-empty-wide">开始后展示 Offer 卡片（服务器 / 分配 IP / 掩码 / 网关 / DNS / 租约）。选择真实业务网卡后开始检测。</div>
    </section>

    <details class="dh-raw">
      <summary>运行日志 · 原始输出</summary>
      <pre class="dh-log">{{ result?.raw || '发送 Discover…' }}</pre>
    </details>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { NetopsPSRun, NetopsPSStart, NetopsPSStatus, NetopsPSStop, NetopsLocalSettings, ElevateSelf } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { parseDhcp } from './parse'
import { downloadText, stamp } from './export'

const iface = ref('')
const wait = ref(8)
const loading = ref(false)
const error = ref('')
const result = ref<any>(null)
const ifaces = ref<{ name: string; label: string }[]>([])
const env = ref<any>(null)
const elapsed = ref(0)
const d = computed(() => (result.value && !result.value.error ? parseDhcp(result.value) : null))
const blocked = computed(() => /无法绑定 UDP 68/.test(result.value?.raw || ''))
const palette = ['var(--teal)', 'var(--orange)', 'var(--blue)', 'var(--amber)', '#a78bfa']

const riskState = computed(() => {
  if (error.value) return 'error'
  if (!d.value) return 'idle'
  if (!d.value.offers.length) return 'none'
  return d.value.servers.length > 1 ? 'warn' : 'ok'
})
const riskLabel = computed(() => ({ idle: '待测', error: '失败', none: '无 Offer', ok: '正常 · 单 DHCP', warn: '告警 · 多 DHCP' } as Record<string, string>)[riskState.value])
const adminPill = computed(() => {
  const admin = env.value?.kv?.admin
  if (admin === 'True') return { text: '管理员', tone: 'ok' }
  if (admin === 'False') return { text: '需提权 · 依赖 Npcap', tone: 'warn' }
  return { text: '权限未知', tone: '' }
})

const parseJson = (s: string) => { try { const v = JSON.parse(s); return Array.isArray(v) ? v : v ? [v] : [] } catch { return [] } }
const VIRTUAL_RE = /(vpn|tap|tun|virtual|vmware|virtualbox|hyper-v|loopback|zerotier|tailscale|wireguard|ppp|bluetooth|蓝牙|虚拟|sangfor|atrust)/i
const WIRELESS_RE = /(wi-?fi|wlan|wireless|无线)/i
async function refresh() {
  try {
    const s = await NetopsLocalSettings()
    const ad = parseJson(s.adapters)
    const ip = parseJson(s.ip)
    // 与参考一致：全部地址可选（含虚拟/VPN/未连接），物理已连接网卡排在前面
    const rows = ad.map((a: any) => {
      const r = ip.find((x: any) => x.InterfaceAlias === a.Name)
      const desc = String(a.InterfaceDescription || '')
      const name = String(a.Name || '')
      return { name, ip: r?.IPAddress || '', up: a.Status === 'Up', virt: VIRTUAL_RE.test(desc) || VIRTUAL_RE.test(name), wifi: WIRELESS_RE.test(desc) || WIRELESS_RE.test(name) }
    }).filter((a: any) => a.name)
    rows.sort((a: any, b: any) => Number(a.virt) - Number(b.virt) || Number(b.up) - Number(a.up) || Number(!!b.ip) - Number(!!a.ip))
    ifaces.value = rows.map((a: any) => ({
      name: a.name,
      label: `${a.virt ? '[虚拟]' : a.wifi ? '[无线]' : '[有线]'} ${a.name}${a.ip ? ` (${a.ip})` : ''}${a.up ? '' : ' · 未连接'}`,
    }))
    if (!iface.value && ifaces.value.length) iface.value = ifaces.value[0].name
  } catch { /* 网卡列表不可用时保留自动模式 */ }
  try { env.value = await NetopsPSRun('check', '', '') } catch { /* 环境检测失败不阻塞检测 */ }
}

// 参考「以管理员身份重启」：UDP 68 绑定需要管理员，复用 F27 ElevateSelf
const showElevate = computed(() => env.value?.kv?.admin === 'False')
const elevated = ref(false)
async function elevate() {
  try { await ElevateSelf(); elevated.value = true } catch (e: any) { error.value = e?.message || String(e) }
}

// 异步检测作业（对应 start_dhcp_detect），轮询而非阻塞等待
const jobId = ref('')
let pollTimer: ReturnType<typeof setInterval> | null = null
async function poll() {
  if (!jobId.value) return
  try {
    const st = await NetopsPSStatus(jobId.value)
    if (!st.done) return
    if (pollTimer) { clearInterval(pollTimer); pollTimer = null }
    result.value = st.result
    if (st.result?.error) error.value = st.result.error
    loading.value = false
  } catch (e: any) {
    error.value = e?.message || String(e)
    if (pollTimer) { clearInterval(pollTimer); pollTimer = null }
    loading.value = false
  }
}
async function run() {
  if (loading.value) return
  loading.value = true
  error.value = ''
  result.value = null
  elevated.value = false
  elapsed.value = 0
  const t0 = Date.now()
  try {
    const name = iface.value.trim().replace(/"/g, '')
    const seconds = Math.max(2, Math.min(60, wait.value || 8))
    const extra = `-Wait ${seconds}` + (name ? ` -Iface "${name}"` : '')
    jobId.value = await NetopsPSStart('dhcp', '', extra)
    // 同一计时器驱动耗时显示与状态轮询
    pollTimer = setInterval(() => { elapsed.value = Math.round((Date.now() - t0) / 100) / 10; poll() }, 1000)
    await poll()
  } catch (e: any) {
    error.value = e?.message || String(e)
    loading.value = false
  }
}
onUnmounted(() => {
  if (pollTimer) clearInterval(pollTimer)
  if (jobId.value) NetopsPSStop(jobId.value).catch(() => {})
})
onMounted(refresh)

const serverCounts = computed(() => {
  const m = new Map<string, number>()
  for (const o of d.value?.offers || []) {
    const k = o.serverId || o.from
    m.set(k, (m.get(k) || 0) + 1)
  }
  return [...m.entries()].map(([server, count]) => ({ server, count }))
})
const CIRC = 2 * Math.PI * 54
const donut = computed(() => {
  const list = serverCounts.value
  const total = list.reduce((a, b) => a + b.count, 0) || 1
  let acc = 0
  return list.map((s, i) => {
    const len = (s.count / total) * CIRC
    const seg = { server: s.server, color: palette[i % palette.length], dash: Math.max(0, len - 1.5), gap: CIRC - Math.max(0, len - 1.5), offset: acc }
    acc += len
    return seg
  })
})
const leaseBars = computed(() => {
  const list = (d.value?.leaseHours || []).slice(0, 6)
  const max = Math.max(1, ...list.map(l => l.hours))
  return list.map(l => ({ label: l.server.split('.').slice(-1)[0], hours: l.hours, h: Math.max(2, Math.round(70 * l.hours / max)) }))
})

function exportReport() {
  if (!d.value) return
  const rows = d.value.offers.map(o => `${o.serverId || o.from}\t${o.offeredIp}\t${o.mask}\t${o.gateway}\t${o.dns}\t${o.lease}`).join('\n')
  downloadText(`DHCP检测-${stamp()}.txt`, `${d.value.verdict}\n\n服务器\t分配IP\t掩码\t网关\tDNS\t租约秒\n${rows}\n\n${result.value?.raw || ''}`)
}
</script>

<style scoped>
.dh {
  --panel: #111827; --panel2: #162033; --line: rgba(94, 234, 212, .14); --line-soft: rgba(148, 163, 184, .12);
  --text: #e8eef9; --muted: #8b9bb4; --teal: #2dd4bf; --teal-dim: rgba(45, 212, 191, .15);
  --blue: #38bdf8; --amber: #fbbf24; --orange: #fb923c; --rose: #fb7185; --green: #34d399;
  --shadow: 0 12px 40px rgba(0, 0, 0, .45);
  --mono: 'JetBrains Mono Variable', 'Cascadia Mono', Consolas, monospace;
  display: flex; flex-direction: column; gap: 10px; color: var(--text); font-size: 13px;
}
:root[data-theme='light'] .dh {
  --panel: #ffffff; --panel2: #f8fafc; --line: rgba(15, 23, 42, .1); --line-soft: rgba(15, 23, 42, .06);
  --text: #0f172a; --muted: #64748b; --teal: #0d9488; --teal-dim: rgba(13, 148, 136, .12);
  --blue: #0284c7; --amber: #d97706; --orange: #ea580c; --rose: #e11d48; --green: #059669;
  --shadow: 0 8px 24px rgba(15, 23, 42, .08);
}
.mono { font-family: var(--mono); }
.dh-bar { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; }
.dh-acts { margin-left: auto; display: flex; flex-wrap: wrap; gap: 6px; }
.dh-pill { font-size: 11px; padding: 2px 9px; border-radius: 99px; border: 1px solid var(--line-soft); background: var(--panel); color: var(--muted); }
.dh-pill.ok { color: var(--green); font-weight: 700; border-color: color-mix(in srgb, var(--green) 40%, transparent); }
.dh-pill.warn { color: var(--orange); font-weight: 700; border-color: color-mix(in srgb, var(--orange) 40%, transparent); }
.dh-pill.none, .dh-pill.error { color: var(--rose); font-weight: 700; border-color: color-mix(in srgb, var(--rose) 40%, transparent); }
.dh-pill.cyan { color: var(--teal); }
.dh-run, .dh-ghost { font-family: inherit; cursor: pointer; border-radius: 9px; transition: background .15s, border-color .15s, box-shadow .15s, transform .15s; }
.dh-run { border: 0; padding: 8px 16px; font-size: 13px; font-weight: 700; color: #041016; background: linear-gradient(135deg, #2dd4bf, #38bdf8); box-shadow: 0 8px 24px rgba(45, 212, 191, .28); }
.dh-run:hover:not(:disabled) { transform: translateY(-1px); filter: brightness(1.05); }
.dh-run:disabled { opacity: .55; cursor: not-allowed; }
.dh-ghost { border: 1px solid var(--line); padding: 7px 14px; font-size: 13px; color: var(--text); background: color-mix(in srgb, var(--text) 3%, transparent); }
.dh-ghost:hover:not(:disabled) { background: var(--teal-dim); border-color: color-mix(in srgb, var(--teal) 45%, transparent); }
.dh-ghost:disabled { opacity: .45; cursor: not-allowed; }
.dh-notice { display: flex; flex-direction: column; gap: 2px; padding: 10px 13px; border-radius: 10px; background: color-mix(in srgb, var(--orange) 10%, transparent); border: 1px solid color-mix(in srgb, var(--orange) 32%, transparent); }
.dh-notice b { font-size: 13px; color: var(--orange); }
.dh-notice span { font-size: 11px; color: var(--muted); line-height: 1.45; }
.dh-notice.ok { background: color-mix(in srgb, var(--green) 9%, transparent); border-color: color-mix(in srgb, var(--green) 32%, transparent); }
.dh-notice.ok b { color: var(--green); }
.dh-notice.warn { background: color-mix(in srgb, var(--rose) 10%, transparent); border-color: color-mix(in srgb, var(--rose) 35%, transparent); }
.dh-notice.warn b { color: var(--rose); }
.dh-panel { background: linear-gradient(180deg, var(--teal-dim), transparent 42%), var(--panel); border: 1px solid var(--line-soft); border-radius: 12px; padding: 12px 14px; box-shadow: var(--shadow); }
.dh-ctrl { display: grid; grid-template-columns: minmax(200px, 1.4fr) 110px 1fr; gap: 10px; align-items: end; }
.dh-field { display: flex; flex-direction: column; gap: 4px; font-size: 11px; color: var(--muted); }
.dh-inp { height: 32px; border: 1px solid var(--line); border-radius: 8px; background: var(--panel2); color: var(--text); padding: 0 9px; font-size: 12px; font-family: inherit; min-width: 0; }
.dh-inp:focus { outline: none; border-color: color-mix(in srgb, var(--teal) 60%, transparent); }
select.dh-inp { appearance: auto; }
.dh-msg { min-width: 0; padding-bottom: 3px; }
.dh-hint, .dh-ok, .dh-err { margin: 0; font-size: 12px; line-height: 1.5; }
.dh-hint { color: var(--muted); }
.dh-ok { color: var(--green); }
.dh-err { color: var(--rose); }
.dh-prog { height: 5px; border-radius: 99px; background: var(--panel2); overflow: hidden; }
.dh-prog i { display: block; height: 100%; width: 40%; border-radius: inherit; background: linear-gradient(90deg, var(--teal), var(--blue)); animation: dh-slide 1.1s ease-in-out infinite; }
.dh-kpis { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: 10px; }
.dh-kpi { background: var(--panel); border: 1px solid var(--line-soft); border-left: 3px solid var(--line); border-radius: 10px; padding: 10px 12px; display: flex; flex-direction: column; gap: 4px; box-shadow: var(--shadow); }
.dh-kpi span { font-size: 11px; color: var(--muted); }
.dh-kpi b { font-size: 18px; font-family: var(--mono); }
.dh-kpi b.small { font-size: 13px; }
.dh-kpi b.bad { color: var(--rose); }
.dh-kpi.ok { border-left-color: var(--green); }
.dh-kpi.warn { border-left-color: var(--orange); background: color-mix(in srgb, var(--orange) 6%, var(--panel)); }
.dh-kpi.none, .dh-kpi.error { border-left-color: var(--rose); }
.dh-verdict { padding: 9px 13px; border-radius: 9px; font-size: 12px; font-weight: 600; border: 1px solid currentColor; }
.dh-verdict.good { color: var(--green); background: color-mix(in srgb, var(--green) 8%, transparent); }
.dh-verdict.bad { color: var(--rose); background: color-mix(in srgb, var(--rose) 8%, transparent); }
.dh-verdict.warn { color: var(--amber); background: color-mix(in srgb, var(--amber) 8%, transparent); }
.dh-loading { display: flex; align-items: center; gap: 8px; font-size: 12px; color: var(--muted); padding: 6px 2px; }
.dh-loading i { width: 7px; height: 7px; border-radius: 50%; background: var(--amber); animation: dh-ping 1.4s ease-out infinite; }
.dh-sec { font-size: 10px; letter-spacing: 1px; text-transform: uppercase; color: var(--muted); font-weight: 700; margin-bottom: 8px; }
.dh-body { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
.dh-donutwrap { display: flex; align-items: center; gap: 14px; flex-wrap: wrap; }
.dh-bars { max-width: 100%; height: auto; }
.dh-tbl { width: 100%; border-collapse: collapse; font-size: 12px; flex: 1; min-width: 160px; }
.dh-tbl th, .dh-tbl td { padding: 5px 8px; border-bottom: 1px solid var(--line-soft); text-align: left; }
.dh-tbl th { color: var(--muted); font-weight: 600; font-size: 11px; }
.dh-dot { display: inline-block; width: 8px; height: 8px; border-radius: 2px; margin-right: 6px; vertical-align: middle; }
.dh-empty { display: flex; align-items: center; justify-content: center; min-height: 120px; color: var(--muted); font-size: 12px; text-align: center; }
.dh-empty.big { padding: 32px 18px; border: 1px dashed var(--line-soft); border-radius: 12px; }
.dh-cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(260px, 1fr)); gap: 10px; }
.dh-card { background: var(--panel); border: 1px solid var(--line-soft); border-left: 3px solid var(--teal); border-radius: 10px; padding: 12px; box-shadow: var(--shadow); }
.dh-card.multi { border-left-color: var(--orange); }
.dh-ct { display: flex; justify-content: space-between; gap: 8px; margin-bottom: 8px; font-size: 13px; font-weight: 700; }
.dh-ct em { font-style: normal; color: var(--teal); font-weight: 600; }
.dh-card.multi .dh-ct em { color: var(--orange); }
.dh-row { display: flex; justify-content: space-between; gap: 8px; font-size: 12px; padding: 4px 0; border-bottom: 1px dashed var(--line-soft); }
.dh-row:last-child { border-bottom: 0; }
.dh-row span { color: var(--muted); }
.dh-row b { font-weight: 600; text-align: right; word-break: break-all; }
.dh-empty-wide { grid-column: 1 / -1; color: var(--muted); font-size: 12px; padding: 24px; text-align: center; }
.dh-sugs { margin: 0; padding-left: 18px; font-size: 12px; opacity: .9; }
.dh-sugs li { margin-bottom: 5px; line-height: 1.5; }
.dh-log { max-height: 240px; overflow: auto; font-size: 11px; font-family: var(--mono); color: var(--text); opacity: .9; white-space: pre-wrap; word-break: break-all; background: var(--panel2); border-radius: 8px; padding: 10px; margin: 8px 0 0; }
.dh-raw { border: 1px solid var(--line-soft); border-radius: 12px; background: var(--panel); padding: 10px 14px; }
.dh-raw summary { cursor: pointer; font-size: 10px; letter-spacing: 1px; text-transform: uppercase; color: var(--muted); font-weight: 700; }
.dh-run:focus-visible, .dh-ghost:focus-visible, .dh-inp:focus-visible, .dh-raw summary:focus-visible { outline: 2px solid var(--teal); outline-offset: 2px; }
@keyframes dh-slide { 0% { transform: translateX(-100%); } 100% { transform: translateX(300%); } }
@keyframes dh-ping { 0% { box-shadow: 0 0 0 0 color-mix(in srgb, var(--amber) 55%, transparent); } 100% { box-shadow: 0 0 0 8px transparent; } }
@media (max-width: 1100px) {
  .dh-ctrl { grid-template-columns: 1fr 110px; }
  .dh-msg { grid-column: 1 / -1; }
  .dh-kpis { grid-template-columns: 1fr 1fr; }
}
@media (max-width: 720px) {
  .dh-body { grid-template-columns: 1fr; }
}
@media (prefers-reduced-motion: reduce) {
  .dh *, .dh *::before, .dh *::after { animation: none !important; transition: none !important; }
}
</style>