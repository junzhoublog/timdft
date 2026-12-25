<template>
  <div class="nop">
    <div class="nop-bar">
      <label>接口<input v-model="iface" class="nop-inp" placeholder="全部接口" /></label>
      <label>显示频段
        <select v-model="band" class="nop-inp" style="max-width:120px;flex:0 0 auto">
          <option value="全部">全部</option><option value="2.4G">2.4G</option><option value="5G">5G</option>
        </select>
      </label>
      <button class="nop-btn ghost" :disabled="!result" @click="exportReport">导出</button>
      <button class="nop-btn" :disabled="loading" @click="run">{{ loading ? '扫描中…' : '开始扫描' }}</button>
    </div>
    <div class="nop-muted">2.4G / 5G 热点扫描 · 信号强度排行 · 信道拥挤度分析（dBm 由 Windows 百分比估算，无 monitor 模式）。</div>

    <div v-if="error" class="nop-err">{{ error }}</div>
    <template v-if="d">
      <div class="nop-verdict neutral">
        当前连接：{{ d.current.ssid || '—' }} · BSSID {{ d.current.bssid || '—' }} · 信号 {{ d.current.signal || '—' }} · 信道 {{ d.current.channel || '—' }} · {{ d.current.band || '' }} {{ d.current.radio || '' }}
      </div>
      <div class="nop-kpis">
        <div class="nop-kpi"><span>接入点</span><b>{{ d.count }}</b></div>
        <div class="nop-kpi"><span>2.4G 推荐信道</span><b class="ok">{{ d.rec24.join(', ') }}</b></div>
        <div class="nop-kpi"><span>5G 推荐信道</span><b class="ok">{{ d.has5g ? d.rec5.join(', ') : '未发现 5G AP' }}</b></div>
        <div class="nop-kpi"><span>最拥挤信道</span><b class="warn">{{ busiest ? busiest.ch : '—' }}</b></div>
      </div>
      <div class="nop-muted">推荐信道按干扰从低到高（非 DFS）。{{ d.has5g ? '' : '网卡支持 5G 时若未发现 5G AP，可能是周边暂无 5G 信号或 Windows 扫描缓存较旧。' }}</div>

      <div class="nop-grid">
        <div class="nop-panel">
          <div class="nop-title">信号强度 (Top 16)</div>
          <svg v-if="signalBars.length" viewBox="0 0 300 110" class="nop-bars">
            <line x1="20" y1="90" x2="295" y2="90" stroke="currentColor" stroke-opacity=".3" />
            <g v-for="(b, i) in signalBars" :key="i">
              <rect :x="22 + i * 17" :y="90 - b.h" width="12" :height="b.h" fill="currentColor" fill-opacity=".65" />
              <text :x="28 + i * 17" y="100" font-size="6" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ b.ch }}</text>
            </g>
          </svg>
          <div v-else class="nop-muted">暂无数据</div>
        </div>
        <div class="nop-panel">
          <div class="nop-title">信道拥挤度</div>
          <svg v-if="crowdBars.length" viewBox="0 0 300 110" class="nop-bars">
            <line x1="20" y1="90" x2="295" y2="90" stroke="currentColor" stroke-opacity=".3" />
            <g v-for="(b, i) in crowdBars" :key="i">
              <rect :x="24 + i * 26" :y="90 - b.h" width="18" :height="b.h" fill="currentColor" :fill-opacity="b.hot ? '.85' : '.45'" />
              <text :x="33 + i * 26" y="100" font-size="7" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ b.ch }}</text>
              <text :x="33 + i * 26" :y="86 - b.h" font-size="7" text-anchor="middle" fill="currentColor">{{ b.aps }}</text>
            </g>
          </svg>
          <div v-else class="nop-muted">暂无数据</div>
        </div>
      </div>

      <div class="nop-panel nop-scroll">
        <div class="nop-title">接入点列表 · {{ shown.length }}</div>
        <table class="nop-tbl">
          <tr><th>SSID</th><th>BSSID</th><th>信号</th><th>质量</th><th>信道</th><th>频段</th><th>协议</th><th>认证</th></tr>
          <tr v-for="a in shown" :key="a.bssid">
            <td>{{ a.ssid || '(隐藏)' }}</td><td>{{ a.bssid }}</td><td>{{ a.signal }}%</td>
            <td>{{ quality(a.signal) }}</td><td>{{ a.ch }}</td><td>{{ a.ch <= 14 ? '2.4G' : '5G' }}</td>
            <td>{{ a.radio }}</td><td>{{ a.auth }}</td>
          </tr>
          <tr v-if="!shown.length"><td colspan="8" class="nop-muted">当前频段没有接入点</td></tr>
        </table>
      </div>
      <div v-if="d.ssidOnly.length" class="nop-verdict warn">Windows 未返回 BSSID/信道明细（常见于系统「位置」权限关闭或 WLAN 扫描被限制），仅列出 SSID：{{ d.ssidOnly.join(' | ') }}</div>
    </template>
    <div v-else-if="!loading" class="nop-muted">点击「开始扫描」</div>

    <div class="nop-panel">
      <div class="nop-title">运行日志</div>
      <pre class="nop-log">{{ result?.raw || '等待…' }}</pre>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NetopsPSRun } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { parseWifi } from './parse'
import { downloadText, stamp } from './export'
import './netops.css'

const iface = ref('')
const band = ref('全部')
const loading = ref(false)
const error = ref('')
const result = ref<any>(null)
const d = computed(() => (result.value && !result.value.error ? parseWifi(result.value) : null))
const shown = computed(() => {
  const aps = d.value?.aps || []
  if (band.value === '2.4G') return aps.filter(a => a.ch > 0 && a.ch <= 14)
  if (band.value === '5G') return aps.filter(a => a.ch > 14)
  return aps
})
const busiest = computed(() => [...(d.value?.interference || [])].sort((a, b) => b.aps - a.aps)[0] || null)
const signalBars = computed(() => (d.value?.top || []).map(a => ({ ch: a.ch, h: Math.max(2, Math.round(70 * a.signal / 100)) })))
const crowdBars = computed(() => {
  const list = (d.value?.interference || []).slice(0, 10)
  const max = Math.max(1, ...list.map(i => i.aps))
  return list.map(i => ({ ch: i.ch, aps: i.aps, hot: i.aps >= max * 0.8, h: Math.max(2, Math.round(70 * i.aps / max)) }))
})
const quality = (s: number) => (s >= 80 ? '优' : s >= 60 ? '良' : s >= 40 ? '一般' : '差')

async function run() {
  loading.value = true
  error.value = ''
  result.value = null
  try {
    const name = iface.value.trim().replace(/"/g, '')
    const extra = name ? `-Iface "${name}"` : ''
    const r = await NetopsPSRun('wifi', '', extra)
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
  const rows = d.value.aps.map(a => `${a.ssid}\t${a.bssid}\t${a.signal}%\t${a.ch}\t${a.radio}\t${a.auth}`).join('\n')
  downloadText(`WiFi分析-${stamp()}.txt`,
    `接入点 ${d.value.count} · 2.4G 推荐 ${d.value.rec24.join(',')} · 5G 推荐 ${d.value.rec5.join(',')}\n\nSSID\tBSSID\t信号\t信道\t协议\t认证\n${rows}\n\n${result.value?.raw || ''}`)
}
</script>