<template>
  <div class="ls">
    <!-- 工具条：状态 pill + 读取 / 导出（父组件已有标题） -->
    <div class="ls-toolbar">
      <span class="ls-pills">
        <span class="ls-pill cyan">网卡 {{ adapters.length }}</span>
        <span class="ls-pill blue">IP {{ ips.length }}</span>
        <span class="ls-pill">DNS {{ dnsCount }}</span>
      </span>
      <span class="ls-acts">
        <button type="button" class="ls-btn" :disabled="!data" @click="exportReport">导出</button>
        <button type="button" class="ls-btn primary" :disabled="loading" @click="load">{{ loading ? '读取中…' : '读取 / 刷新状态' }}</button>
      </span>
    </div>

    <!-- 状态条 -->
    <div class="ls-status">
      <span>网卡：{{ adapters.length }}</span>
      <span>IPv4 地址：{{ ips.length }}</span>
      <span v-if="dnsServers.length">DNS：{{ dnsServers.join(', ') }}</span>
      <span v-else>DNS：—</span>
    </div>
    <p v-if="error" class="ls-err" role="alert">{{ error }}</p>

    <div class="ls-body">
      <!-- 左：快捷分组 -->
      <div class="ls-groups">
        <section v-for="g in groups" :key="g.title" class="ls-panel ls-group">
          <div class="ls-sec">{{ g.title }}</div>
          <div class="ls-btns">
            <button v-for="it in g.items" :key="it.label" type="button" class="ls-act" :class="it.tone" :disabled="busy" @click="run(it)">{{ it.label }}</button>
          </div>
        </section>
      </div>

      <!-- 右：操作结果日志 + 活动网卡 -->
      <div class="ls-right">
        <section class="ls-panel ls-log-panel">
          <div class="ls-sec-row">
            <div class="ls-sec">操作结果</div>
            <button type="button" class="ls-link" @click="logs = []">清空</button>
          </div>
          <div class="ls-log" aria-live="polite">
            <div v-for="(l, i) in logs" :key="i" class="ls-line" :class="{ err: l.err }">{{ l.text }}</div>
            <div v-if="!logs.length" class="ls-empty">操作记录将显示在这里</div>
          </div>
        </section>

        <section v-if="nics.length" class="ls-panel">
          <div class="ls-sec">活动网卡</div>
          <div class="ls-nics">
            <div v-for="n in nics" :key="n.name" class="ls-nic" :class="{ down: n.status !== 'Up' }">
              <b>{{ n.name }}</b>
              <span class="mono">{{ n.ip || '—' }}</span>
              <em>{{ n.status }} · {{ n.speed || '—' }}</em>
              <small class="mono">{{ n.mac }}</small>
              <small v-if="n.dns" class="dns">DNS {{ n.dns }}</small>
            </div>
          </div>
        </section>
      </div>
    </div>

    <p class="ls-note">RDP 端口修改、Winsock / TCP-IP 重置属高风险系统写操作，本工具不提供，需要时请用系统命令自行确认执行。</p>

    <!-- 明细表：IP / DNS -->    <template v-if="data">
      <div class="ls-grid">
        <section class="ls-panel">
          <div class="ls-sec">IPv4 地址</div>
          <div class="ls-table-wrap">
            <table class="ls-tbl">
              <thead><tr><th>接口</th><th>地址</th><th>前缀</th></tr></thead>
              <tbody>
                <tr v-for="(r, i) in ips" :key="i"><td>{{ r.InterfaceAlias }}</td><td class="mono">{{ r.IPAddress }}</td><td class="mono">/{{ r.PrefixLength }}</td></tr>
                <tr v-if="!ips.length"><td colspan="3" class="ls-empty-cell">暂无 IPv4 地址</td></tr>
              </tbody>
            </table>
          </div>
        </section>
        <section class="ls-panel">
          <div class="ls-sec">DNS 服务器</div>
          <div class="ls-table-wrap">
            <table class="ls-tbl">
              <thead><tr><th>接口</th><th>服务器</th></tr></thead>
              <tbody>
                <tr v-for="(r, i) in dns" :key="i"><td>{{ r.InterfaceAlias }}</td><td class="mono">{{ (r.ServerAddresses || []).join(', ') || '—' }}</td></tr>
                <tr v-if="!dns.length"><td colspan="2" class="ls-empty-cell">暂无 DNS 配置</td></tr>
              </tbody>
            </table>
          </div>
        </section>
      </div>
    </template>
    <div v-else-if="!loading" class="ls-hero">
      <p class="t">点击「读取 / 刷新状态」查看本机网卡 / IP / DNS 配置</p>
      <p class="s">快捷打开系统管理台 · 刷新 DNS / DHCP 续租 / 关闭代理等维护动作</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { NetopsLocalSettings, NetopsNetAction, NetopsOpenSystemTool } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'

