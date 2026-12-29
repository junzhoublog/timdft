<template>
  <div class="lp">
    <!-- 标题行右侧：环境徽标 + 操作（与参考程序 toolbar 同位） -->
    <Teleport to=".netops-head-acts">
      <span class="lp-pill" :class="npcapPill.tone">{{ npcapPill.text }}</span>
      <span class="lp-pill" :class="adminPill.tone">{{ adminPill.text }}</span>
      <span class="lp-pill cyan">{{ d?.neighbors.length || 0 }} 邻居</span>
      <span v-if="d?.wireless" class="lp-pill warn">无线网卡</span>
      <button v-if="showElevate" type="button" class="lp-ghost" title="以管理员身份重启 TIMDFT（UAC）" @click="elevate">提权重启</button>
      <button type="button" class="lp-ghost" :disabled="loading" @click="refresh">刷新</button>
      <button type="button" class="lp-ghost" :disabled="!result" @click="exportReport">导出</button>
      <button type="button" class="lp-run" :disabled="loading" @click="run">{{ loading ? '正在监听…' : '开始扫描' }}</button>
    </Teleport>

    <!-- 参数卡 -->
    <div class="lp-panel lp-ctrl">
      <label class="lp-field">监听网卡
        <select v-model="iface" class="lp-inp" :disabled="loading">
          <option value="">自动（默认网卡）</option>
          <option v-for="n in ifaces" :key="n.name" :value="n.name">{{ n.label }}</option>
        </select>
      </label>
      <label class="lp-field sm">时长(秒)
        <input v-model.number="wait" type="number" min="1" max="60" class="lp-inp" :disabled="loading" />
      </label>
      <div class="lp-msg">
        <p v-if="error" class="lp-err">{{ error }}</p>
        <p v-else-if="loading" class="lp-ok">正在监听 LLDP/CDP（交换机需开启通告）</p>
        <p v-else-if="!ifaces.length" class="lp-hint">未发现可监听网卡，将以默认网卡监听；需 Npcap 抓包驱动。</p>
        <p v-else class="lp-hint">交换机需开启 LLDP / CDP 通告（通常每 30s 一次）。被动监听，不发送任何报文；需 Npcap 抓包驱动。</p>
      </div>
    </div>

    <!-- 加载态 -->
    <div v-if="loading && !d" class="lp-loading"><i></i>正在被动监听，交换机发出 LLDP/CDP 后会自动显示…</div>

    <div v-if="elevated" class="lp-verdict warn">已请求以管理员身份重启。UAC 通过后请关闭当前实例，使用新启动的管理员实例。</div>
    <div v-if="d" class="lp-verdict" :class="d.located ? 'good' : d.npcapMissing ? 'bad' : 'warn'">{{ d.verdict }}</div>
    <div v-if="d?.wireless" class="lp-verdict warn">当前默认网卡为无线（Wi-Fi）：AP 通常不透传 LLDP/CDP，建议有线接入或在交换机上按本机 MAC 查 MAC 表。</div>

    <div class="lp-stage">
      <!-- 接入拓扑（扫描前即展示待机态） -->
      <section class="lp-panel lp-topo" :class="{ found: d?.located, live: loading }">
        <div class="lp-topo-head">
          <span class="lp-sec">接入拓扑</span>
          <span v-if="loading" class="lp-listen"><i></i>监听中</span>
          <span v-else-if="d?.located" class="lp-listen on">已定位</span>
          <span v-else class="lp-listen idle">待机</span>
        </div>
        <div class="lp-topo-grid">
          <div class="lp-node pc">
            <span class="lp-ico">
              <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="12" rx="2" /><path d="M8 20h8M12 16v4" /></svg>
            </span>
            <b>本机</b>
            <em>{{ cur.name }}{{ cur.ip ? ` (${cur.ip})` : '' }}</em>
          </div>
          <div class="lp-link" :class="{ ok: d?.located, pulse: loading && !d?.located }">
            <span class="lp-wire"></span>
            <button type="button" class="lp-chip" :class="{ ghost: !d?.located }" :disabled="!d?.located" :title="portLabel(active)" @click="copyPort">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 7V3h6v4M7 7h10v6a5 5 0 0 1-10 0zM12 18v3" /></svg>
              {{ d?.located ? abbrev(portLabel(active)) : loading ? '等待通告…' : '未发现端口' }}
            </button>
            <span class="lp-wire"></span>
          </div>
          <div class="lp-node sw" :class="d?.located ? vendor.tone : 'idle'">
            <span class="lp-ico">
              <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="8" width="18" height="8" rx="2" /><path d="M7 12h.01M11 12h.01M15 12h.01M19 12h.01" /></svg>
            </span>
            <b>{{ active?.sysname || '交换机' }}</b>
            <em>{{ d?.located ? `${vendor.name} · ${active?.proto || 'LLDP'}` : '等待邻居' }}</em>
          </div>
        </div>
        <div class="lp-hero" :class="{ ghost: !d?.located }">
          <div class="lp-hero-k">接入端口</div>
          <div class="lp-hero-v mono" :title="portLabel(active)">{{ d?.located ? portLabel(active) : '—' }}</div>
          <div class="lp-hero-meta">
            <span v-if="d?.located">{{ active?.proto }}</span>
            <span v-if="d?.located && active?.mgmt">管理 {{ active.mgmt }}</span>
            <button v-if="d?.located" type="button" class="lp-copy" @click="copyPort">{{ copied ? '已复制' : '复制端口' }}</button>
          </div>
        </div>
      </section>

      <!-- 邻居列表 + 详情（扫描前即展示空态） -->
      <div class="lp-lower" :class="{ multi: (d?.neighbors.length || 0) > 1 }">
        <aside v-if="(d?.neighbors.length || 0) > 1" class="lp-panel lp-list">
          <div class="lp-sec">已探测 {{ d?.neighbors.length }} 台</div>
          <button v-for="(n, i) in d?.neighbors || []" :key="i" type="button" class="lp-nitem" :class="{ on: i === sel }" @click="sel = i">
            <b>{{ n.sysname || '交换机' }}</b>
            <span>{{ abbrev(portLabel(n)) }}</span>
          </button>
        </aside>
        <section class="lp-panel lp-facts">
          <div class="lp-sec">邻居详情</div>
          <div v-if="active" class="lp-kvgrid">
            <div v-for="f in facts" :key="f.k" class="lp-kv" :class="{ wide: f.wide }">
              <b>{{ f.k }}</b><span>{{ f.v || '—' }}</span>
            </div>
          </div>
          <div v-else class="lp-empty tall">{{ loading ? '正在被动监听，交换机发出 LLDP/CDP 后会自动显示。' : '点击开始扫描，定位本机接入端口。' }}</div>
        </section>
      </div>
    </div>

    <!-- 交换机侧核对命令 -->
    <section v-if="d?.commands.length" class="lp-panel">
      <div class="lp-sec">方式B · 交换机侧核对命令</div>
      <pre class="lp-log">{{ d.commands.join('\n') }}</pre>
    </section>

    <!-- 原始输出 -->
    <details class="lp-raw">
      <summary>原始输出</summary>
      <pre class="lp-log">{{ result?.raw || '等待…' }}</pre>
    </details>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { NetopsPSRun, NetopsPSStart, NetopsPSStatus, NetopsPSStop, NetopsLocalSettings, ElevateSelf } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { parsePort } from './parse'
