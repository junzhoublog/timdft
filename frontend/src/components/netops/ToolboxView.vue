<template>
  <div class="nop">
    <div class="nop-panel">
      <div class="nop-title">常用系统管理台</div>
      <div class="nop-cards">
        <div v-for="t in sysTools" :key="t.key" class="nop-card" @click="open(t.key)">
          <b>{{ t.label }}</b>
          <div class="nop-muted">{{ t.hint }}</div>
        </div>
      </div>
      <div v-if="msg" class="nop-muted" style="margin-top:8px">{{ msg }}</div>
    </div>

    <div class="nop-bar">
      <button v-for="c in cheats" :key="c.name" class="nop-chip" :class="{ active: cheat === c.name }" @click="cheat = c.name">{{ c.name }}</button>
    </div>
    <div class="nop-panel" v-if="current">
      <div class="nop-title">{{ current.name }}</div>
      <pre class="nop-log" style="max-height:340px">{{ current.body }}</pre>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NetopsOpenSystemTool } from '../../../bindings/github.com/junzhoublog/timdft/app'
import './netops.css'

const msg = ref('')
const sysTools = [
  { key: 'ncpa', label: '网络连接', hint: 'ncpa.cpl · 网卡启停/属性' },
  { key: 'devmgmt', label: '设备管理', hint: 'devmgmt.msc · 驱动/硬件' },
  { key: 'services', label: '服务', hint: 'services.msc · 系统服务' },
  { key: 'firewall', label: '防火墙', hint: 'wf.msc · 高级安全' },
  { key: 'taskmgr', label: '任务管理', hint: 'taskmgr.exe · 进程/性能' },
  { key: 'cmd', label: 'CMD', hint: 'cmd.exe' },
  { key: 'ps', label: 'PowerShell', hint: 'powershell.exe' },
  { key: 'calc', label: '计算器', hint: 'calc.exe' },
]
const cheats = [
  {
    name: 'STP / 环路 / 聚合',
    body: `查看: 华为 display stp brief / 思科 show spanning-tree
      华为 display eth-trunk / H3C display link-aggregation verbose
      环路检测 华为: loopback-detect enable
      环路检测 H3C: loopback-detection enable
      环路征兆: 广播/非单播暴增、灯狂闪、大面积卡顿
      处理: 启 STP/环检、分段拔线定位、查私接小路由`,
  },
  {
    name: 'SSH / Telnet / Web',
    body: `华为: stelnet server enable + rsa local-key-pair create
      user-interface vty 0 4 / authentication-mode aaa / protocol inbound ssh
H3C: ssh server enable / public-key local create rsa
思科: ip domain-name x / crypto key generate rsa / ip ssh version 2
Web: 华为 http server enable / H3C ip http enable`,
  },
  {
    name: 'VLAN / 接口',
    body: `华为: vlan batch 10 20 / interface GigabitEthernet0/0/1
      port link-type access / port default vlan 10
      trunk: port link-type trunk / port trunk allow-pass vlan 10 20
H3C: vlan 10 / port access vlan 10
思科: switchport mode access / switchport access vlan 10`,
  },
  {
    name: 'DHCP / DNS / NAT',
    body: `华为: dhcp enable / ip pool x / network 192.168.1.0 mask 24
      gateway-list 192.168.1.1 / dns-list 223.5.5.5
H3C: dhcp server ip-pool x
思科: ip dhcp pool x / network 192.168.1.0 255.255.255.0
NAT: 华为 nat outbound / 思科 ip nat inside source list 1 interface g0 overload`,
  },
  {
    name: '排障速查',
    body: `时通时断：查双工、错包、环路、IP冲突(arp -a)
环路：非单播暴增、灯狂闪 → 启STP/环检、分段拔线
上不了网：查网关ARP、DNS、代理、ACL
慢：查广播占比、CPU、光功率、双工协商
IP冲突：arp -a 看同IP多MAC；本机MAC与网关ARP不符要警惕
抓包：Wireshark / 本工具环路/DHCP/终端端口页`,
  },
  {
    name: '本机 Windows',
    body: `ipconfig /all            查看地址/DNS/DHCP
ipconfig /flushdns       刷新DNS缓存
ipconfig /renew          DHCP续租
arp -a                   ARP表
route print              路由表
netsh wlan show profiles 已保存WiFi
netsh wlan show profile name="X" key=clear  查看密钥
netstat -ano             连接与PID
Get-NetAdapter / Get-NetIPAddress / Get-NetRoute`,
  },
]
const cheat = ref(cheats[0].name)
const current = computed(() => cheats.find(c => c.name === cheat.value))
async function open(k: string) {
  msg.value = ''
  try { await NetopsOpenSystemTool(k); msg.value = '已打开 ' + k } catch (e: any) { msg.value = e?.message || String(e) }
}
</script>