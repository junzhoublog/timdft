<template>
  <div class="netops">
    <aside class="netops-side">
      <div v-for="g in groups" :key="g.name" class="netops-group">
        <button class="group-head" @click="collapsed[g.name] = !collapsed[g.name]">{{ g.name }}<span class="caret">{{ collapsed[g.name] ? '▸' : '▾' }}</span></button>
        <template v-if="!collapsed[g.name]">
          <button v-for="t in g.items" :key="t.key" class="netops-cat" :class="{ active: active === t.key }" @click="active = t.key">
            <span class="cat-ic">{{ t.icon }}</span>
            <span class="cat-label">{{ t.label }}</span>
          </button>
        </template>
      </div>
    </aside>
    <div class="netops-main">
      <div class="netops-head">
        <strong>{{ current.label }}</strong>
        <span class="desc">{{ current.desc }}</span>
      </div>

      <div v-if="active === 'ping'" class="pane pane-flush"><PingTest /></div>
      <div v-else-if="active === 'tracert'" class="pane pane-flush"><TracertView /></div>
      <div v-else-if="active === 'portscan'" class="pane pane-flush"><PortScanView /></div>
      <div v-else-if="active === 'scan'" class="pane pane-flush"><HostDiscovery /></div>
      <div v-else-if="active === 'port'" class="pane pane-flush"><LldpPort /></div>

      <div v-else-if="active === 'loop'" class="pane pane-flush"><LoopDetect /></div>
      <div v-else-if="active === 'dhcp'" class="pane pane-flush"><DhcpDetect /></div>
      <div v-else-if="active === 'conflict'" class="pane pane-flush"><IpConflict /></div>

      <div v-else-if="active === 'speedwan'" class="pane pane-flush"><SpeedWanView /></div>
      <div v-else-if="active === 'speedlan'" class="pane pane-flush"><SpeedLanView /></div>
      <div v-else-if="active === 'session'" class="pane pane-flush"><SessionTest /></div>

      <div v-else-if="active === 'wifi'" class="pane pane-flush"><WifiAnalyze /></div>
      <div v-else-if="active === 'camera'" class="pane pane-flush"><CameraScan /></div>

      <div v-else-if="active === 'subnet'" class="pane pane-flush"><SubnetCalc /></div>
      <div v-else-if="active === 'ipinfo'" class="pane pane-flush"><IpInfoView /></div>
      <div v-else-if="active === 'mac'" class="pane pane-flush"><MacLookup /></div>
      <div v-else-if="active === 'wifipass'" class="pane pane-flush"><WifiPassword /></div>
      <div v-else-if="active === 'route'" class="pane pane-flush"><RouteTable /></div>
      <div v-else-if="active === 'conntest'" class="pane pane-flush"><ConnTest /></div>
      <div v-else-if="active === 'localset'" class="pane pane-flush"><LocalSettings /></div>
      <div v-else-if="active === 'toolbox'" class="pane pane-flush"><ToolboxView /></div>

      <div v-else-if="active === 'localsrv'" class="pane">
        <div class="muted" style="margin-bottom:10px">HTTP/FTP/TFTP/Syslog/DHCP/RADIUS 本地服务启停与配置。</div>
        <LocalServices v-model:visible="lsVisible" />
      </div>
      <div v-else-if="active === 'firewall'" class="pane">
        <div class="muted" style="margin-bottom:10px">防火墙规则管理/开关/快捷模板（需管理员）。</div>
        <FirewallTabContent v-model:visible="fwVisible" />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import PingTest from './PingTest.vue'