import { downloadText, stamp } from './export'

const iface = ref('')
const wait = ref(60)
const loading = ref(false)
const error = ref('')
const result = ref<any>(null)
const sel = ref(0)
const copied = ref(false)
const ifaces = ref<{ name: string; label: string; ip: string }[]>([])
const env = ref<any>(null)
const d = computed(() => (result.value && !result.value.error ? parsePort(result.value) : null))
const active = computed(() => d.value?.neighbors[sel.value] || d.value?.neighbors[0] || null)

// 扫描前拓扑展示所选网卡；扫描后以采集结果为准
const cur = computed(() => {
  if (d.value) return { name: d.value.iface || '默认网卡', ip: d.value.localIp || '' }
  const n = ifaces.value.find(x => x.name === iface.value) || ifaces.value[0]
  return n ? { name: n.name, ip: n.ip } : { name: '默认网卡', ip: '' }
})

const npcapPill = computed(() => {
  const ready = env.value?.kv?.ready
  if (ready === 'True') return { text: '抓包驱动就绪', tone: 'ok' }
  if (ready === 'False') return { text: '未安装抓包驱动', tone: 'bad' }
  return { text: '抓包驱动检测中', tone: '' }
})
const adminPill = computed(() => {
  const admin = env.value?.kv?.admin
  if (admin === 'True') return { text: '管理员', tone: 'ok' }
  if (admin === 'False') return { text: '需提权', tone: 'warn' }
  return { text: '权限未知', tone: '' }
})
// 参考界面「提权重启」：非管理员时复用 F27 的 ElevateSelf（UAC 重启）
const showElevate = computed(() => env.value?.kv?.admin === 'False')
const elevated = ref(false)
async function elevate() {
  try {
    await ElevateSelf()
    elevated.value = true
  } catch (e: any) {
    error.value = e?.message || String(e)
  }
}

