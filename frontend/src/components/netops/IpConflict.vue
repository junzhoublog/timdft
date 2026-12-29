<template>
  <div class="ic">
    <!-- 标题行右侧：状态徽标 + 操作 -->
    <Teleport to=".netops-head-acts">
      <span class="ic-pill" :class="statePill.tone">{{ statePill.text }}</span>
      <button type="button" class="ic-ghost" :disabled="loading" @click="refresh">刷新网卡</button>
      <button type="button" class="ic-ghost" :disabled="!result" @click="exportReport">导出</button>
      <button v-if="loading" type="button" class="ic-run stop" @click="stop">停止</button>
      <button v-else type="button" class="ic-run" @click="run">开始检测</button>
    </Teleport>

    <p v-if="error" class="ic-err">{{ error }}</p>

    <!-- 统计卡 -->
    <div class="ic-stats">
      <article class="ic-stat red" :class="{ clickable: d && d.count > 0 }" @click="d && d.count > 0 && (filter = '冲突')">
        <span class="ic-stat-k">冲突</span>
        <b>{{ d ? d.count : '—' }}</b>
        <small>{{ d ? (d.count ? '需要处理' : '未发现冲突') : loading ? '检测中…' : '等待检测' }}</small>
      </article>
      <article class="ic-stat teal">
        <span class="ic-stat-k">有响应</span>
        <b>{{ d ? aliveCount : '—' }}</b>
        <small>{{ d ? `扫描 ${d.inspected || d.rows.length}/${d.targets || d.rows.length}` : 'SendARP + Ping' }}</small>
      </article>
      <article class="ic-stat gray">
        <span class="ic-stat-k">无响应 / 未测</span>
        <b>{{ d ? d.rows.length - aliveCount : '—' }}</b>
        <small>{{ d ? `共 ${d.targets || d.rows.length} 个 IP` : '等待检测' }}</small>
      </article>
      <article class="ic-stat blue" :class="{ red: d && d.gatewayMacs > 1 }">
        <span class="ic-stat-k">网关 MAC 数</span>
        <b>{{ d ? (d.gatewayMacs || '—') : '—' }}</b>
        <small>{{ d ? (d.gwBad ? '疑似冒充' : '网关唯一') : '—' }}</small>
      </article>
      <article class="ic-stat gray">
        <span class="ic-stat-k">耗时</span>
        <b>{{ elapsed ? elapsed + 's' : '—' }}</b>
        <small>{{ loading ? '检测中…' : 'SendARP + Ping' }}</small>
      </article>
    </div>

    <div v-if="loading" class="ic-prog"><i></i></div>

    <div v-if="d && d.gwVerdict" class="ic-verdict" :class="d.gwBad ? 'bad' : 'neutral'">{{ d.gwVerdict }}</div>

    <div class="ic-body">
      <!-- 配置 + 筛选 -->
      <section class="ic-panel ic-form">
        <div class="ic-sec">检测配置</div>
        <label class="ic-field">网卡
          <select v-model="iface" class="ic-inp" :disabled="loading" @change="applyIface">
            <option value="">自动</option>
            <option v-for="n in ifaces" :key="n.name" :value="n.name">{{ n.label }}</option>
          </select>
        </label>
        <label class="ic-field">IP 范围
          <input v-model="range" class="ic-inp" placeholder="192.168.1.0/24 或 192.168.1.1-254" :disabled="loading" />
        </label>
        <div class="ic-grid2">
          <label class="ic-field">并发
            <input v-model.number="concurrency" type="number" min="1" max="256" class="ic-inp" :disabled="loading" />
          </label>
          <label class="ic-field">超时(ms)
            <input v-model.number="timeout" type="number" min="50" max="10000" class="ic-inp" :disabled="loading" />
          </label>
        </div>
        <p class="ic-hint">同一 IP 出现多个 MAC，或本机 IP 的 ARP MAC 与网卡物理地址不一致时判定为冲突。SendARP + Ping 交叉探测，无需 Npcap。</p>

        <div class="ic-sec">筛选</div>
        <div class="ic-filters">
          <button v-for="f in filters" :key="f" type="button" class="ic-chip" :class="{ on: filter === f, danger: f === '冲突' }" @click="filter = f">
            {{ f }}<template v-if="f === '冲突' && d"> {{ d.count }}</template><template v-else-if="f === '正常' && d"> {{ normalCount }}</template><template v-else-if="f === '仅存活' && d"> {{ aliveCount }}</template>
          </button>
        </div>

        <div class="ic-sec">图例</div>
        <div class="ic-legend">
          <span><i style="background: var(--rose)"></i>冲突</span>
          <span><i style="background: var(--green)"></i>正常</span>
          <span><i style="background: var(--amber)"></i>仅存活</span>
          <span><i style="background: #94a3b8"></i>无响应/未测</span>
        </div>
      </section>

      <!-- 结果 -->
      <section class="ic-panel ic-results">
        <div class="ic-res-head">
          <span class="ic-sec">检测结果</span>
          <span class="ic-res-count mono">{{ shown.length }} 条</span>
        </div>

        <div v-if="d && d.conflicts.length" class="ic-alert">
          <div class="ic-alert-head"><span class="ic-alert-dot"></span>发现 {{ d.conflicts.length }} 个 IP 冲突</div>
          <div class="ic-alert-list">
            <div v-for="r in d.conflicts.slice(0, 5)" :key="r.ip" class="ic-alert-item">
              <b class="mono">{{ r.ip }}</b>
              <div class="ic-macs">
                <span v-for="m in r.macs" :key="m" class="ic-mac mono">{{ m }}</span>
                <span v-if="!r.macs.length" class="ic-mac muted">无 MAC</span>
              </div>
              <span class="ic-alert-detail" :title="r.vendor">{{ r.vendor || '—' }}</span>
            </div>
          </div>
          <p v-if="d.conflicts.length > 5" class="ic-alert-more">还有 {{ d.conflicts.length - 5 }} 个，详见下表</p>
        </div>
        <div v-else-if="d" class="ic-safe">未发现 IP 冲突 · 有响应 {{ aliveCount }} 个</div>

        <div v-if="d && dist.length" class="ic-dist">
          <div class="ic-dist-bar">
            <i v-for="s in dist" :key="s.key" :style="{ width: s.pct + '%', background: s.color }" :title="`${s.label} ${s.count}`"></i>
          </div>
          <div class="ic-legend">
            <span v-for="s in dist" :key="s.key"><i :style="{ background: s.color }"></i>{{ s.label }} {{ s.count }}</span>
          </div>
        </div>

        <div class="ic-tablewrap">
          <table v-if="shown.length" class="ic-tbl">
            <thead><tr><th>IP</th><th>状态</th><th>存活</th><th>MAC</th><th>厂商 / 说明</th></tr></thead>
            <tbody>
              <tr v-for="r in shown" :key="r.ip" :class="{ conflict: r.macs.length > 1 || /冲突/.test(r.state) }">
                <td class="mono ip">{{ r.ip }}</td>
                <td><span class="ic-badge" :class="r.macs.length > 1 ? 'bad' : 'ok'">{{ r.macs.length > 1 ? '冲突' : (r.state || '正常') }}</span></td>
                <td>{{ r.alive }}</td>
                <td>
                  <div class="ic-macs">
                    <span v-for="m in r.macs" :key="m" class="ic-mac mono">{{ m }}</span>
                    <span v-if="!r.macs.length" class="ic-mac muted">无 MAC</span>
                  </div>
                </td>
                <td class="muted detail" :title="r.vendor">{{ r.vendor || '—' }}</td>
              </tr>
            </tbody>
          </table>
          <div v-else class="ic-empty">{{ loading ? '检测中，结果会实时出现…' : d ? '当前筛选下没有结果' : '配置范围后开始检测' }}</div>
        </div>
      </section>
    </div>

    <details class="ic-raw">
      <summary>运行日志 · 原始输出</summary>
      <pre class="ic-log">{{ result?.raw || '等待检测…' }}</pre>
    </details>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { NetopsPSStart, NetopsPSStatus, NetopsPSStop, NetopsLocalSettings } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { parseConflict } from './parse'
