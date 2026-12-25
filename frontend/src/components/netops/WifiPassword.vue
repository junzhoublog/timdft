<template>
  <div class="nop">
    <div class="nop-bar">
      <button class="nop-btn" :disabled="loading" @click="load">{{ loading ? '读取中…' : '查看已保存密码' }}</button>
      <button class="nop-btn ghost" :disabled="!rows.length" @click="exportReport">导出</button>
      <span class="nop-muted">读取密钥可能需要管理员权限；开放网络无密码。仅读取本机已保存配置，属敏感信息，请勿外传。</span>
    </div>
    <div v-if="error" class="nop-err">{{ error }}</div>

    <div class="nop-grid">
      <div class="nop-panel">
        <div class="nop-title">认证方式</div>
        <svg v-if="authBars.length" viewBox="0 0 300 110" class="nop-bars">
          <line x1="20" y1="90" x2="295" y2="90" stroke="currentColor" stroke-opacity=".3" />
          <g v-for="(b, i) in authBars" :key="i">
            <rect :x="30 + i * 60" :y="90 - b.h" width="40" :height="b.h" fill="currentColor" fill-opacity=".65" />
            <text :x="50 + i * 60" y="100" font-size="7" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ b.label }}</text>
            <text :x="50 + i * 60" :y="86 - b.h" font-size="9" text-anchor="middle" fill="currentColor">{{ b.count }}</text>
          </g>
        </svg>
        <div v-else class="nop-muted">{{ loading ? '读取中…' : '暂无统计' }}</div>
      </div>
      <div class="nop-panel">
        <div class="nop-title">读取状态</div>
        <div class="nop-kpis">
          <div class="nop-kpi"><span>配置数</span><b>{{ rows.length }}</b></div>
          <div class="nop-kpi"><span>有密钥</span><b class="ok">{{ withKey }}</b></div>
          <div class="nop-kpi"><span>开放/无密码</span><b>{{ rows.length - withKey }}</b></div>
        </div>
      </div>
    </div>

    <div class="nop-panel nop-scroll">
      <div class="nop-title">配置列表 · {{ rows.length }}</div>
      <table class="nop-tbl">
        <tr><th>SSID</th><th>认证</th><th>密码</th><th>操作</th></tr>
        <tr v-for="(r, i) in rows" :key="i">
          <td>{{ r.ssid }}</td>
          <td>{{ r.auth || '—' }}</td>
          <td>{{ r.password ? (shown[i] ? r.password : '••••••••') : '（开放/无密码）' }}</td>
          <td>
            <button v-if="r.password" class="nop-chip" @click="shown[i] = !shown[i]">{{ shown[i] ? '隐藏' : '显示' }}</button>
            <button v-if="r.password" class="nop-chip" @click="copy(r.password)">复制密码</button>
            <button class="nop-chip" @click="copy(r.ssid)">复制 SSID</button>
          </td>
        </tr>
        <tr v-if="!rows.length"><td colspan="4" class="nop-muted">{{ loading ? '读取中…' : '点击「查看已保存密码」' }}</td></tr>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NetopsWifiAllProfiles } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'
import './netops.css'

const rows = ref<any[]>([])
const shown = ref<Record<number, boolean>>({})
const loading = ref(false)
const error = ref('')
const withKey = computed(() => rows.value.filter(r => r.password).length)
const authBars = computed(() => {
  const m = new Map<string, number>()
  for (const r of rows.value) {
    const a = r.auth || '未知'
    m.set(a, (m.get(a) || 0) + 1)
  }
  const list = [...m.entries()].map(([label, count]) => ({ label: label.length > 8 ? label.slice(0, 8) : label, count })).slice(0, 4)
  const max = Math.max(1, ...list.map(x => x.count))
  return list.map(x => ({ ...x, h: Math.max(2, Math.round(70 * x.count / max)) }))
})
async function load() {
  loading.value = true
  error.value = ''
  shown.value = {}
  try { rows.value = await NetopsWifiAllProfiles() } catch (e: any) { error.value = e?.message || String(e) }
  loading.value = false
}
async function copy(t: string) { try { await navigator.clipboard.writeText(t) } catch { /* ignore */ } }
function exportReport() {
  downloadText(`WiFi密码-${stamp()}.txt`, rows.value.map(r => `${r.ssid}\t${r.auth}\t${r.password || '(无)'}`).join('\n'))
}
</script>