const vendor = computed(() => {
  const t = `${active.value?.sysname || ''} ${active.value?.sysdesc || ''}`.toLowerCase()
  if (t.includes('h3c') || t.includes('comware')) return { name: 'H3C', tone: 'h3c' }
  if (t.includes('huawei') || t.includes('vrp')) return { name: '华为', tone: 'hw' }
  if (t.includes('cisco') || t.includes('ios')) return { name: 'Cisco', tone: 'cisco' }
  if (t.includes('ruijie') || t.includes('锐捷')) return { name: '锐捷', tone: 'rj' }
  if (t.includes('tplink') || t.includes('tp-link')) return { name: 'TP-LINK', tone: 'tp' }
  return { name: active.value?.proto === 'CDP' ? 'Cisco' : '交换机', tone: 'def' }
})

const facts = computed(() => {
  const n = active.value
  if (!n) return []
  return [
    { k: '协议', v: n.proto }, { k: '管理 IP', v: n.mgmt },
    { k: 'Chassis MAC', v: n.chassis }, { k: 'Port ID', v: n.port },
    { k: '端口描述', v: n.portdesc }, { k: '系统描述', v: n.sysdesc, wide: true },
  ]
})

function portLabel(n: any) {
  if (!n) return '—'
  return n.portdesc && n.portdesc !== '-' ? n.portdesc : (n.port || '—')
}
function abbrev(s: string) {
  return (s || '—').replace(/Ten-GigabitEthernet/gi, 'XGE').replace(/XGigabitEthernet/gi, 'XGE')
    .replace(/GigabitEthernet/gi, 'GE').replace(/Ethernet/gi, 'Eth')
}

const parseJson = (s: string) => { try { const v = JSON.parse(s); return Array.isArray(v) ? v : v ? [v] : [] } catch { return [] } }

// 刷新：网卡下拉（只读快照）+ 抓包驱动/管理员环境徽标
async function refresh() {
  try {
    const s = await NetopsLocalSettings()
    const ad = parseJson(s.adapters)
    const ip = parseJson(s.ip)
    const up = ad.filter((a: any) => a.Status === 'Up')
    const src = up.length ? up : ad
    ifaces.value = src.map((a: any) => {
      const r = ip.find((x: any) => x.InterfaceAlias === a.Name)
      return { name: a.Name, ip: r?.IPAddress || '', label: r ? `${a.Name} (${r.IPAddress})` : a.Name }
    })
    if (!iface.value && ifaces.value.length) iface.value = ifaces.value[0].name
  } catch { /* 网卡列表不可用时保留手动输入能力之外的自动模式 */ }
  try { env.value = await NetopsPSRun('check', '', '') } catch { /* 环境检测失败不阻塞扫描 */ }
}

// 异步监听作业：对应参考 start_lldp_scan(device, durationSecs)，轮询而非阻塞等待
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
  sel.value = 0
  elevated.value = false
  try {
    const name = iface.value.trim().replace(/"/g, '')
    const seconds = Math.max(1, Math.min(60, wait.value || 60))
    const extra = `-Wait ${seconds}` + (name ? ` -Iface "${name}"` : '')
    jobId.value = await NetopsPSStart('port', '', extra)
    pollTimer = setInterval(poll, 1000)
    await poll()
  } catch (e: any) {
    error.value = e?.message || String(e)
    loading.value = false
  }
}

async function copyPort() {
  const p = active.value?.port || d.value?.neighbors?.[0]?.port || ''
  try {
    await navigator.clipboard.writeText(p)
    copied.value = true
    setTimeout(() => { copied.value = false }, 1600)
  } catch { /* clipboard may be unavailable */ }
}