import HostDiscovery from './HostDiscovery.vue'
import LoopDetect from './netops/LoopDetect.vue'
import IpConflict from './netops/IpConflict.vue'
import DhcpDetect from './netops/DhcpDetect.vue'
import LldpPort from './netops/LldpPort.vue'
import SessionTest from './netops/SessionTest.vue'
import WifiAnalyze from './netops/WifiAnalyze.vue'
import CameraScan from './netops/CameraScan.vue'
import TracertView from './netops/TracertView.vue'
import PortScanView from './netops/PortScanView.vue'
import SpeedWanView from './netops/SpeedWanView.vue'
import SpeedLanView from './netops/SpeedLanView.vue'
import SubnetCalc from './netops/SubnetCalc.vue'
import IpInfoView from './netops/IpInfoView.vue'
import MacLookup from './netops/MacLookup.vue'
import WifiPassword from './netops/WifiPassword.vue'
import RouteTable from './netops/RouteTable.vue'
import ConnTest from './netops/ConnTest.vue'
import LocalSettings from './netops/LocalSettings.vue'
import ToolboxView from './netops/ToolboxView.vue'
import LocalServices from './localsrv/LocalServices.vue'
import FirewallTabContent from './firewall/FirewallTabContent.vue'

const TOOLS = [
  { key: 'ping', group: '诊断检测', label: 'Ping 测试', icon: '⇄', desc: '单个/持续/批量/网段/TCP · 丢包 · 时延 · 抖动' },
  { key: 'tracert', group: '诊断检测', label: '路由追踪', icon: '⇢', desc: '逐跳时延 · IP 归属地/运营商定位 · 快速模式等同 tracert -d' },
  { key: 'portscan', group: '诊断检测', label: '端口扫描', icon: '⌗', desc: 'TCP 端口探测 · Banner 服务识别 · 风险分级可视化' },
  { key: 'scan', group: '诊断检测', label: '主机发现', icon: '⌕', desc: 'Ping/TCP/混合探测 · MAC 与厂商识别 · 拓扑视图 · 网络唤醒(WOL)' },
  { key: 'port', group: '诊断检测', label: '终端端口', icon: '⤴', desc: '看清本机接到哪台交换机的哪个口' },
  { key: 'loop', group: '故障检测', label: '单独环路检测', icon: '∞', desc: '评分 · 分项结果 · 广播风暴启发式' },
  { key: 'dhcp', group: '故障检测', label: 'DHCP 检测', icon: '⌘', desc: '指定网卡广播 Discover · 多 DHCP 服务器告警' },
  { key: 'conflict', group: '故障检测', label: 'IP 冲突检测', icon: '⚠', desc: 'SendARP + Ping 联合探测 · 同 IP 多 MAC / 网关冒充告警' },
  { key: 'speedwan', group: '速度测试', label: '外网测速', icon: '↓', desc: 'HTTP 下载/上传采样 · 带宽评估 · TCP 延迟与抖动' },
  { key: 'speedlan', group: '速度测试', label: '内网测速', icon: '⇄', desc: '内置 TCP/UDP 打流 · 兼容 iPerf3 · 服务端/客户端' },
  { key: 'session', group: '速度测试', label: '会话测试', icon: '≣', desc: '最大并发 TCP 连接数压测 · Top 远端/进程' },
  { key: 'wifi', group: '无线和监控', label: 'WiFi 分析', icon: '⌁', desc: '2.4G/5G 热点扫描 · 信号排行 · 信道拥挤度' },
  { key: 'camera', group: '无线和监控', label: '摄像头扫描', icon: '◉', desc: '多品牌指纹识别 · 设备卡片 · 品牌分布' },
  { key: 'subnet', group: '实用工具', label: '子网计算', icon: '⌗', desc: 'IPv4/IPv6 子网划分 · VLSM · 路由汇总 · 掩码/反掩码换算' },
  { key: 'ipinfo', group: '实用工具', label: 'IP 信息检测', icon: '⌕', desc: '本机地址 · 公网出口 IP · 归属地与运营商定位' },
  { key: 'mac', group: '实用工具', label: 'MAC 地址', icon: '⌗', desc: '厂商 OUI 查询 · 格式转换 · 本机 ARP 表可视化' },
  { key: 'wifipass', group: '实用工具', label: 'WiFi 密码', icon: '⚿', desc: '读取本机已保存 WiFi 密钥 · 认证方式分布统计' },
  { key: 'route', group: '实用工具', label: '路由表', icon: '⤳', desc: '活动 IPv4 / IPv6 路由 · 默认路由高亮 · 接口与跃点可视化' },
  { key: 'conntest', group: '实用工具', label: '连接测试', icon: '⇄', desc: 'DNS 解析 · 站点连通 · 证书检查 · 端口探测 一站式排障' },
  { key: 'localset', group: '实用工具', label: '本机设置', icon: '⚙', desc: '网卡/IP/DNS 查看与维护动作' },
  { key: 'toolbox', group: '实用工具', label: '运维百宝箱', icon: '⚒', desc: '常用系统管理台与运维速查' },
  { key: 'localsrv', group: '网络服务', label: '网络服务', icon: '⛁', desc: 'HTTP/FTP/TFTP/Syslog/DHCP/RADIUS 服务' },
  { key: 'firewall', group: '网络服务', label: '防火墙配置', icon: '⚿', desc: '防火墙规则/开关/快捷模板' },
]
const GROUP_ORDER = ['诊断检测', '故障检测', '速度测试', '无线和监控', '实用工具', '网络服务']
const groups = computed(() => GROUP_ORDER.map(name => ({ name, items: TOOLS.filter(t => t.group === name) })))
const collapsed = ref<Record<string, boolean>>({})
const active = ref('ping')
const current = computed(() => TOOLS.find(t => t.key === active.value) ?? TOOLS[0])
const lsVisible = ref(false)
const fwVisible = ref(false)
// 网络服务/防火墙沿用既有对话框组件：选中分类即展开，避免再点一次按钮。
watch(active, (v) => {
  if (v === 'localsrv') lsVisible.value = true
  if (v === 'firewall') fwVisible.value = true
})
</script>

