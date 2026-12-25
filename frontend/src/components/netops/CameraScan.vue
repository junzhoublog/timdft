<template>
  <div class="nop">
    <div class="nop-bar">
      <label>网段<input v-model="target" class="nop-inp wide" placeholder="192.168.1.0/24（组播模式可不填）" /></label>
      <label>模式
        <select v-model="mode" class="nop-inp" style="max-width:150px;flex:0 0 auto">
          <option value="multicast">组播发现</option>
          <option value="fast">快速（常用端口）</option>
          <option value="deep">深度（无凭证指纹）</option>
        </select>
      </label>
      <label>线程<input v-model.number="concurrency" type="number" class="nop-inp num" /></label>
      <label>超时(ms)<input v-model.number="timeout" type="number" class="nop-inp num" /></label>
      <button class="nop-btn ghost" @click="clear">清空</button>
      <button class="nop-btn ghost" :disabled="!result" @click="exportReport">导出</button>
      <button class="nop-btn" :disabled="loading" @click="run">{{ loading ? '扫描中…' : '开始扫描' }}</button>
    </div>
    <div class="nop-muted">深度模式会读取公开登录页、认证挑战和 RTSP 协商响应；不会尝试账号、密码或修改设备配置。厂商操控 / 改密 / 批量升级属高风险写操作，需在设备侧逐台授权后另行执行。</div>

    <div v-if="error" class="nop-err">{{ error }}</div>
    <template v-if="d">
      <div class="nop-verdict" :class="d.found ? 'good' : 'warn'">{{ d.found ? `发现 ${d.found} 台设备` : '未发现目标设备' }}</div>
      <div class="nop-kpis">
        <div class="nop-kpi"><span>发现</span><b class="ok">{{ d.found }}</b></div>
        <div class="nop-kpi"><span>品牌数</span><b>{{ d.brandDist.length }}</b></div>
        <div class="nop-kpi"><span>网段</span><b style="font-size:12px">{{ target || '组播' }}</b></div>
        <div class="nop-kpi"><span>模式</span><b style="font-size:12px">{{ modeLabel }}</b></div>
      </div>

      <div class="nop-grid">
        <div class="nop-panel">
          <div class="nop-title">设备卡片 · 点击查看详情</div>
          <div class="nop-cards" v-if="d.devices.length">
            <div v-for="cam in d.devices" :key="cam.ip" class="nop-card" :class="{ active: sel?.ip === cam.ip }" @click="sel = cam">
              <b>{{ cam.ip }}</b>
              <div>{{ cam.brand }}<span v-if="cam.name"> · {{ cam.name }}</span></div>
              <div class="nop-muted">{{ cam.ports ? '端口 ' + cam.ports : cam.method }}</div>
              <div class="nop-muted">{{ cam.online ? '在线' : '离线' }}</div>
            </div>
          </div>
          <div v-else class="nop-muted">开始扫描后显示摄像头卡片</div>
        </div>
        <div class="nop-panel">
          <div class="nop-title">品牌分布</div>
          <svg v-if="brandBars.length" viewBox="0 0 300 110" class="nop-bars">
            <line x1="20" y1="90" x2="295" y2="90" stroke="currentColor" stroke-opacity=".3" />
            <g v-for="(b, i) in brandBars" :key="i">
              <rect :x="26 + i * 44" :y="90 - b.h" width="30" :height="b.h" fill="currentColor" fill-opacity=".65" />
              <text :x="41 + i * 44" y="100" font-size="7" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ b.label }}</text>
              <text :x="41 + i * 44" :y="86 - b.h" font-size="8" text-anchor="middle" fill="currentColor">{{ b.count }}</text>
            </g>
          </svg>
          <div v-else class="nop-muted">暂无</div>
        </div>
      </div>

      <div class="nop-panel">
        <div class="nop-title">设备详情</div>
        <template v-if="sel">
          <table class="nop-tbl">
            <tr><th>IP</th><th>品牌</th><th>名称</th><th>开放端口</th><th>发现方式</th></tr>
            <tr><td>{{ sel.ip }}</td><td>{{ sel.brand }}</td><td>{{ sel.name || '—' }}</td><td>{{ sel.ports || '—' }}</td><td>{{ sel.method }}</td></tr>
            <tr><th>硬件</th><th>XAddr</th><th>HTTP Server</th><th>RTSP Server</th><th>在线</th></tr>
            <tr><td>{{ sel.hardware || '—' }}</td><td class="nop-muted">{{ sel.xaddr || '—' }}</td><td>{{ sel.httpServer || '—' }}</td><td>{{ sel.rtspServer || '—' }}</td><td>{{ sel.online ? '是' : '否' }}</td></tr>
          </table>
        </template>
        <div v-else class="nop-muted">选择左侧设备卡片</div>
      </div>
    </template>
    <div v-else-if="!loading" class="nop-muted">输入网段或直接用组播发现，点击开始扫描</div>

    <div class="nop-panel">
      <div class="nop-title">运行日志（扫描完成后更新）</div>
      <pre class="nop-log">{{ result?.raw || '等待…' }}</pre>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NetopsPSRun } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { parseCamera, type Camera } from './parse'
import { downloadText, stamp } from './export'
import './netops.css'

const target = ref('')
const mode = ref('multicast')
const concurrency = ref(50)
const timeout = ref(1500)
const loading = ref(false)
const error = ref('')
const result = ref<any>(null)
const sel = ref<Camera | null>(null)
const d = computed(() => (result.value && !result.value.error ? parseCamera(result.value) : null))
const modeLabel = computed(() => ({ multicast: '组播发现', fast: '快速', deep: '深度指纹' }[mode.value] || mode.value))
const brandBars = computed(() => {
  const list = (d.value?.brandDist || []).slice(0, 6)
  const max = Math.max(1, ...list.map(b => b.count))
  return list.map(b => ({ label: b.name.length > 6 ? b.name.slice(0, 6) : b.name, count: b.count, h: Math.max(2, Math.round(70 * b.count / max)) }))
})

function clear() { result.value = null; sel.value = null; error.value = '' }

async function run() {
  if (mode.value !== 'multicast' && !target.value.trim()) {
    error.value = '快速/深度模式请输入摄像头 IP 或网段'
    return
  }
  loading.value = true
  error.value = ''
  result.value = null
  sel.value = null
  try {
    const workers = Math.max(1, Math.min(256, concurrency.value || 50))
    const timeoutMs = Math.max(100, Math.min(10000, timeout.value || 1500))
    let extra = `-Concurrency ${workers} -TimeoutMs ${timeoutMs}`
    if (mode.value === 'deep') extra += ' -Ports 80,443,554,8000,8080,3702,8899,9000'
    else if (mode.value === 'fast') extra += ' -Ports 80,554,8000,8080'
    const t = mode.value === 'multicast' ? '' : target.value.trim()
    const r = await NetopsPSRun('camera', t, extra)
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
  const rows = d.value.devices.map(c => `${c.ip}\t${c.brand}\t${c.name}\t${c.ports}\t${c.method}`).join('\n')
  downloadText(`摄像头扫描-${stamp()}.txt`, `发现 ${d.value.found} 台\n\nIP\t品牌\t名称\t端口\t发现方式\n${rows}\n\n${result.value?.raw || ''}`)
}
</script>