import { downloadText, stamp } from './export'

const iface = ref('')
const range = ref('')
const concurrency = ref(50)
const timeout = ref(1000)
const loading = ref(false)
const error = ref('')
const result = ref<any>(null)
const ifaces = ref<{ name: string; label: string; ip?: string }[]>([])
const elapsed = ref(0)
const filter = ref('全部')
const filters = ['全部', '冲突', '正常', '仅存活']
const d = computed(() => (result.value && !result.value.error ? parseConflict(result.value) : null))
const aliveCount = computed(() => (d.value?.rows || []).filter(r => /true|yes|1/i.test(r.alive)).length)
const normalCount = computed(() => (d.value?.rows || []).filter(r => r.macs.length === 1).length)
const shown = computed(() => {
  const rows = d.value?.rows || []
  if (filter.value === '冲突') return rows.filter(r => r.macs.length > 1 || /冲突/.test(r.state))
  if (filter.value === '正常') return rows.filter(r => r.macs.length === 1)
  if (filter.value === '仅存活') return rows.filter(r => /true|yes|1/i.test(r.alive))
  return rows
})
const statePill = computed(() => {
  if (loading.value) return { text: '检测中', tone: 'run' }
  if (d.value?.count) return { text: '发现冲突', tone: 'bad' }
  if (d.value?.gwBad) return { text: '网关异常', tone: 'bad' }
  if (d.value) return { text: '检测完成', tone: 'ok' }
  return { text: '待检测', tone: '' }
})
const dist = computed(() => {
  const rows = d.value?.rows || []
  if (!rows.length) return []
  let conflict = 0, ok = 0, alive = 0, empty = 0
  for (const r of rows) {
    if (r.macs.length > 1 || /冲突/.test(r.state)) conflict++
    else if (!/true|yes|1/i.test(r.alive)) empty++
    else if (r.macs.length === 1) ok++
    else alive++
  }
  empty += Math.max(0, (d.value?.targets || 0) - rows.length)
  const total = conflict + ok + alive + empty || 1
  return [
    { key: 'conflict', label: '冲突', count: conflict, color: 'var(--rose)' },
    { key: 'ok', label: '正常', count: ok, color: 'var(--green)' },
    { key: 'alive', label: '仅存活', count: alive, color: 'var(--amber)' },
    { key: 'empty', label: '无响应/未测', count: empty, color: '#94a3b8' },
  ].filter(s => s.count > 0).map(s => ({ ...s, pct: (s.count / total) * 100 }))
})