type GroupItem = { kind: 'tool' | 'action'; key: string; label: string; tone: string }
const groups: { title: string; items: GroupItem[] }[] = [
  {
    title: '控制台',
    items: [
      { kind: 'tool', key: 'cmd', label: '命令提示符', tone: 'blue' },
      { kind: 'tool', key: 'ps', label: 'PowerShell', tone: 'orange' },
      { kind: 'tool', key: 'cmd_admin', label: '管理员 CMD', tone: 'rose' },
      { kind: 'tool', key: 'ps_admin', label: '管理员 PowerShell', tone: 'rose' },
      { kind: 'tool', key: 'taskmgr', label: '任务管理器', tone: 'teal' },
      { kind: 'tool', key: 'calc', label: '计算器', tone: 'teal' },
    ],
  },
  {
    title: '网络配置',
    items: [
      { kind: 'tool', key: 'ncpa', label: '系统网卡面板', tone: 'blue' },
      { kind: 'action', key: 'flush_dns', label: '刷新 DNS 缓存', tone: 'teal' },
      { kind: 'action', key: 'dhcp_renew', label: 'DHCP 续租', tone: 'blue' },
      { kind: 'action', key: 'clear_proxy', label: '清除系统代理', tone: 'orange' },
    ],
  },
  {
    title: '系统管理',
    items: [
      { kind: 'tool', key: 'devmgmt', label: '设备管理器', tone: 'teal' },
      { kind: 'tool', key: 'services', label: '服务管理', tone: 'green' },
      { kind: 'tool', key: 'firewall', label: '高级安全防火墙', tone: 'orange' },
      { kind: 'tool', key: 'firewallcpl', label: '防火墙控制面板', tone: 'orange' },
      { kind: 'tool', key: 'eventvwr', label: '事件查看器', tone: 'blue' },
      { kind: 'tool', key: 'compmgmt', label: '计算机管理', tone: 'blue' },
      { kind: 'tool', key: 'resmon', label: '资源监视器', tone: 'teal' },
      { kind: 'tool', key: 'perfmon', label: '性能监视器', tone: 'teal' },
      { kind: 'tool', key: 'diskmgmt', label: '磁盘管理', tone: 'green' },
      { kind: 'tool', key: 'control', label: '控制面板', tone: 'blue' },
    ],
  },
]
// 维护动作确认（与原始组件一致：DHCP 续租可能短暂断网）
const CONFIRMS: Record<string, string> = {
  dhcp_renew: '会释放并重新获取所有网卡的 IP，可能短暂断网；远程连接可能中断。确定继续？',
}

const data = ref<any>(null)
const loading = ref(false)
const busy = ref(false)
const error = ref('')
const logs = ref<{ text: string; err?: boolean }[]>([])

