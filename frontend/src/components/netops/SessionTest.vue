<template>
  <div class="nop">
    <div class="nop-panel">
      <div class="nop-title">测试配置</div>
      <div class="nop-bar">
        <label>测试服务器<input v-model="target" class="nop-inp wide" placeholder="网关或服务器，如 192.168.0.1:80" /></label>
        <label>最大连接<input v-model.number="maxConn" type="number" class="nop-inp num" /></label>
        <label>步进<input v-model.number="step" type="number" class="nop-inp num" /></label>
        <label>每档(s)<input v-model.number="stepSeconds" type="number" class="nop-inp num" /></label>
      </div>
      <div class="nop-bar" style="margin-top:8px">
        <label class="nop-chip" :class="{ active: randomPool }" style="cursor:pointer"><input v-model="randomPool" type="checkbox" />随机公网目标池</label>
        <label class="nop-chip" :class="{ active: confirmLoad }" style="cursor:pointer"><input v-model="confirmLoad" type="checkbox" />已获授权（ConfirmLoad）</label>
        <button class="nop-btn ghost" :disabled="!result" @click="exportReport">导出</button>
        <button class="nop-btn" :disabled="loading" @click="run">{{ loading ? '测试中…' : '开始测试' }}</button>
      </div>
      <div class="nop-muted">最大并发 TCP 连接数压测。高并发可能耗尽本机临时端口/句柄并影响对端业务，建议分段提高（1000 → 5000 → 20000）；未勾选授权时脚本会拒绝执行。</div>
    </div>

    <div v-if="error" class="nop-err">{{ error }}</div>
    <template v-if="d">
      <div class="nop-verdict" :class="d.refused ? 'warn' : d.maxConn ? 'good' : 'neutral'">{{ d.verdict || '完成' }}</div>
      <div class="nop-kpis">
        <div class="nop-kpi"><span>最大应用连接数</span><b class="ok">{{ d.maxConn || '—' }}</b></div>
        <div class="nop-kpi"><span>并发峰值</span><b>{{ d.peak || '—' }}</b></div>
        <div class="nop-kpi"><span>尝试次数</span><b>{{ d.attempts || '—' }}</b></div>
        <div class="nop-kpi"><span>失败次数</span><b :class="d.fail ? 'bad' : ''">{{ d.fail }}</b></div>
        <div class="nop-kpi"><span>停止原因</span><b style="font-size:12px">{{ d.stopReason || '—' }}</b></div>
        <div class="nop-kpi"><span>目标</span><b style="font-size:12px">{{ d.target || (randomPool ? '随机公网池' : '—') }}</b></div>
      </div>

      <div class="nop-grid">
        <div class="nop-panel">
          <div class="nop-title">Top 远端</div>
          <svg v-if="remoteBars.length" viewBox="0 0 300 110" class="nop-bars">
            <line x1="20" y1="90" x2="295" y2="90" stroke="currentColor" stroke-opacity=".3" />
            <g v-for="(b, i) in remoteBars" :key="i">
              <rect :x="26 + i * 34" :y="90 - b.h" width="22" :height="b.h" fill="currentColor" fill-opacity=".65" />
              <text :x="37 + i * 34" y="100" font-size="6" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ b.label }}</text>
            </g>
          </svg>
          <table class="nop-tbl">
            <tr><th>远端</th><th>established</th></tr>
            <tr v-for="r in d.remotes.slice(0, 8)" :key="r.remote"><td>{{ r.remote }}</td><td>{{ r.established }}</td></tr>
            <tr v-if="!d.remotes.length"><td colspan="2" class="nop-muted">暂无数据</td></tr>
          </table>
        </div>
        <div class="nop-panel">
          <div class="nop-title">Top 进程</div>
          <table class="nop-tbl">
            <tr><th>进程</th><th>PID</th><th>established</th></tr>
            <tr v-for="p in d.processes.slice(0, 8)" :key="p.pid + p.name"><td>{{ p.name }}</td><td>{{ p.pid }}</td><td>{{ p.established }}</td></tr>
            <tr v-if="!d.processes.length"><td colspan="3" class="nop-muted">暂无数据</td></tr>
          </table>
        </div>
      </div>

      <div class="nop-panel">
        <div class="nop-title">口径说明</div>
        <ul class="nop-sugs">
          <li>max_app_connections 为「最后稳定达成的并发 TCP 连接数」，是应用层估计值，不等于 NAT 会话表/设备规格上限。</li>
          <li>随机公网池 = 本机 NAT/防火墙对大量不同公网目标的并发 TCP 连接容量（只建连不发数据）。</li>
          <li>失败阈值随超时/限速变化；需要精确规格请结合设备文档。</li>
        </ul>
      </div>
    </template>
    <div v-else-if="!loading" class="nop-muted">就绪，等待开始测试…</div>

    <div class="nop-panel">
      <div class="nop-title">运行日志</div>
      <pre class="nop-log">{{ result?.raw || '就绪，等待开始测试…' }}</pre>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NetopsPSRun } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { parseSession } from './parse'
import { downloadText, stamp } from './export'
import './netops.css'

const target = ref('')
const maxConn = ref(20000)
const step = ref(10)
const stepSeconds = ref(2)
const randomPool = ref(false)
const confirmLoad = ref(false)
const loading = ref(false)
const error = ref('')
const result = ref<any>(null)
const d = computed(() => (result.value && !result.value.error ? parseSession(result.value) : null))
const remoteBars = computed(() => {
  const list = (d.value?.remotes || []).slice(0, 8)
  const max = Math.max(1, ...list.map(r => r.established))
  return list.map(r => ({ label: r.remote.split(':')[0].split('.').slice(-1)[0], h: Math.max(2, Math.round(70 * r.established / max)) }))
})

async function run() {
  loading.value = true
  error.value = ''
  result.value = null
  try {
    let extra = `-MaxConnections ${maxConn.value} -Step ${step.value} -StepSeconds ${stepSeconds.value}`
    if (randomPool.value) extra += ' -RandomPool'
    if (confirmLoad.value) extra += ' -ConfirmLoad'
    const r = await NetopsPSRun('session', target.value.trim(), extra)
    result.value = r
    if (r.error) error.value = r.error
  } catch (e: any) {
    error.value = e?.message || String(e)
  } finally {
    loading.value = false
  }
}

function exportReport() {
  if (!d.value) return
  downloadText(`会话测试-${stamp()}.txt`,
    `${d.value.verdict}\n最大应用连接数=${d.value.maxConn} 并发峰值=${d.value.peak} 尝试=${d.value.attempts} 失败=${d.value.fail} 停止原因=${d.value.stopReason}\n\n${result.value?.raw || ''}`)
}
</script>