// 末 octet 范围（a.b.c.1-254）展开为主机列表：后端仅收 CIDR 或逗号/空白分隔的全 IP
function expandRange(t: string): string {
  const m = t.match(/^(\d{1,3}(?:\.\d{1,3}){2})\.(\d{1,3})-(\d{1,3})$/)
  if (!m) return t
  const a = Number(m[2]), b = Number(m[3])
  if (a > b || b > 255) return t
  const list: string[] = []
  for (let i = a; i <= b && list.length < 256; i++) list.push(`${m[1]}.${i}`)
  return list.join(',')
}

// 异步检测作业（对应 start_ip_conflict / stop_ip_conflict），轮询 + 可停止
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
function stop() { if (jobId.value) NetopsPSStop(jobId.value).catch((e: any) => { error.value = e?.message || String(e) }) }
async function run() {
  if (loading.value) return
  if (!range.value.trim()) { error.value = '请输入 IP 范围（如 192.168.1.0/24 或 192.168.1.1-254）'; return }
  loading.value = true
  error.value = ''
  result.value = null
  elapsed.value = 0
  const t0 = Date.now()
  try {
    const name = iface.value.trim().replace(/"/g, '')
    const workers = Math.max(1, Math.min(256, concurrency.value || 50))
    const timeoutMs = Math.max(50, Math.min(10000, timeout.value || 1000))
    const extra = `-Concurrency ${workers} -TimeoutMs ${timeoutMs}` + (name ? ` -Iface "${name}"` : '')
    jobId.value = await NetopsPSStart('conflict', expandRange(range.value.trim()), extra)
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

const parseJson = (s: string) => { try { const v = JSON.parse(s); return Array.isArray(v) ? v : v ? [v] : [] } catch { return [] } }
async function refresh() {
  try {
    const s = await NetopsLocalSettings()
    const ad = parseJson(s.adapters)
    const ip = parseJson(s.ip)
    const up = ad.filter((a: any) => a.Status === 'Up')
    ifaces.value = (up.length ? up : ad).map((a: any) => {
      const r = ip.find((x: any) => x.InterfaceAlias === a.Name)
      return { name: a.Name, ip: r?.IPAddress || '', label: r ? `${a.Name} (${r.IPAddress})` : a.Name }
    })
    if (!iface.value && ifaces.value.length) iface.value = ifaces.value[0].name
    // 默认按所选网卡带出 /24 网段（参考界面行为），用户可手改
    if (!range.value.trim()) applyIface()
  } catch { /* 网卡列表不可用时保留自动模式 */ }
}
function applyIface() {
  const n = ifaces.value.find(x => x.name === iface.value) || ifaces.value[0]
  if (n?.ip) range.value = `${n.ip.split('.').slice(0, 3).join('.')}.0/24`
}
onMounted(refresh)

function exportReport() {
  if (!d.value) return
  const rows = d.value.rows.map(r => `${r.ip}\t${r.macs.length > 1 ? '冲突' : r.state}\t${r.alive}\t${r.macs.join(' ')}\t${r.vendor}`).join('\n')
  downloadText(`IP冲突检测-${stamp()}.txt`, `${d.value.verdict}\n网关：${d.value.gwVerdict}\n\nIP\t状态\t存活\tMAC\t厂商\n${rows}\n\n${result.value?.raw || ''}`)
}
</script>

<style scoped>
.ic {
  --panel: #111827; --panel2: #162033; --line: rgba(94, 234, 212, .14); --line-soft: rgba(148, 163, 184, .12);
  --text: #e8eef9; --muted: #8b9bb4; --teal: #2dd4bf; --teal-dim: rgba(45, 212, 191, .15);
  --blue: #38bdf8; --amber: #fbbf24; --orange: #fb923c; --rose: #fb7185; --green: #34d399;
  --shadow: 0 12px 40px rgba(0, 0, 0, .45);
  --mono: 'JetBrains Mono Variable', 'Cascadia Mono', Consolas, monospace;
  display: flex; flex-direction: column; gap: 10px; color: var(--text); font-size: 13px;
}
:root[data-theme='light'] .ic {
  --panel: #ffffff; --panel2: #f8fafc; --line: rgba(15, 23, 42, .1); --line-soft: rgba(15, 23, 42, .06);
  --text: #0f172a; --muted: #64748b; --teal: #0d9488; --teal-dim: rgba(13, 148, 136, .12);
  --blue: #0284c7; --amber: #d97706; --orange: #ea580c; --rose: #e11d48; --green: #059669;
  --shadow: 0 8px 24px rgba(15, 23, 42, .08);
}
.mono { font-family: var(--mono); }
.muted { color: var(--muted); }
.ic-bar { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; }
.ic-acts { margin-left: auto; display: flex; flex-wrap: wrap; gap: 6px; }
.ic-pill { font-size: 11px; padding: 2px 9px; border-radius: 99px; border: 1px solid var(--line-soft); background: var(--panel); color: var(--muted); }
.ic-pill.ok { color: var(--green); font-weight: 700; border-color: color-mix(in srgb, var(--green) 40%, transparent); }
.ic-pill.bad { color: var(--rose); font-weight: 700; border-color: color-mix(in srgb, var(--rose) 40%, transparent); }
.ic-pill.run { color: var(--teal); border-color: color-mix(in srgb, var(--teal) 40%, transparent); }
.ic-run, .ic-ghost { font-family: inherit; cursor: pointer; border-radius: 9px; transition: background .15s, border-color .15s, box-shadow .15s, transform .15s; }
.ic-run { border: 0; padding: 8px 16px; font-size: 13px; font-weight: 700; color: #041016; background: linear-gradient(135deg, #2dd4bf, #38bdf8); box-shadow: 0 8px 24px rgba(45, 212, 191, .28); }
.ic-run.stop { background: linear-gradient(135deg, var(--rose), var(--amber)); }
.ic-run:hover:not(:disabled) { transform: translateY(-1px); filter: brightness(1.05); }
.ic-run:disabled { opacity: .55; cursor: not-allowed; }
.ic-ghost { border: 1px solid var(--line); padding: 7px 14px; font-size: 13px; color: var(--text); background: color-mix(in srgb, var(--text) 3%, transparent); }
.ic-ghost:hover:not(:disabled) { background: var(--teal-dim); border-color: color-mix(in srgb, var(--teal) 45%, transparent); }
.ic-ghost:disabled { opacity: .45; cursor: not-allowed; }
.ic-err { margin: 0; color: var(--rose); font-size: 12px; padding: 8px 11px; background: color-mix(in srgb, var(--rose) 10%, transparent); border-radius: 8px; white-space: pre-wrap; }
.ic-stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: 10px; }
.ic-stat { position: relative; overflow: hidden; padding: 10px 13px; border: 1px solid var(--line-soft); border-radius: 12px; background: var(--panel); box-shadow: var(--shadow); }
.ic-stat::before { content: ""; position: absolute; left: 0; top: 0; bottom: 0; width: 3px; background: var(--accent, var(--teal)); }
.ic-stat.red { --accent: var(--rose); }
.ic-stat.teal { --accent: var(--teal); }
.ic-stat.gray { --accent: #94a3b8; }
.ic-stat.blue { --accent: var(--blue); }
.ic-stat.clickable { cursor: pointer; }
.ic-stat.clickable:hover { border-color: color-mix(in srgb, var(--rose) 45%, transparent); }
.ic-stat-k { display: block; font-size: 10px; letter-spacing: .6px; color: var(--muted); }
.ic-stat b { display: block; margin-top: 2px; font-family: var(--mono); font-size: 23px; line-height: 1.15; }
.ic-stat.red b { color: var(--rose); }
.ic-stat small { display: block; margin-top: 2px; font-size: 10px; color: var(--muted); }
.ic-prog { height: 5px; border-radius: 99px; background: var(--panel2); overflow: hidden; }
.ic-prog i { display: block; height: 100%; width: 40%; border-radius: inherit; background: linear-gradient(90deg, var(--teal), var(--blue)); animation: ic-slide 1.1s ease-in-out infinite; }
.ic-verdict { padding: 9px 13px; border-radius: 9px; font-size: 12px; font-weight: 600; border: 1px solid currentColor; }
.ic-verdict.bad { color: var(--rose); background: color-mix(in srgb, var(--rose) 8%, transparent); }
.ic-verdict.neutral { color: var(--muted); }
.ic-body { display: grid; grid-template-columns: 300px minmax(0, 1fr); gap: 10px; align-items: start; }
.ic-panel { background: linear-gradient(180deg, var(--teal-dim), transparent 42%), var(--panel); border: 1px solid var(--line-soft); border-radius: 12px; padding: 12px 14px; box-shadow: var(--shadow); }
.ic-form { display: flex; flex-direction: column; gap: 9px; }
.ic-results { display: flex; flex-direction: column; gap: 9px; min-width: 0; }
.ic-sec { font-size: 10px; letter-spacing: 1px; text-transform: uppercase; color: var(--muted); font-weight: 700; }
.ic-field { display: flex; flex-direction: column; gap: 4px; font-size: 11px; color: var(--muted); }
.ic-inp { height: 31px; border: 1px solid var(--line); border-radius: 8px; background: var(--panel2); color: var(--text); padding: 0 9px; font-size: 12px; font-family: inherit; min-width: 0; }
.ic-inp:focus { outline: none; border-color: color-mix(in srgb, var(--teal) 60%, transparent); }
.ic-grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
.ic-hint { margin: 0; font-size: 10px; line-height: 1.5; color: var(--muted); }
.ic-filters { display: flex; flex-wrap: wrap; gap: 5px; }
.ic-chip { height: 26px; padding: 0 11px; border: 1px solid var(--line); border-radius: 99px; background: var(--panel2); color: var(--text); font-size: 11px; cursor: pointer; font-family: inherit; transition: background .15s, border-color .15s, color .15s; }
.ic-chip:hover { border-color: color-mix(in srgb, var(--teal) 45%, transparent); }
.ic-chip.on { border-color: var(--teal); color: var(--teal); background: var(--teal-dim); }
.ic-chip.danger.on { border-color: var(--rose); color: var(--rose); background: color-mix(in srgb, var(--rose) 12%, transparent); }
.ic-legend { display: flex; flex-wrap: wrap; gap: 10px; font-size: 10px; color: var(--muted); }
.ic-legend i { display: inline-block; width: 7px; height: 7px; margin-right: 4px; border-radius: 2px; vertical-align: middle; }
.ic-res-head { display: flex; align-items: center; justify-content: space-between; }
.ic-res-count { font-size: 11px; color: var(--muted); }
.ic-alert { max-height: 180px; overflow: auto; padding: 9px 11px; border: 1px solid color-mix(in srgb, var(--rose) 28%, transparent); border-radius: 10px; background: linear-gradient(135deg, color-mix(in srgb, var(--rose) 10%, transparent), transparent); }
.ic-alert-head { display: flex; align-items: center; gap: 7px; margin-bottom: 7px; font-size: 12px; font-weight: 800; color: var(--rose); }
.ic-alert-dot { width: 7px; height: 7px; border-radius: 50%; background: var(--rose); box-shadow: 0 0 0 3px color-mix(in srgb, var(--rose) 22%, transparent); }
.ic-alert-list { display: flex; flex-direction: column; gap: 5px; }
.ic-alert-item { display: grid; grid-template-columns: 110px minmax(0, 1fr) minmax(0, 1.2fr); align-items: center; gap: 8px; padding: 5px 8px; border-radius: 7px; background: color-mix(in srgb, var(--rose) 8%, transparent); }
.ic-alert-item b { font-size: 11px; color: var(--rose); }
.ic-alert-detail { overflow: hidden; font-size: 10px; color: var(--muted); text-overflow: ellipsis; white-space: nowrap; }
.ic-alert-more { margin: 6px 0 0; font-size: 10px; color: var(--muted); }
.ic-safe { padding: 8px 11px; border: 1px solid color-mix(in srgb, var(--green) 24%, transparent); border-radius: 9px; background: color-mix(in srgb, var(--green) 8%, transparent); color: var(--green); font-size: 11px; }
.ic-dist { display: flex; flex-direction: column; gap: 6px; }
.ic-dist-bar { display: flex; height: 8px; overflow: hidden; border-radius: 99px; background: var(--panel2); }
.ic-dist-bar i { height: 100%; transition: width .3s ease; }
.ic-tablewrap { max-height: 420px; overflow: auto; }
.ic-tbl { width: 100%; min-width: 540px; border-collapse: collapse; font-size: 11px; }
.ic-tbl th, .ic-tbl td { padding: 6px 9px; border-bottom: 1px solid var(--line-soft); text-align: left; vertical-align: middle; }
.ic-tbl th { position: sticky; top: 0; z-index: 1; background: var(--panel2); color: var(--muted); font-weight: 600; }
.ic-tbl tbody tr:hover { background: color-mix(in srgb, var(--text) 3%, transparent); }
.ic-tbl tr.conflict { background: color-mix(in srgb, var(--rose) 6%, transparent); }
.ic-tbl .ip { font-weight: 600; }
.ic-tbl .detail { max-width: 320px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ic-badge { display: inline-flex; padding: 1px 8px; border-radius: 99px; font-size: 10px; border: 1px solid transparent; }
.ic-badge.ok { color: var(--green); border-color: color-mix(in srgb, var(--green) 35%, transparent); background: color-mix(in srgb, var(--green) 12%, transparent); }
.ic-badge.bad { color: var(--rose); border-color: color-mix(in srgb, var(--rose) 35%, transparent); background: color-mix(in srgb, var(--rose) 12%, transparent); }
.ic-macs { display: flex; flex-wrap: wrap; gap: 3px; }
.ic-mac { padding: 1px 6px; border: 1px solid var(--line-soft); border-radius: 4px; background: var(--panel2); font-size: 10px; }
.ic-mac.muted { color: var(--muted); background: transparent; border-color: transparent; }
.ic-empty { display: flex; align-items: center; justify-content: center; min-height: 140px; color: var(--muted); font-size: 12px; text-align: center; }
.ic-log { max-height: 240px; overflow: auto; font-size: 11px; font-family: var(--mono); color: var(--text); opacity: .9; white-space: pre-wrap; word-break: break-all; background: var(--panel2); border-radius: 8px; padding: 10px; margin: 8px 0 0; }
.ic-raw { border: 1px solid var(--line-soft); border-radius: 12px; background: var(--panel); padding: 10px 14px; }
.ic-raw summary { cursor: pointer; font-size: 10px; letter-spacing: 1px; text-transform: uppercase; color: var(--muted); font-weight: 700; }
.ic-run:focus-visible, .ic-ghost:focus-visible, .ic-chip:focus-visible, .ic-inp:focus-visible, .ic-stat.clickable:focus-visible, .ic-raw summary:focus-visible { outline: 2px solid var(--teal); outline-offset: 2px; }
@keyframes ic-slide { 0% { transform: translateX(-100%); } 100% { transform: translateX(300%); } }
@media (max-width: 1000px) {
  .ic-stats { grid-template-columns: 1fr 1fr; }
  .ic-body { grid-template-columns: 1fr; }
}
@media (prefers-reduced-motion: reduce) {
  .ic *, .ic *::before, .ic *::after { animation: none !important; transition: none !important; }
}
</style>