const parse = (s: string) => { try { const v = JSON.parse(s); return Array.isArray(v) ? v : v ? [v] : [] } catch { return [] } }
const adapters = computed(() => parse(data.value?.adapters || ''))
const ips = computed(() => parse(data.value?.ip || ''))
const dns = computed(() => parse(data.value?.dns || ''))
const dnsServers = computed(() => [...new Set(dns.value.flatMap((r: any) => r.ServerAddresses || []))])
const dnsCount = computed(() => dnsServers.value.length)
const nics = computed(() => adapters.value.map((a: any) => {
  const ip = ips.value.find((r: any) => r.InterfaceAlias === a.Name)
  const d = dns.value.find((r: any) => r.InterfaceAlias === a.Name)
  return {
    name: a.Name,
    ip: ip ? `${ip.IPAddress}/${ip.PrefixLength}` : '',
    status: a.Status || '—',
    speed: a.LinkSpeed,
    mac: a.MacAddress || '—',
    dns: (d?.ServerAddresses || []).join(', '),
  }
}))

function log(text: string, err = false) {
  const t = new Date().toTimeString().slice(0, 8)
  logs.value = [{ text: `[${t}] ${text}`, err }, ...logs.value].slice(0, 200)
}
async function load() {
  loading.value = true
  error.value = ''
  try {
    data.value = await NetopsLocalSettings()
    log(`已读取本机配置：网卡 ${adapters.value.length} · IPv4 ${ips.value.length} · DNS ${dnsCount.value}`)
  } catch (e: any) {
    error.value = e?.message || String(e)
    log(`读取快照失败: ${error.value}`, true)
  }
  loading.value = false
}
async function run(it: GroupItem) {
  if (busy.value) return
  const confirmText = CONFIRMS[it.key]
  if (confirmText && !window.confirm(confirmText)) return
  busy.value = true
  error.value = ''
  try {
    if (it.kind === 'tool') {
      await NetopsOpenSystemTool(it.key)
      log(`已打开 ${it.label}`)
    } else {
      const r = await NetopsNetAction(it.key)
      if (r.error) {
        error.value = r.error
        log(`失败: ${r.error}`, true)
      } else {
        log(r.result || `${it.label} 已执行`)
        if (it.key === 'clear_proxy') await load()
      }
    }
  } catch (e: any) {
    error.value = e?.message || String(e)
    log(`失败: ${error.value}`, true)
  }
  busy.value = false
}
function exportReport() {
  downloadText(`本机设置-${stamp()}.txt`, JSON.stringify(data.value, null, 2))
}
onMounted(() => {
  log('本机设置就绪：快捷打开系统工具，或执行 DNS / DHCP / 代理维护动作。')
  load()
})
</script>

<style scoped>
/* 深色海军蓝 + 青绿/橙；浅色主题经 :root[data-theme='light'] 覆盖同一组变量 */
.ls {
  --ls-bg0: #0d1b31;
  --ls-bg1: #0a1424;
  --ls-panel: #10203a;
  --ls-panel2: #16294a;
  --ls-inset: #0b1830;
  --ls-line: rgba(126, 166, 222, .16);
  --ls-line2: rgba(126, 166, 222, .32);
  --ls-text: #e9f1fc;
  --ls-muted: #92a9ca;
  --ls-cyan: #2dd4bf;
  --ls-cyan2: #22d3ee;
  --ls-orange: #fb923c;
  --ls-blue: #38bdf8;
  --ls-rose: #fb7185;
  --ls-amber: #fbbf24;
  --ls-green: #34d399;
  --ls-on-accent: #05131f;
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--ls-line);
  border-radius: 12px;
  background: linear-gradient(180deg, var(--ls-bg0), var(--ls-bg1));
  color: var(--ls-text);
  font-size: 12px;
  min-width: 0;
}
:root[data-theme='light'] .ls {
  --ls-bg0: #f5f8fd;
  --ls-bg1: #edf2fa;
  --ls-panel: #ffffff;
  --ls-panel2: #f0f4fb;
  --ls-inset: #f6f9fd;
  --ls-line: rgba(28, 60, 110, .14);
  --ls-line2: rgba(28, 60, 110, .3);
  --ls-text: #17253d;
  --ls-muted: #52658a;
  --ls-cyan: #0d9488;
  --ls-cyan2: #0891b2;
  --ls-orange: #ea580c;
  --ls-blue: #0284c7;
  --ls-rose: #e11d48;
  --ls-amber: #b45309;
  --ls-green: #047857;
  --ls-on-accent: #ffffff;
}
.ls :is(button, input):focus-visible { outline: 2px solid var(--ls-cyan2); outline-offset: 2px; }
.mono { font-family: var(--font-mono, 'JetBrains Mono Variable', monospace); }