<style scoped>
.netops { display: flex; height: 100%; min-height: 0; }
.netops-side { width: 220px; border-right: 1px solid var(--el-border-color, rgba(127,127,127,.25)); padding: 10px 8px; overflow-y: auto; flex: 0 0 auto; background: var(--el-bg-color-page, transparent); }
.netops-group { margin-bottom: 8px; }
.group-head { display: flex; justify-content: space-between; align-items: center; width: 100%; min-height: 44px; padding: 8px 12px; background: transparent; border: none; border-radius: 8px; color: inherit; font-size: 13px; font-weight: 700; opacity: .85; cursor: pointer; }
.group-head:hover { background: var(--el-fill-color-light, rgba(127,127,127,.08)); }
.caret { opacity: .6; }
.netops-cat { display: flex; align-items: center; gap: 10px; width: 100%; min-height: 44px; padding: 9px 12px 9px 20px; border: none; border-left: 3px solid transparent; border-radius: 8px; background: transparent; color: inherit; text-align: left; cursor: pointer; font-size: 13px; transition: background-color .16s ease, border-color .16s ease; }
.netops-cat:hover { background: var(--el-fill-color-light, rgba(127,127,127,.08)); }
.netops-cat.active { background: color-mix(in srgb, var(--el-color-primary, #10b981) 14%, transparent); border-left-color: var(--el-color-primary, #10b981); color: var(--el-color-primary, #10b981); font-weight: 600; }
.cat-ic { width: 18px; text-align: center; opacity: .85; }
.netops-main { flex: 1; min-width: 0; padding: 18px 24px; overflow-y: auto; }
.netops-head { display: flex; align-items: baseline; gap: 12px; margin-bottom: 16px; }
.netops-head strong { font-size: 24px; letter-spacing: .01em; }
.netops-head .desc { font-size: 12px; opacity: .65; }
.pane-flush { padding: 0; }
.muted { opacity: .65; font-size: 12px; }
.group-head:focus-visible, .netops-cat:focus-visible { outline: 2px solid var(--el-color-primary, #10b981); outline-offset: 2px; }
@media (prefers-reduced-motion: reduce) { .netops-cat { transition: none; } }
@media (max-width: 900px) { .netops-side { width: 184px; } .netops-main { padding: 14px; } .netops-head { flex-direction: column; gap: 4px; } }
</style>