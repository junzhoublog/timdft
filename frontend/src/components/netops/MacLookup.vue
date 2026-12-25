<template>
  <div class="nop">
    <div class="nop-bar">
      <input v-model="mac" class="nop-inp wide" placeholder="AA:BB:CC:DD:EE:FF 或 AABBCCDDEEFF" @keyup.enter="query" />
      <button class="nop-btn" @click="query">查询厂商</button>
      <button class="nop-btn ghost" :disabled="!res" @click="convert">格式转换</button>
      <button class="nop-btn ghost" :disabled="arpLoading" @click="loadArp">查看 ARP</button>
      <button class="nop-btn ghost" :disabled="!res && !arp.length" @click="exportReport">导出</button>
      <button class="nop-btn ghost" @click="clear">清除</button>
    </div>
    <div class="nop-muted">前 3 字节 = 厂商 OUI · 后 3 字节 = 设备序列。厂商来源：本地 OUI 库。</div>
    <div v-if="error" class="nop-err">{{ error }}</div>

    <div class="nop-grid">
      <div class="nop-panel">
        <div class="nop-title">厂商结果</div>
        <template v-if="res">
          <div v-if="res.error" class="nop-err">{{ res.error }}</div>
          <template v-else>
            <div class="nop-verdict neutral">MAC {{ res.mac }} · OUI {{ res.oui }} · 来源 {{ res.source }}</div>
            <div class="nop-kpi" style="margin-top:8px"><span>厂商</span><b style="font-size:15px">{{ res.vendor }}</b></div>
          </template>
        </template>
        <div v-else class="nop-muted">输入 MAC 后查询厂商</div>
      </div>
      <div class="nop-panel">
        <div class="nop-title">格式一览</div>
        <table v-if="res && !res.error" class="nop-tbl">
          <tr><th>冒号</th><td>{{ res.colon }}</td></tr>
          <tr><th>横线</th><td>{{ res.hyphen }}</td></tr>
          <tr><th>点分</th><td>{{ res.dot }}</td></tr>
          <tr><th>无分隔</th><td>{{ res.plain }}</td></tr>
        </table>
        <div v-else class="nop-muted">转换后显示四种格式</div>
      </div>
    </div>

    <div class="nop-panel">
      <div class="nop-title">ARP 厂商分布</div>
      <svg v-if="vendorBars.length" viewBox="0 0 300 110" class="nop-bars">
        <line x1="20" y1="90" x2="295" y2="90" stroke="currentColor" stroke-opacity=".3" />
        <g v-for="(b, i) in vendorBars" :key="i">
          <rect :x="26 + i * 44" :y="90 - b.h" width="30" :height="b.h" fill="currentColor" fill-opacity=".65" />
          <text :x="41 + i * 44" y="100" font-size="7" text-anchor="middle" fill="currentColor" fill-opacity=".6">{{ b.label }}</text>
          <text :x="41 + i * 44" :y="86 - b.h" font-size="8" text-anchor="middle" fill="currentColor">{{ b.count }}</text>
        </g>
      </svg>
      <div v-else class="nop-muted">点击「查看 ARP」生成分布</div>
    </div>

    <div class="nop-panel nop-scroll">
      <div class="nop-title">ARP 表 · {{ arp.length }} 条</div>
      <table class="nop-tbl">
        <tr><th>IP</th><th>MAC</th><th>类型</th><th>厂商</th><th>网卡</th></tr>
        <tr v-for="(r, i) in arp" :key="i"><td>{{ r.ip }}</td><td>{{ r.mac }}</td><td>{{ r.state }}</td><td>{{ r.vendor || '未识别' }}</td><td class="nop-muted">{{ r.iface }}</td></tr>
        <tr v-if="!arp.length"><td colspan="5" class="nop-muted">{{ arpLoading ? '读取 ARP…' : '尚未加载 ARP 表' }}</td></tr>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NetopsMacQuery, NetopsMacArp } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'
import './netops.css'

const mac = ref('')
const res = ref<any>(null)
const arp = ref<any[]>([])
const arpLoading = ref(false)
const error = ref('')
const vendorBars = computed(() => {
  const m = new Map<string, number>()
  for (const r of arp.value) {
    const v = r.vendor || '未识别'
    m.set(v, (m.get(v) || 0) + 1)
  }
  const list = [...m.entries()].map(([label, count]) => ({ label: label.length > 6 ? label.slice(0, 6) : label, count })).sort((a, b) => b.count - a.count).slice(0, 6)
  const max = Math.max(1, ...list.map(x => x.count))
  return list.map(x => ({ ...x, h: Math.max(2, Math.round(70 * x.count / max)) }))
})
async function query() {
  error.value = ''
  try { res.value = await NetopsMacQuery(mac.value.trim()) } catch (e: any) { error.value = e?.message || String(e) }
}
function convert() { if (!res.value) query() }
async function loadArp() {
  arpLoading.value = true
  try { arp.value = await NetopsMacArp() } catch (e: any) { error.value = e?.message || String(e) }
  arpLoading.value = false
}
function clear() { res.value = null; arp.value = []; mac.value = ''; error.value = '' }
function exportReport() {
  const rows = arp.value.map(r => `${r.ip}\t${r.mac}\t${r.state}\t${r.vendor}`).join('\n')
  downloadText(`MAC地址-${stamp()}.txt`, `${res.value ? `厂商 ${res.value.vendor} · OUI ${res.value.oui}\n格式 colon=${res.value.colon} hyphen=${res.value.hyphen} dot=${res.value.dot} plain=${res.value.plain}\n` : ''}\nARP ${arp.value.length} 条\nIP\tMAC\t类型\t厂商\n${rows}`)
}
</script>