<template>
  <div class="netops">
    <aside class="netops-side">
      <div v-for="g in groups" :key="g.name" class="netops-group" :style="{ '--ico': g.color }">
        <button class="group-head" @click="collapsed[g.name] = !collapsed[g.name]">
          <span class="group-left"><span class="group-ico">{{ g.icon }}</span>{{ g.name }}</span>
          <span class="caret" :class="{ on: !collapsed[g.name] }">▸</span>
        </button>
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
        <div class="netops-head-t">
          <strong>{{ current.label }}</strong>
          <span class="desc">{{ current.desc }}</span>
        </div>
        <div class="netops-head-acts"></div>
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
  { key: 'ping', group: '诊断检测', label: 'Ping 测试', icon: '⇄', desc: '连通性与时延实时探测 · 抖动/丢包统计 · 存活地图 · TCP 握手分析' },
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
// 分组强调色与图标：对齐参考程序侧栏（每组一条左侧色条 + 同色图标）
const GROUP_META: Record<string, { color: string; icon: string }> = {
  '诊断检测': { color: '#2dd4bf', icon: '⌕' },
  '故障检测': { color: '#fbbf24', icon: '⚠' },
  '速度测试': { color: '#fb923c', icon: '⇄' },
  '无线和监控': { color: '#a78bfa', icon: '⌁' },
  '实用工具': { color: '#38bdf8', icon: '⚒' },
  '网络服务': { color: '#34d399', icon: '⛁' },
}
const groups = computed(() => GROUP_ORDER.map(name => ({ name, items: TOOLS.filter(t => t.group === name), ...GROUP_META[name] })))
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
/* 画布与侧栏色板对齐参考程序（深色海军蓝 + 青绿强调；浅色主题同组变量覆盖） */
.netops {
  --nb-bg0: #070b12; --nb-sider: #0c1424; --nb-panel: #111827; --nb-panel2: #162033;
  --nb-line: rgba(94, 234, 212, .14); --nb-line-soft: rgba(148, 163, 184, .12);
  --nb-text: #e8eef9; --nb-muted: #8b9bb4; --nb-item: #cbd5e1;
  --nb-cyan: #2dd4bf; --nb-cyan-dim: rgba(45, 212, 191, .15);
  --nb-grid: rgba(45, 212, 191, .05); --nb-ghost: rgba(255, 255, 255, .03);
  display: flex; height: 100%; min-height: 0; background: var(--nb-bg0); color: var(--nb-text);
}
:root[data-theme='light'] .netops {
  --nb-bg0: #f3f6fb; --nb-sider: #f7fafc; --nb-panel: #ffffff; --nb-panel2: #f8fafc;
  --nb-line: rgba(15, 23, 42, .1); --nb-line-soft: rgba(15, 23, 42, .06);
  --nb-text: #0f172a; --nb-muted: #64748b; --nb-item: #334155;
  --nb-cyan: #0d9488; --nb-cyan-dim: rgba(13, 148, 136, .12);
  --nb-grid: rgba(13, 148, 136, .08); --nb-ghost: rgba(15, 23, 42, .03);
}
.netops-side { width: 224px; border-right: 1px solid var(--nb-line); padding: 10px 8px; overflow-y: auto; flex: 0 0 auto; background: var(--nb-sider); }
.netops-group { margin-bottom: 10px; }
.netops-group + .netops-group { padding-top: 9px; border-top: 1px dashed var(--nb-line); }
.group-head { display: flex; justify-content: space-between; align-items: center; width: 100%; min-height: 32px; padding: 7px 9px; border: 1px solid var(--nb-line-soft); border-radius: 8px; background: var(--nb-ghost); box-shadow: inset 3px 0 0 var(--ico, var(--nb-cyan)); color: var(--nb-item); font-size: 11.5px; font-weight: 700; letter-spacing: .8px; cursor: pointer; transition: background-color .15s ease, border-color .15s ease, color .15s ease; }
.group-head:hover { color: var(--nb-cyan); background: var(--nb-cyan-dim); border-color: var(--nb-line); }
.group-left { display: flex; align-items: center; gap: 7px; min-width: 0; }
.group-ico { flex-shrink: 0; color: var(--ico, var(--nb-cyan)); opacity: .95; }
.caret { opacity: .8; font-size: 13px; line-height: 1; transition: transform .15s; }
.caret.on { transform: rotate(90deg); }
.netops-cat { display: flex; align-items: center; gap: 9px; width: 100%; min-height: 36px; padding: 8px 10px; border: none; border-radius: 8px; background: transparent; box-shadow: inset 2px 0 0 transparent; color: var(--nb-item); text-align: left; cursor: pointer; font-size: 13px; font-weight: 500; transition: background-color .15s ease, color .15s ease; }
.netops-cat:hover { background: var(--nb-cyan-dim); color: var(--nb-text); }
.netops-cat.active { background: var(--nb-cyan-dim); color: var(--nb-text); font-weight: 600; box-shadow: inset 2px 0 0 var(--ico, var(--nb-cyan)); }
.cat-ic { width: 18px; text-align: center; opacity: .92; color: var(--ico, var(--nb-cyan)); }
.cat-label { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.netops-main { flex: 1; min-width: 0; padding: 14px 16px; overflow-y: auto; position: relative; }
.netops-main::before { content: ''; pointer-events: none; position: absolute; inset: 0; background-image: linear-gradient(var(--nb-grid) 1px, transparent 1px), linear-gradient(90deg, var(--nb-grid) 1px, transparent 1px); background-size: 28px 28px; -webkit-mask-image: radial-gradient(ellipse at 30% 20%, #000 20%, transparent 70%); mask-image: radial-gradient(ellipse at 30% 20%, #000 20%, transparent 70%); }
.netops-main > * { position: relative; }
.netops-head { display: flex; align-items: center; gap: 12px; margin-bottom: 12px; min-height: 34px; flex-wrap: wrap; }
.netops-head-t { display: flex; align-items: baseline; gap: 10px; min-width: 0; }
.netops-head strong { font-size: 17px; letter-spacing: .4px; }
.netops-head .desc { font-size: 12px; color: var(--nb-muted); }
.netops-head-acts { margin-left: auto; display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.pane-flush { padding: 0; }
.muted { color: var(--nb-muted); font-size: 12px; }
.group-head:focus-visible, .netops-cat:focus-visible { outline: 2px solid var(--nb-cyan); outline-offset: 2px; }
@media (prefers-reduced-motion: reduce) { .netops-cat, .group-head, .caret { transition: none; } }
@media (max-width: 900px) { .netops-side { width: 184px; } .netops-main { padding: 12px; } .netops-head-t { flex-direction: column; gap: 2px; align-items: flex-start; } .netops-head-acts { margin-left: 0; } }
</style>