function exportReport() {
  if (!d.value) return
  const rows = d.value.neighbors.map(n => `${n.proto}\t${n.sysname}\t${n.port}\t${n.chassis}\t${n.mgmt}\t${n.portdesc}`).join('\n')
  downloadText(`终端端口-${stamp()}.txt`, `${d.value.verdict}\n本机：${d.value.iface} ${d.value.localIp} ${d.value.mac}\n\n协议\t交换机\t端口\t机箱ID\t管理IP\t端口描述\n${rows}\n\n${result.value?.raw || ''}`)
}

onMounted(refresh)
onUnmounted(() => {
  if (pollTimer) clearInterval(pollTimer)
  if (jobId.value) NetopsPSStop(jobId.value).catch(() => {})
})
</script>

<style scoped>
.lp {
  --panel: #111827; --panel2: #162033; --line: rgba(94, 234, 212, .14); --line-soft: rgba(148, 163, 184, .12);
  --text: #e8eef9; --muted: #8b9bb4; --teal: #2dd4bf; --teal-dim: rgba(45, 212, 191, .15);
  --blue: #38bdf8; --amber: #fbbf24; --orange: #fb923c; --rose: #fb7185; --green: #34d399;
  --shadow: 0 12px 40px rgba(0, 0, 0, .45); --glow: 0 0 28px rgba(45, 212, 191, .22);
  --mono: 'JetBrains Mono Variable', 'Cascadia Mono', Consolas, monospace;
  display: flex; flex-direction: column; gap: 10px; color: var(--text); font-size: 13px;
}
:root[data-theme='light'] .lp {
  --panel: #ffffff; --panel2: #f8fafc; --line: rgba(15, 23, 42, .1); --line-soft: rgba(15, 23, 42, .06);
  --text: #0f172a; --muted: #64748b; --teal: #0d9488; --teal-dim: rgba(13, 148, 136, .12);
  --blue: #0284c7; --amber: #d97706; --orange: #ea580c; --rose: #e11d48; --green: #059669;
  --shadow: 0 8px 24px rgba(15, 23, 42, .08); --glow: 0 0 20px rgba(13, 148, 136, .15);
}
.mono { font-family: var(--mono); }
.lp-pill { font-size: 11px; padding: 2px 9px; border-radius: 99px; border: 1px solid var(--line-soft); background: var(--panel); color: var(--muted); }
.lp-pill.ok { color: var(--green); font-weight: 700; border-color: color-mix(in srgb, var(--green) 40%, transparent); }
.lp-pill.warn { color: var(--amber); font-weight: 700; border-color: color-mix(in srgb, var(--amber) 40%, transparent); }
.lp-pill.bad { color: var(--rose); font-weight: 700; border-color: color-mix(in srgb, var(--rose) 40%, transparent); }
.lp-pill.cyan { color: var(--teal); }
.lp-run, .lp-ghost, .lp-copy { font-family: inherit; cursor: pointer; border-radius: 9px; transition: background .15s, border-color .15s, box-shadow .15s, transform .15s; }
.lp-run { border: 0; padding: 8px 16px; font-size: 13px; font-weight: 700; color: #041016; background: linear-gradient(135deg, #2dd4bf, #38bdf8); box-shadow: 0 8px 24px rgba(45, 212, 191, .28); }
.lp-run:hover:not(:disabled) { transform: translateY(-1px); filter: brightness(1.05); }
.lp-run:disabled { opacity: .55; cursor: not-allowed; }
.lp-ghost { border: 1px solid var(--line); padding: 7px 14px; font-size: 13px; color: var(--text); background: color-mix(in srgb, var(--text) 3%, transparent); }
.lp-ghost:hover:not(:disabled) { background: var(--teal-dim); border-color: color-mix(in srgb, var(--teal) 45%, transparent); }
.lp-ghost:disabled { opacity: .45; cursor: not-allowed; }
.lp-panel { background: linear-gradient(180deg, var(--teal-dim), transparent 42%), var(--panel); border: 1px solid var(--line-soft); border-radius: 12px; padding: 12px 14px; box-shadow: var(--shadow); }
.lp-ctrl { display: grid; grid-template-columns: minmax(220px, 1.4fr) 110px 1fr; gap: 10px; align-items: end; }
.lp-field { display: flex; flex-direction: column; gap: 4px; font-size: 11px; color: var(--muted); }
.lp-inp { height: 32px; border: 1px solid var(--line); border-radius: 8px; background: var(--panel2); color: var(--text); padding: 0 9px; font-size: 12px; font-family: inherit; min-width: 0; }
.lp-inp:focus { outline: none; border-color: color-mix(in srgb, var(--teal) 60%, transparent); }
select.lp-inp { appearance: auto; }
.lp-msg { min-width: 0; padding-bottom: 3px; }
.lp-hint, .lp-ok, .lp-err { margin: 0; font-size: 12px; line-height: 1.5; }
.lp-hint { color: var(--muted); }
.lp-ok { color: var(--green); }
.lp-err { color: var(--rose); }
.lp-sec { font-size: 10px; letter-spacing: 1px; text-transform: uppercase; color: var(--muted); font-weight: 700; }
.lp-verdict { padding: 9px 13px; border-radius: 9px; font-size: 12px; font-weight: 600; border: 1px solid currentColor; }
.lp-verdict.good { color: var(--green); background: color-mix(in srgb, var(--green) 8%, transparent); }
.lp-verdict.bad { color: var(--rose); background: color-mix(in srgb, var(--rose) 8%, transparent); }
.lp-verdict.warn { color: var(--amber); background: color-mix(in srgb, var(--amber) 8%, transparent); }
.lp-loading { display: flex; align-items: center; gap: 8px; font-size: 12px; color: var(--muted); padding: 6px 2px; }
.lp-loading i, .lp-listen i { width: 7px; height: 7px; border-radius: 50%; background: var(--amber); animation: lp-ping 1.4s ease-out infinite; }
.lp-stage { display: flex; flex-direction: column; gap: 10px; }
.lp-topo { display: flex; flex-direction: column; gap: 12px; min-height: 240px; }
.lp-topo.found { box-shadow: var(--glow); }
.lp-topo-head { display: flex; align-items: center; gap: 8px; }
.lp-listen { margin-left: auto; font-size: 11px; color: var(--muted); display: flex; align-items: center; gap: 6px; }
.lp-listen.on { color: var(--green); font-weight: 700; }
.lp-topo-grid { display: grid; grid-template-columns: minmax(140px, 1fr) minmax(160px, 1.3fr) minmax(140px, 1fr); gap: 8px; align-items: center; flex: 1; min-height: 110px; }
.lp-node { display: flex; flex-direction: column; align-items: center; text-align: center; gap: 4px; padding: 14px 10px; border-radius: 12px; border: 1px solid var(--line-soft); background: var(--panel2); min-width: 0; }
.lp-ico { width: 40px; height: 40px; border-radius: 12px; display: flex; align-items: center; justify-content: center; background: var(--teal-dim); color: var(--teal); }
.lp-node.pc .lp-ico { background: color-mix(in srgb, var(--blue) 14%, transparent); color: var(--blue); }
.lp-node b { font-size: 14px; line-height: 1.2; word-break: break-all; }
.lp-node em { font-style: normal; font-size: 11px; color: var(--muted); max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lp-node.sw.idle { opacity: .55; }
.lp-node.sw.h3c .lp-ico { background: rgba(234, 88, 12, .16); color: var(--orange); }
.lp-node.sw.hw .lp-ico { background: rgba(220, 38, 38, .14); color: var(--rose); }
.lp-node.sw.cisco .lp-ico { background: color-mix(in srgb, var(--blue) 16%, transparent); color: var(--blue); }
.lp-node.sw.rj .lp-ico { background: rgba(124, 58, 237, .16); color: #a78bfa; }
.lp-node.sw.tp .lp-ico { background: color-mix(in srgb, var(--green) 14%, transparent); color: var(--green); }
.lp-link { display: flex; align-items: center; gap: 6px; min-width: 0; }
.lp-wire { flex: 1; height: 3px; border-radius: 99px; background: repeating-linear-gradient(90deg, var(--line) 0 8px, transparent 8px 14px); }
.lp-link.ok .lp-wire { background: linear-gradient(90deg, var(--blue), var(--teal)); }
.lp-link.pulse .lp-wire { background: linear-gradient(90deg, transparent, var(--teal), transparent); background-size: 200% 100%; animation: lp-flow 1.2s linear infinite; }
.lp-chip { display: flex; align-items: center; gap: 4px; max-width: 100%; padding: 6px 10px; border-radius: 99px; border: 1px solid color-mix(in srgb, var(--teal) 35%, transparent); background: var(--teal-dim); color: var(--teal); font-size: 11px; font-weight: 700; font-family: var(--mono); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; cursor: pointer; }
.lp-chip.ghost { color: var(--muted); border-color: var(--line); background: var(--panel2); font-weight: 500; cursor: default; }
.lp-hero { display: grid; grid-template-columns: auto 1fr auto; gap: 8px 14px; align-items: baseline; padding: 12px 14px; border-radius: 12px; background: linear-gradient(135deg, color-mix(in srgb, var(--teal) 16%, transparent), color-mix(in srgb, var(--blue) 9%, transparent)); border: 1px solid color-mix(in srgb, var(--teal) 22%, transparent); }
.lp-hero.ghost { opacity: .7; }
.lp-hero-k { font-size: 11px; color: var(--muted); letter-spacing: .6px; }
.lp-hero-v { font-size: 22px; font-weight: 800; letter-spacing: .3px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lp-hero-meta { display: flex; align-items: center; gap: 8px; color: var(--muted); font-size: 12px; }
.lp-copy { border: 1px solid var(--line); background: color-mix(in srgb, var(--text) 3%, transparent); color: var(--text); padding: 4px 9px; font-size: 11px; }
.lp-copy:hover { border-color: var(--teal); color: var(--teal); }
.lp-lower { display: grid; grid-template-columns: 1fr; gap: 10px; }
.lp-lower.multi { grid-template-columns: 200px 1fr; }
.lp-list { display: flex; flex-direction: column; gap: 6px; max-height: 320px; overflow: auto; }
.lp-nitem { text-align: left; border: 1px solid var(--line-soft); border-radius: 8px; background: var(--panel2); color: var(--text); padding: 8px; cursor: pointer; display: flex; flex-direction: column; gap: 2px; font-family: inherit; }
.lp-nitem.on { border-color: var(--teal); box-shadow: inset 2px 0 0 var(--teal); }
.lp-nitem b { font-size: 12px; }
.lp-nitem span { font-size: 11px; color: var(--teal); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lp-facts { display: flex; flex-direction: column; gap: 8px; min-height: 180px; }
.lp-kvgrid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; }
.lp-kv { background: var(--panel2); border: 1px solid var(--line-soft); border-radius: 8px; padding: 8px 10px; display: flex; flex-direction: column; gap: 4px; min-width: 0; }
.lp-kv.wide { grid-column: span 2; }
.lp-kv b { font-size: 11px; color: var(--muted); font-weight: 500; }
.lp-kv span { font-size: 13px; word-break: break-all; line-height: 1.35; }
.lp-empty { padding: 18px; text-align: center; color: var(--muted); font-size: 12px; }
.lp-empty.tall { padding: 56px 18px; }
.lp-log { max-height: 240px; overflow: auto; font-size: 11px; font-family: var(--mono); color: var(--text); opacity: .9; white-space: pre-wrap; word-break: break-all; background: var(--panel2); border-radius: 8px; padding: 10px; margin: 8px 0 0; }
.lp-raw { border: 1px solid var(--line-soft); border-radius: 12px; background: var(--panel); padding: 10px 14px; }
.lp-raw summary { cursor: pointer; font-size: 10px; letter-spacing: 1px; text-transform: uppercase; color: var(--muted); font-weight: 700; }
.lp-run:focus-visible, .lp-ghost:focus-visible, .lp-copy:focus-visible, .lp-chip:focus-visible, .lp-nitem:focus-visible, .lp-inp:focus-visible, .lp-raw summary:focus-visible { outline: 2px solid var(--teal); outline-offset: 2px; }
@keyframes lp-flow { 0% { background-position: 100% 0; } 100% { background-position: -100% 0; } }
@keyframes lp-ping { 0% { box-shadow: 0 0 0 0 color-mix(in srgb, var(--amber) 55%, transparent); } 100% { box-shadow: 0 0 0 8px transparent; } }
@media (max-width: 1100px) {
  .lp-kvgrid { grid-template-columns: 1fr 1fr; }
  .lp-ctrl { grid-template-columns: 1fr 110px; }
  .lp-msg { grid-column: 1 / -1; }
  .lp-hero-v { font-size: 18px; }
}
@media (max-width: 720px) {
  .lp-topo-grid { grid-template-columns: 1fr; }
  .lp-link { transform: rotate(90deg); padding: 6px 0; }
  .lp-lower.multi { grid-template-columns: 1fr; }
  .lp-hero { grid-template-columns: 1fr; }
}
@media (prefers-reduced-motion: reduce) {
  .lp *, .lp *::before, .lp *::after { animation: none !important; transition: none !important; }
}
</style>
