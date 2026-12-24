<template>
  <div class="netops">
    <aside class="netops-side">
      <div v-for="t in TOOLS" :key="t.key" class="netops-cat" :class="{ active: active === t.key }" @click="active = t.key">
        <span class="cat-ic">{{ t.icon }}</span>
        <span class="cat-label">{{ t.label }}</span>
      </div>
    </aside>
    <div class="netops-main">
      <div class="netops-head">
        <strong>{{ current.label }}</strong>
        <span class="desc">{{ current.desc }}</span>
      </div>

      <!-- ping -->
      <div v-if="active === 'ping'" class="pane">
        <div class="form-row">
          <input v-model="host" class="inp" placeholder="主机或 IP，如 223.5.5.5" @keydown.enter="run" />
          <input v-model.number="count" type="number" min="1" max="60" class="inp small" title="次数" />
          <button class="btn" :disabled="loading" @click="run">Ping</button>
        </div>
        <ResultPane :loading="loading" :error="error" :empty="!result">
          <template v-if="result">
            <div class="kpi-row">
              <div class="kpi"><b>{{ fmt(result.lossPct, 1) }}%</b><span>丢包</span></div>
              <div class="kpi"><b>{{ fmt(result.avgMs, 1) }}</b><span>平均 ms</span></div>
              <div class="kpi"><b>{{ fmt(result.minMs, 0) }}/{{ fmt(result.maxMs, 0) }}</b><span>最小/最大</span></div>
              <div class="kpi"><b>{{ fmt(result.jitterMs, 1) }}</b><span>抖动 ms</span></div>
            </div>
            <div class="muted">发送 {{ result.sent }} / 收到 {{ result.received }}；RTT：{{ result.rtts?.join(', ') }} ms</div>
          </template>
        </ResultPane>
      </div>

      <!-- tracert -->
      <div v-else-if="active === 'tracert'" class="pane">
        <div class="form-row">
          <input v-model="host" class="inp" placeholder="主机或 IP" @keydown.enter="run" />
          <button class="btn" :disabled="loading" @click="run">追踪</button>
        </div>
        <ResultPane :loading="loading" :error="error" :empty="!result">
          <template v-if="result">
            <table class="tbl"><tr><th>TTL</th><th>IP</th><th>说明</th></tr>
              <tr v-for="h in result.hops" :key="h.ttl"><td>{{ h.ttl }}</td><td>{{ h.ip || '*' }}</td><td class="muted">{{ h.text }}</td></tr>
            </table>
            <details><summary>原始输出</summary><pre class="raw">{{ result.output }}</pre></details>
          </template>
        </ResultPane>
      </div>

      <!-- ipcheck -->
      <div v-else-if="active === 'ipcheck'" class="pane">
        <div class="form-row">
          <input v-model="ip" class="inp" placeholder="IP，如 192.168.0.1（网关）" @keydown.enter="run" />
          <button class="btn" :disabled="loading" @click="run">Ping + ARP</button>
        </div>
        <ResultPane :loading="loading" :error="error" :empty="!result">
          <template v-if="result">
            <div class="kpi-row">
              <div class="kpi"><b>{{ result.online ? '在线' : '无应答' }}</b><span>状态</span></div>
              <div class="kpi"><b>{{ result.mac || '-' }}</b><span>MAC</span></div>
              <div class="kpi"><b>{{ result.rttMs }}</b><span>RTT ms</span></div>
            </div>
            <div class="muted">{{ result.note }}</div>
          </template>
        </ResultPane>
      </div>

      <!-- sessions -->
      <div v-else-if="active === 'sessions'" class="pane">
        <div class="form-row"><button class="btn" :disabled="loading" @click="run">统计会话</button></div>
        <ResultPane :loading="loading" :error="error" :empty="!result">
          <template v-if="result">
            <div class="kpi-row">
              <div class="kpi"><b>{{ result.total }}</b><span>总会话</span></div>
              <div class="kpi"><b>{{ result.established }}</b><span>已建立</span></div>
              <div class="kpi"><b>{{ result.listen }}</b><span>监听</span></div>
              <div class="kpi"><b>{{ result.uniquePids }}</b><span>进程数</span></div>
            </div>
            <div class="muted">TIME_WAIT {{ result.timeWait }} · CLOSE_WAIT {{ result.closeWait }} · UDP {{ result.udp }}</div>
          </template>
        </ResultPane>
      </div>

      <!-- wifi -->
      <div v-else-if="active === 'wifi'" class="pane">
        <div class="form-row"><button class="btn" :disabled="loading" @click="run">读取 WiFi</button></div>
        <ResultPane :loading="loading" :error="error" :empty="!result">
          <template v-if="result">
            <table class="tbl">
              <tr><td>SSID</td><td>{{ result.ssid || '-' }}</td></tr>
              <tr><td>BSSID</td><td>{{ result.bssid || '-' }}</td></tr>
              <tr><td>信号</td><td>{{ result.signal || '-' }}</td></tr>
              <tr><td>状态</td><td>{{ result.state || '-' }}</td></tr>
              <tr><td>无线电类型</td><td>{{ result.radioType || '-' }}</td></tr>
            </table>
            <details><summary>原始输出</summary><pre class="raw">{{ result.raw }}</pre></details>
          </template>
        </ResultPane>
      </div>

      <!-- speedtest -->
      <div v-else class="pane">
        <div class="form-row">
          <input v-model="url" class="inp" placeholder="大文件 URL（测速用）" @keydown.enter="run" />
          <button class="btn" :disabled="loading" @click="run">测速</button>
        </div>
        <ResultPane :loading="loading" :error="error" :empty="!result">
          <template v-if="result">
            <div class="kpi-row">
              <div class="kpi"><b>{{ fmt(result.mbps, 1) }}</b><span>Mbps</span></div>
              <div class="kpi"><b>{{ fmt(result.bytes / 1048576, 2) }}</b><span>MB 下载</span></div>
              <div class="kpi"><b>{{ fmt(result.seconds, 1) }}</b><span>秒</span></div>
            </div>
            <div v-if="result.error" class="err">{{ result.error }}</div>
          </template>
        </ResultPane>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, h, ref } from 'vue'