/* 工具条 */
.ls-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-wrap: wrap; }
.ls-pills { display: flex; gap: 6px; flex-wrap: wrap; }
.ls-pill { font-size: 11px; padding: 2px 9px; border-radius: 999px; background: var(--ls-panel2); color: var(--ls-muted); border: 1px solid var(--ls-line); font-family: var(--font-mono, monospace); }
.ls-pill.cyan { color: var(--ls-cyan); border-color: color-mix(in srgb, var(--ls-cyan) 40%, transparent); }
.ls-pill.blue { color: var(--ls-blue); border-color: color-mix(in srgb, var(--ls-blue) 40%, transparent); }
.ls-acts { display: flex; gap: 8px; }
.ls-btn { height: 28px; padding: 0 14px; border: 1px solid var(--ls-line2); border-radius: 7px; background: transparent; color: var(--ls-text); font-size: 12px; cursor: pointer; white-space: nowrap; transition: background-color .15s, border-color .15s, box-shadow .15s; }
.ls-btn:hover:not(:disabled) { background: var(--ls-panel2); }
.ls-btn:disabled { opacity: .45; cursor: not-allowed; }
.ls-btn.primary { background: linear-gradient(135deg, var(--ls-cyan2), var(--ls-cyan)); border-color: transparent; color: var(--ls-on-accent); font-weight: 700; }
.ls-btn.primary:hover:not(:disabled) { box-shadow: 0 0 14px color-mix(in srgb, var(--ls-cyan2) 45%, transparent); }

/* 状态条 / 错误 */
.ls-status { display: flex; gap: 14px; flex-wrap: wrap; padding: 7px 12px; border-radius: 8px; border: 1px solid var(--ls-line); background: var(--ls-panel); font-size: 11px; color: var(--ls-muted); }
.ls-err { margin: 0; padding: 7px 10px; border-radius: 8px; font-size: 12px; color: var(--ls-rose); background: color-mix(in srgb, var(--ls-rose) 10%, transparent); border: 1px solid color-mix(in srgb, var(--ls-rose) 35%, transparent); }

