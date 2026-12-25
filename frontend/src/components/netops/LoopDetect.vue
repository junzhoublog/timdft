<template>
  <div class="nop">
    <div class="nop-bar">
      <label>检测网卡<input v-model="iface" class="inp nop-inp" placeholder="留空=自动选物理网卡" /></label>
      <label>时长(s)<input v-model.number="duration" type="number" class="inp nop-inp num" /></label>
      <button class="nop-btn ghost" @click="iface = ''; duration = 6">清空</button>
      <button class="nop-btn ghost" :disabled="!result" @click="exportReport">导出</button>
      <button class="nop-btn" :disabled="loading" @click="run">{{ loading ? '检测中…' : '开始环路检测' }}</button>
    </div>
    <div class="nop-muted">仅列已连接且有 IPv4 的有线/Wi-Fi 物理网卡，VPN/虚拟网卡不参与判定。阈值：~1000pps 注意 / ~5000pps 环路 / ~10000pps 强风暴。</div>

    <div v-if="error" class="nop-err">{{ error }}</div>
    <template v-if="d">
      <div class="nop-verdict" :class="d.bad ? 'bad' : d.warn ? 'warn' : 'good'">{{ d.verdict || '检测完成' }}</div>
      <div class="nop-bar" style="align-items:flex-start;gap:18px">
        <svg viewBox="0 0 120 120" class="nop-ring">
          <circle cx="60" cy="60" r="50" fill="none" stroke="currentColor" stroke-opacity=".15" stroke-width="10" />
          <circle cx="60" cy="60" r="50" fill="none" stroke="currentColor" stroke-width="10" stroke-linecap="round"
            :stroke-dasharray="`${(d.total / d.max) * 314} 314`" transform="rotate(-90 60 60)" />
          <text x="60" y="58" text-anchor="middle" font-size="24" font-weight="700" fill="currentColor">{{ d.total }}</text>
          <text x="60" y="76" text-anchor="middle" font-size="10" fill="currentColor" fill-opacity=".6">/ {{ d.max }} 分</text>
        </svg>
        <div class="nop-kpis" style="flex:1">
          <div class="nop-kpi"><span>状态</span><b :class="d.bad ? 'bad' : d.warn ? 'warn' : 'ok'">{{ d.bad ? '异常' : d.warn ? '注意' : '正常' }}</b></div>
          <div class="nop-kpi"><span>风险</span><b>{{ d.risk }}</b></div>
          <div class="nop-kpi"><span>非单播 pps</span><b>{{ d.adapters.length ? Math.max(...d.adapters.map(a => a.pps)) : 0 }}</b></div>
          <div class="nop-kpi"><span>广播组播 pps</span><b>{{ num(kv['bcast_mcast_pps']) }}</b></div>
          <div class="nop-kpi"><span>重复帧</span><b>{{ num(kv['max_same_frame']) }}</b></div>
          <div class="nop-kpi"><span>检测网卡</span><b style="font-size:12px">{{ d.iface || '自动' }}</b></div>
        </div>
      </div>

      <div class="nop-panel">
        <div class="nop-title">分项结果</div>
        <table class="nop-tbl">
          <tr><th>项目</th><th>得分</th><th>满分</th><th>状态</th><th>详情</th></tr>
          <tr v-for="it in d.items" :key="it.name">
            <td>{{ it.name }}</td><td>{{ it.score }}</td><td>{{ it.max }}</td>
            <td :class="it.state === '正常' ? 'ok' : it.state === '异常' ? 'bad' : 'warn'">{{ it.state }}</td>
            <td class="nop-muted">{{ it.detail }}</td>
          </tr>
        </table>
      </div>

      <div class="nop-grid">
        <div class="nop-panel">
          <div class="nop-title">以太网流量检测结果</div>
          <table class="nop-tbl">
            <tr><th>网卡</th><th>非单播 pps</th><th>占比 %</th></tr>
            <tr v-for="a in d.adapters" :key="a.name"><td>{{ a.name }}</td><td>{{ a.pps }}</td><td>{{ a.pct }}</td></tr>
            <tr v-if="!d.adapters.length"><td colspan="3" class="nop-muted">无网卡统计（可能未取到计数器）</td></tr>
          </table>
        </div>
        <div class="nop-panel">
          <div class="nop-title">Top Talkers（抓包）</div>
          <table class="nop-tbl">
            <tr><th>MAC</th><th>帧数</th></tr>
            <tr v-for="t in d.talkers.slice(0, 10)" :key="t.mac"><td>{{ t.mac }}</td><td>{{ t.frames }}</td></tr>
            <tr v-if="!d.talkers.length"><td colspan="2" class="nop-muted">无抓包数据（需 Npcap）</td></tr>
          </table>
        </div>
      </div>

      <div class="nop-panel">
        <div class="nop-title">建议</div>
        <ul class="nop-sugs">
          <li>{{ d.suggestion }}</li>
          <li>收广播+组播 ≥256KiB 注意 / ≥1MiB 环路；发送组播与单播下载不参与判定。</li>
          <li>本检测为本机可见流量的启发式，未见异常不代表网络无环路。</li>
        </ul>
      </div>
    </template>
    <div v-else-if="!loading" class="nop-muted">准备就绪，选择网卡后开始环路检测</div>

    <div class="nop-panel">
      <div class="nop-title">检测报告</div>
      <pre class="nop-log">{{ result?.raw || '就绪，等待开始…' }}</pre>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NetopsPSRun } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { parseLoop, num } from './parse'
import { downloadText, stamp } from './export'
import './netops.css'

const iface = ref('')
const duration = ref(6)
const loading = ref(false)
const error = ref('')
const result = ref<any>(null)
const d = computed(() => (result.value && !result.value.error ? parseLoop(result.value) : null))
const kv = computed(() => result.value?.kv || {})

async function run() {
  loading.value = true
  error.value = ''
  result.value = null
  try {
    const name = iface.value.trim().replace(/"/g, '')
    const seconds = Math.max(2, Math.min(120, duration.value || 6))
    const extra = `-Duration ${seconds}` + (name ? ` -Iface "${name}"` : '')
    const r = await NetopsPSRun('loop', '', extra)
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
  const head = `单独环路检测 · 评分 ${d.value.total}/${d.value.max} · 风险 ${d.value.risk}\n${d.value.verdict}\n\n`
  const items = d.value.items.map(i => `${i.name}: ${i.score}/${i.max} ${i.state} — ${i.detail}`).join('\n')
  downloadText(`环路检测-${stamp()}.txt`, head + items + '\n\n建议：' + d.value.suggestion + '\n\n' + (result.value?.raw || ''))
}
</script>