import {
  NetopsPing, NetopsTracert, NetopsIPCheck, NetopsSessions, NetopsWifi, NetopsSpeedtest,
} from '../../bindings/github.com/junzhoublog/timdft/app'

const TOOLS = [
  { key: 'ping', label: 'Ping 连通性', icon: '⇄', desc: '丢包 / 时延 / 抖动' },
  { key: 'tracert', label: '路由追踪', icon: '⇢', desc: '逐跳 IP 与路径' },
  { key: 'ipcheck', label: 'IP 占用检测', icon: '⌁', desc: 'Ping + SendARP' },
  { key: 'sessions', label: '会话统计', icon: '≣', desc: '本机 TCP/UDP 会话' },
  { key: 'wifi', label: 'WiFi 信息', icon: '⌁', desc: 'SSID / BSSID / 信号' },
  { key: 'speedtest', label: '网速测试', icon: '↓', desc: 'HTTP 下载吞吐' },
]
const active = ref('ping')
const current = computed(() => TOOLS.find(t => t.key === active.value) ?? TOOLS[0])

const host = ref('223.5.5.5')
const count = ref(4)
const ip = ref('192.168.0.1')
const url = ref('https://mirrors.aliyun.com/ubuntu-releases/24.04/ubuntu-24.04.1-desktop-amd64.iso')
const loading = ref(false)
const error = ref('')
const result = ref<any>(null)

const fmt = (v: any, d = 1) => (v === undefined || v === null || Number.isNaN(Number(v)) ? '-' : Number(v).toFixed(d))

async function run() {
  loading.value = true
  error.value = ''
  result.value = null
  try {
    switch (active.value) {
      case 'ping': result.value = await NetopsPing(host.value.trim(), count.value); break
      case 'tracert': result.value = await NetopsTracert(host.value.trim()); break
      case 'ipcheck': result.value = await NetopsIPCheck(ip.value.trim()); break
      case 'sessions': result.value = await NetopsSessions(); break
      case 'wifi': result.value = await NetopsWifi(); break
      case 'speedtest': result.value = await NetopsSpeedtest(url.value.trim()); break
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
.netops-cat { display: flex; align-items: center; gap: 8px; padding: 8px 10px; border-radius: 6px; cursor: pointer; font-size: 13px; }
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
.muted { opacity: .65; font-size: 12px; }
.err { color: var(--el-color-danger, #f56c6c); font-size: 12px; }
.raw { max-height: 260px; overflow: auto; font-size: 11px; white-space: pre-wrap; }
</style>