/* 主体 */
.ls-body { display: grid; grid-template-columns: 1.1fr 1fr; gap: 8px; align-items: start; }
.ls-groups { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
.ls-right { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
.ls-panel { display: flex; flex-direction: column; min-width: 0; border: 1px solid var(--ls-line); background: var(--ls-panel); border-radius: 10px; padding: 10px 12px; }
.ls-sec { font-size: 10px; font-weight: 600; letter-spacing: 1px; text-transform: uppercase; color: var(--ls-muted); margin-bottom: 8px; }
.ls-sec-row { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.ls-sec-row .ls-sec { margin-bottom: 0; }
.ls-link { border: none; background: transparent; color: var(--ls-cyan2); font-size: 11px; cursor: pointer; padding: 2px 4px; }
.ls-link:hover { text-decoration: underline; }

/* 分组按钮 */
.ls-btns { display: flex; flex-wrap: wrap; gap: 6px; }
.ls-act { height: 28px; padding: 0 12px; border-radius: 7px; border: 1px solid var(--ls-line2); background: var(--ls-panel2); color: var(--ls-text); font-size: 12px; cursor: pointer; transition: background-color .15s, border-color .15s, color .15s; }
.ls-act:hover:not(:disabled) { border-color: currentColor; }
.ls-act:disabled { opacity: .45; cursor: not-allowed; }
.ls-act.blue { color: var(--ls-blue); }
.ls-act.teal { color: var(--ls-cyan); }
.ls-act.orange { color: var(--ls-orange); }
.ls-act.green { color: var(--ls-green); }
.ls-act.rose { color: var(--ls-rose); }
.ls-act.blue:hover:not(:disabled) { background: color-mix(in srgb, var(--ls-blue) 12%, transparent); }
.ls-act.teal:hover:not(:disabled) { background: color-mix(in srgb, var(--ls-cyan) 12%, transparent); }
.ls-act.orange:hover:not(:disabled) { background: color-mix(in srgb, var(--ls-orange) 12%, transparent); }
.ls-act.green:hover:not(:disabled) { background: color-mix(in srgb, var(--ls-green) 12%, transparent); }
.ls-act.rose:hover:not(:disabled) { background: color-mix(in srgb, var(--ls-rose) 12%, transparent); }

/* 日志 */
.ls-log { max-height: 220px; overflow-y: auto; display: flex; flex-direction: column; gap: 3px; padding: 8px 10px; border-radius: 8px; border: 1px solid var(--ls-line); background: var(--ls-inset); font-family: var(--font-mono, monospace); font-size: 11px; line-height: 1.5; }
.ls-line { color: var(--ls-text); word-break: break-all; }
.ls-line.err { color: var(--ls-rose); }
.ls-empty { color: var(--ls-muted); font-size: 12px; text-align: center; padding: 12px; }

/* 网卡卡片 */
.ls-nics { display: grid; grid-template-columns: repeat(auto-fill, minmax(160px, 1fr)); gap: 6px; }
.ls-nic { display: flex; flex-direction: column; gap: 2px; padding: 8px 10px; border-radius: 8px; border: 1px solid var(--ls-line); border-left: 3px solid var(--ls-cyan); background: var(--ls-panel2); min-width: 0; }
.ls-nic.down { border-left-color: var(--ls-muted); opacity: .75; }
.ls-nic b { font-size: 12px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ls-nic span { font-size: 12px; color: var(--ls-cyan2); }
.ls-nic em { font-style: normal; font-size: 10px; color: var(--ls-muted); }
.ls-nic small { font-size: 10px; color: var(--ls-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ls-nic small.dns { color: var(--ls-blue); }

/* 明细表 */
.ls-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
.ls-table-wrap { max-height: 260px; overflow: auto; border: 1px solid var(--ls-line); border-radius: 8px; background: var(--ls-inset); }
.ls-tbl { border-collapse: collapse; width: 100%; font-size: 12px; }
.ls-tbl th, .ls-tbl td { padding: 5px 10px; border-bottom: 1px solid var(--ls-line); text-align: left; }
.ls-tbl th { position: sticky; top: 0; background: var(--ls-panel2); color: var(--ls-muted); font-size: 10px; letter-spacing: .5px; font-weight: 600; z-index: 1; }
.ls-empty-cell { color: var(--ls-muted); text-align: center; padding: 14px; }

/* 空态 */
.ls-hero { display: flex; flex-direction: column; align-items: center; gap: 6px; padding: 36px 16px; text-align: center; border: 1px dashed var(--ls-line2); border-radius: 10px; }
.ls-hero p { margin: 0; }
.ls-hero .t { font-size: 13px; font-weight: 600; color: var(--ls-text); }
.ls-hero .s { font-size: 11px; color: var(--ls-muted); }

/* 响应式 */
@media (max-width: 1100px) {
  .ls-body { grid-template-columns: 1fr; }
}
@media (max-width: 700px) {
  .ls-grid { grid-template-columns: 1fr; }
  .ls-toolbar { flex-direction: column; align-items: stretch; }
  .ls-acts { justify-content: flex-end; }
  .ls-log { max-height: 180px; }
}
@media (prefers-reduced-motion: reduce) {
  .ls-btn, .ls-act { transition: none; }
}
.ls-note { margin: 0; font-size: 11px; color: var(--ls-muted, #8b9bb4); line-height: 1.5; }
</style>