<template>
  <div class="tb">
    <header class="tb-header">
      <span class="tb-sub">监控 · 供电 · 无线覆盖 · 网段规划 · 网络换算 · 命令大全　← 左侧选择工具</span>
      <p v-if="exportErr" class="tb-export-err" role="alert">{{ exportErr }}</p>
    </header>

    <div class="tb-body">
      <!-- 左侧导航 -->
      <aside class="tb-nav">
        <div v-for="g in groups" :key="g.id" class="tb-group">
          <div class="tb-g-title">{{ g.label }}</div>
          <button v-for="t in g.tools" :key="t.id" type="button" class="tb-nav-item" :class="{ on: mode === 'calc' && toolId === t.id && groupId === g.id }" @click="pickTool(g.id, t.id)">{{ t.title }}</button>
        </div>
        <div class="tb-group">
          <div class="tb-g-title">命令大全</div>
          <button type="button" class="tb-nav-item" :class="{ on: mode === 'cmds' }" @click="mode = 'cmds'">常用命令大全</button>
        </div>
        <div class="tb-group">
          <div class="tb-g-title">系统管理台</div>
          <button type="button" class="tb-nav-item" :class="{ on: mode === 'sys' }" @click="mode = 'sys'">常用系统管理台</button>
        </div>
      </aside>

      <!-- 工程计算 -->
      <section v-if="mode === 'calc'" class="tb-content">
        <div class="tb-calc-hd">
          <div>
            <h2>{{ tool.title }}</h2>
            <p>{{ tool.desc }}</p>
          </div>
          <button type="button" class="tb-btn" @click="exportCalc">导出</button>
        </div>
        <div class="tb-calc-main">
          <div class="tb-params">
            <div class="tb-box-title">参数</div>
            <label v-for="f in tool.fields" :key="f.key" class="tb-field">
              <span>{{ f.label }}</span>
              <select v-if="f.type === 'select'" v-model="params[f.key]" class="tb-inp">
                <option v-for="o in f.options" :key="o" :value="o">{{ o }}</option>
              </select>
              <input v-else v-model="params[f.key]" class="tb-inp" />
            </label>
            <div v-if="metrics.length" class="tb-mini-metrics">
              <div v-for="m in metrics" :key="m.key" class="tb-mm">
                <div class="tb-mm-row"><span>{{ m.label }}</span><b :style="{ color: m.color }">{{ fmtNum(m.value) }} {{ m.unit }}</b></div>
                <div class="tb-bar"><i :style="{ width: pct(m) + '%', background: m.color }"></i></div>
              </div>
            </div>
          </div>
          <div class="tb-result-box">
            <div class="tb-box-title">计算结果</div>
            <pre>{{ resultText }}</pre>
          </div>
        </div>
      </section>

      <!-- 命令大全 -->
      <section v-else-if="mode === 'cmds'" class="tb-content">
        <div class="tb-cmd-top">
          <label class="tb-search"><span>搜索</span>
            <input v-model="search" class="tb-inp" placeholder="跨分类检索命令 / 说明关键字…" />
          </label>
          <button type="button" class="tb-btn" @click="copyCmds">{{ copied ? '已复制' : '复制' }}</button>
          <button type="button" class="tb-btn" @click="exportCmds">导出</button>
        </div>
        <div class="tb-cmd-main">
          <div class="tb-cmd-cats">
            <div class="tb-box-title">分类</div>
            <button v-for="c in catNames" :key="c" type="button" class="tb-cat-item" :class="{ on: cat === c && !search }" @click="cat = c; search = ''">{{ c }}</button>
          </div>
          <div class="tb-cmd-out">
            <div class="tb-box-title">命令</div>
            <pre>{{ cmdText }}</pre>
          </div>
        </div>
      </section>

      <!-- 系统管理台 -->
      <section v-else class="tb-content">
        <div class="tb-calc-hd">
          <div>
            <h2>常用系统管理台</h2>
            <p>一键打开 Windows 管理控制台（由后端白名单启动）</p>
          </div>
        </div>
        <div class="tb-sys-wrap">
          <div class="tb-sys-grid">
            <button v-for="t in sysTools" :key="t.key" type="button" class="tb-sys-card" @click="openSys(t.key)">
              <b>{{ t.label }}</b>
              <span>{{ t.hint }}</span>
            </button>
          </div>
          <p v-if="msg" class="tb-msg" :class="{ err: msgErr }" role="status">{{ msg }}</p>
          <p v-else class="tb-msg">点击卡片打开对应系统工具</p>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NetopsOpenSystemTool } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'

// ── 工程计算工具（与原始组件一致的参数 / 计算 / 指标） ──
type Field = { key: string; label: string; type?: 'select'; default: string; options?: string[] }
type Metric = { key: string; label: string; value: number; max: number; unit: string; color: string }
type Tool = { id: string; title: string; desc: string; fields: Field[]; compute: (t: Record<string, string>) => string; metrics: (t: Record<string, string>) => Metric[] }
const num = (v: any, d = 0) => { const n = Number(v); return Number.isFinite(n) ? n : d }
const M = (key: string, label: string, value: number, max: number, unit: string, color: string): Metric => ({ key, label, value, max: Math.max(max, 1e-9), unit, color })
const TEAL = '#0d9488', BLUE = '#0284c7', ORANGE = '#ea580c', AMBER = '#d97706', ROSE = '#e11d48', PURPLE = '#7c3aed', SLATE = '#64748b'
function parseIp(t: string): number[] | null {
  const s = t.trim()
  if (/^\d+$/.test(s)) { const e = Number(s) >>> 0; return [e >>> 24 & 255, e >>> 16 & 255, e >>> 8 & 255, e & 255] }
  const a = s.split('.').map(x => Number(x))
  return a.length !== 4 || a.some(x => !Number.isFinite(x) || x < 0 || x > 255) ? null : a
}
const RES_MAP: Record<string, number> = { '720P/100万': 2, '1080P/200万': 4, '300万': 6, '400万': 8, '500万': 12, '600万': 14, '800万/4K': 16 }
const ENC_MAP: Record<string, number> = { 'H.264': 1, 'H.265 (省~50%)': .5, '智能编码 (省~60%)': .4 }
const SENSOR_MAP: Record<string, number> = { '1/3"': 4.8, '1/2.8"': 5, '1/2.7"': 5.4, '1/2.5"': 5.8, '1/2"': 6.4, '1/1.8"': 7.2 }
const POE_MAP: Record<string, [number, number]> = { '802.3af (Type1,15.4W)': [15.4, 12.95], '802.3at (Type2,30W)': [30, 25.5], '802.3bt (Type3,60W)': [60, 51], '802.3bt (Type4,90W)': [90, 71.3] }
const FIBER_MAP: Record<string, number> = { '单模 1310nm (0.35dB/km)': .35, '单模 1550nm (0.22dB/km)': .22, '多模 850nm (3.5dB/km)': 3.5, '多模 1300nm (1.5dB/km)': 1.5 }
const CAT_MAP: Record<string, [number, number]> = { '超五类 Cat5e': [24, 0], '六类 Cat6': [21.3, 55], '超六类 Cat6a': [20.9, 100], '七类 Cat7': [20.8, 100] }
const UNIT_MAP: Record<string, number> = { MB: 1e6, GB: 1e9, TB: 1e12 }
const DATA_MAP: Record<string, number> = { bit: 1, Byte: 8, KB: 8e3, MB: 8e6, GB: 8e9, TB: 8e12, Kbit: 1e3, Mbit: 1e6, Gbit: 1e9 }
const RADIX_MAP: Record<string, number> = { 十进制: 10, 十六进制: 16, 二进制: 2, 八进制: 8 }
const ipStr = (n: number) => [24, 16, 8, 0].map(b => n >>> b & 255).join('.')

const groups: { id: string; label: string; tools: Tool[] }[] = [
  {
    id: 'cctv', label: '监控计算', tools: [
      {
        id: 'cctv_storage', title: '码流 · 带宽 · 存储', desc: '预估 NVR 带宽与硬盘容量',
        fields: [
          { key: 'res', label: '分辨率', type: 'select', default: '1080P/200万', options: ['720P/100万', '1080P/200万', '300万', '400万', '500万', '600万', '800万/4K'] },
          { key: 'enc', label: '编码方式', type: 'select', default: 'H.265 (省~50%)', options: ['H.264', 'H.265 (省~50%)', '智能编码 (省~60%)'] },
          { key: 'ch', label: '通道数(路)', default: '16' }, { key: 'hr', label: '每天录像(h)', default: '24' }, { key: 'days', label: '保存天数', default: '30' },
        ],
        compute: t => {
          const e = (RES_MAP[t.res] || 4) * (ENC_MAP[t.enc] || 1), n = num(t.ch, 16), o = num(t.hr, 24), i = num(t.days, 30)
          const c = e / 8 * 3600 / 1024, d = c * o * i * n
          return [`单路码率：${e.toFixed(1)} Mbps  (含编码折算)`, `总带宽(NVR接入)：${(e * n).toFixed(1)} Mbps`, '--------------------------------', `单路每小时：${c.toFixed(2)} GB`, `单路每天(${o}h)：${(c * o).toFixed(2)} GB`, '--------------------------------', `总存储需求：${d.toFixed(0)} GB ≈ ${(d / 1024).toFixed(2)} TB`, '', '说明：CBR 估算；实际受场景动静、帧率、', '      编码档位影响，建议再留 10~20% 余量。'].join('\n')
        },
        metrics: t => {
          const e = (RES_MAP[t.res] || 4) * (ENC_MAP[t.enc] || 1), n = num(t.ch, 16)
          const o = e / 8 * 3600 / 1024 * num(t.hr, 24) * num(t.days, 30) * n / 1024
          return [M('br', '单路码率', e, 20, 'Mbps', TEAL), M('bw', '总带宽', e * n, Math.max(200, e * n), 'Mbps', BLUE), M('tb', '总存储', o, Math.max(8, o), 'TB', ORANGE), M('ch', '通道', n, Math.max(32, n), '路', AMBER)]
        },
      },
      {
        id: 'lens', title: '镜头焦距 · 视场角', desc: '算焦距/视场，或按目标宽度反推焦距',
        fields: [
          { key: 'sensor', label: '传感器尺寸', type: 'select', default: '1/2.8"', options: ['1/3"', '1/2.8"', '1/2.7"', '1/2.5"', '1/2"', '1/1.8"'] },
          { key: 'dist', label: '监控距离(m)', default: '20' }, { key: 'focal', label: '焦距(mm)', default: '4' }, { key: 'tw', label: '目标宽度(m)', default: '6' },
        ],
        compute: t => {
          const a = SENSOR_MAP[t.sensor] || 5, e = num(t.dist), n = num(t.focal), o = num(t.tw), i: string[] = []
          if (n > 0 && e > 0) {
            const c = a * e / n, d = 2 * Math.atan(a / (2 * n)) * 180 / Math.PI
            i.push(`焦距 ${n}mm @ ${e}m：`, `  水平视场宽度：约 ${c.toFixed(1)} m`, `  水平视场角：约 ${d.toFixed(1)}°`, '')
          }
          if (o > 0 && e > 0) i.push(`覆盖 ${o}m 宽 @ ${e}m：`, `  建议焦距：约 ${(a * e / o).toFixed(1)} mm`, '')
          i.push('说明：基于传感器水平尺寸估算；', '      焦距越大视野越窄、看得越远。')
          return i.join('\n')
        },
        metrics: t => {
          const a = SENSOR_MAP[t.sensor] || 5, e = num(t.dist, 20), n = num(t.focal, 4)
          const o = n > 0 ? a * e / n : 0, i = n > 0 ? 2 * Math.atan(a / (2 * n)) * 180 / Math.PI : 0
          const c = num(t.tw) > 0 && e > 0 ? a * e / num(t.tw) : 0
          return [M('cover', '视场宽', o, Math.max(20, o), 'm', TEAL), M('fov', '视场角', i, 180, '°', BLUE), M('focal', '焦距', n, Math.max(12, n), 'mm', ORANGE), M('need', '建议焦距', c, Math.max(12, c), 'mm', AMBER)]
        },
      },
      {
        id: 'dori', title: 'DORI 识别距离', desc: '按像素密度估算侦测/观察/辨认/识别距离',
        fields: [
          { key: 'hpix', label: '水平分辨率(px)', default: '1920' },
          { key: 'sensor', label: '传感器尺寸', type: 'select', default: '1/2.8"', options: ['1/3"', '1/2.8"', '1/2.7"', '1/2.5"', '1/2"', '1/1.8"'] },
          { key: 'focal', label: '焦距(mm)', default: '4' },
        ],
        compute: t => {
          const a = num(t.hpix, 1920), e = SENSOR_MAP[t.sensor] || 5, n = num(t.focal, 4)
          if (n <= 0 || e <= 0 || a <= 0) return '请输入有效的水平像素/焦距。'
          const o: [string, number][] = [['识别 Identify (250px/m)', 250], ['辨认 Recognize (125px/m)', 125], ['观察 Observe (63px/m)', 63], ['侦测 Detect (25px/m)', 25]]
          return [`水平像素 ${a}px，焦距 ${n}mm`, '--------------------------------', ...o.map(([i, c]) => `${i}: ≤ ${(a * n / (e * c)).toFixed(1)} m`), '', '依据 EN 62676-4 (DORI) 像素密度标准估算，', '距离越近像素密度越高、越能看清细节。'].join('\n')
        },
        metrics: t => {
          const a = num(t.hpix, 1920), e = SENSOR_MAP[t.sensor] || 5, n = num(t.focal, 4)
          const o = (c: number) => n > 0 ? a * n / (e * c) : 0, i = o(25)
          return [M('id', '识别', o(250), Math.max(50, i), 'm', ROSE), M('re', '辨认', o(125), Math.max(50, i), 'm', ORANGE), M('ob', '观察', o(63), Math.max(50, i), 'm', AMBER), M('de', '侦测', i, Math.max(50, i), 'm', TEAL)]
        },
      },
      {
        id: 'disk_days', title: '硬盘可录天数', desc: '已知硬盘容量，反推能录多少天',
        fields: [
          { key: 'disk', label: '硬盘总容量(TB)', default: '8' }, { key: 'br', label: '单路码率(Mbps)', default: '4' },
          { key: 'ch', label: '通道数(路)', default: '16' }, { key: 'hr', label: '每天录像(h)', default: '24' },
        ],
        compute: t => {
          const s = num(t.disk), a = num(t.br, 4), e = num(t.ch, 16), n = num(t.hr, 24)
          if (a <= 0 || e <= 0 || n <= 0) return '请输入有效的码率/通道/时长。'
          const o = s * 1024, i = a / 8 * 3600 / 1024 * n, c = i * e, d = c ? o / c : 0
          return [`硬盘总容量：${s} TB (${o.toFixed(0)} GB)`, `每路每天：${i.toFixed(2)} GB`, `全部通道每天：${c.toFixed(1)} GB`, '------------------------------', `可连续录像：约 ${d.toFixed(1)} 天 (${(d / 30).toFixed(1)} 个月)`, '', '说明：按满负荷 CBR 估算，实际通常更久。'].join('\n')
        },
        metrics: t => {
          const s = num(t.disk), a = num(t.br, 4) / 8 * 3600 / 1024 * num(t.hr, 24) * num(t.ch, 16)
          const e = a > 0 ? s * 1024 / a : 0
          return [M('disk', '容量', s, Math.max(16, s), 'TB', BLUE), M('day', '日耗', a, Math.max(100, a), 'GB', ORANGE), M('days', '可录', e, Math.max(90, e), '天', TEAL), M('mo', '约月', e / 30, Math.max(6, e / 30), '月', AMBER)]
        },
      },
    ],
  },
  {
    id: 'power', label: '供电 / 机房', tools: [
      {
        id: 'poe', title: 'PoE 功耗预算', desc: '校验受电与推荐交换机供电预算',
        fields: [
          { key: 'std', label: 'PoE 标准', type: 'select', default: '802.3at (Type2,30W)', options: ['802.3af (Type1,15.4W)', '802.3at (Type2,30W)', '802.3bt (Type3,60W)', '802.3bt (Type4,90W)'] },
          { key: 'n', label: '受电设备数量', default: '8' }, { key: 'p', label: '单台功耗(W)', default: '12' },
        ],
        compute: t => {
          const [a, e] = POE_MAP[t.std] || [30, 25.5], n = num(t.n, 8), o = num(t.p, 12)
          const i = n * o, c = i / .85 * 1.1
          return [`PoE 标准：${t.std}`, `  单端口供电上限(PSE)：${a} W`, `  受电设备可用上限(PD)：${e} W`, '--------------------------------', `设备：${n} 台 × ${o}W = ${i.toFixed(1)} W`, o > e ? `单台 ${o}W 超过该标准 PD 上限 ${e}W，请选更高标准` : '单台功耗在该标准允许范围内', '', `建议交换机 PoE 总预算 ≥ ${c.toFixed(0)} W`, '  （已计入约 15% 线损 + 10% 余量）', '', '提示：整机 PoE 预算通常 < 端口数×单端口上限，', '      选型以交换机「PoE 总功率」为准。'].join('\n')
        },
        metrics: t => {
          const [, a] = POE_MAP[t.std] || [30, 25.5], e = num(t.n, 8), n = num(t.p, 12)
          const o = e * n, i = o / .85 * 1.1
          return [M('total', '总功耗', o, Math.max(i, o), 'W', ORANGE), M('rec', '建议预算', i, Math.max(300, i), 'W', TEAL), M('p', '单台', n, a, 'W', n > a ? ROSE : BLUE), M('n', '台数', e, Math.max(24, e), '台', AMBER)]
        },
      },
      {
        id: 'ups', title: 'UPS 续航估算', desc: '按负载与电池估算后备时间',
        fields: [
          { key: 'load', label: '负载功率(W)', default: '500' },
          { key: 'volt', label: '电池电压(V)', type: 'select', default: '12', options: ['12', '24', '48', '240'] },
          { key: 'ah', label: '单组容量(Ah)', default: '9' }, { key: 'n', label: '电池组数', default: '2' }, { key: 'eff', label: '逆变效率(%)', default: '90' },
        ],
        compute: t => {
          const s = num(t.load, 500)
          if (s <= 0) return '请输入负载功率。'
          const a = num(t.volt, 12) * num(t.ah, 9) * num(t.n, 2) * .8 * (num(t.eff, 90) / 100), e = a / s
          return [`负载功率：${s} W (≈ ${(s / .8).toFixed(0)} VA)`, `电池组：${t.volt}V × ${t.ah}Ah × ${t.n} 组`, '------------------------------', `可用电量：${a.toFixed(0)} Wh (放电深度80%, 效率${num(t.eff, 90)}%)`, `预计续航：约 ${(e * 60).toFixed(0)} 分钟 (${e.toFixed(2)} 小时)`, '', '说明：估算值；实际受电池老化、温度、', '      放电倍率(Peukert)影响，选型留余量。'].join('\n')
        },
        metrics: t => {
          const s = num(t.load, 500), a = num(t.volt, 12) * num(t.ah, 9) * num(t.n, 2) * .8 * (num(t.eff, 90) / 100)
          const e = s > 0 ? a / s * 60 : 0
          return [M('wh', '电量', a, Math.max(2000, a), 'Wh', BLUE), M('min', '续航', e, Math.max(120, e), '分', TEAL), M('load', '负载', s, Math.max(1000, s), 'W', ORANGE), M('va', '约 VA', s / .8, Math.max(1250, s / .8), 'VA', AMBER)]
        },
      },
      {
        id: 'rack', title: '机柜功耗 · 散热', desc: '估算发热量、制冷需求与 U 位占用',
        fields: [
          { key: 'w', label: '设备总功率(W)', default: '2000' }, { key: 'totalu', label: '机柜总U', default: '42' }, { key: 'usedu', label: '已占用U', default: '20' },
        ],
        compute: t => {
          const s = num(t.w, 2000), a = num(t.totalu, 42), e = num(t.usedu, 20)
          const n = s * 3.412, o = s * 1.2, i = a ? e / a * 100 : 0
          return [`设备总功率：${s} W (${(s / 1000).toFixed(2)} kW)`, '------------------------------', `发热量：${n.toFixed(0)} BTU/h`, `建议制冷量：≥ ${o.toFixed(0)} W (${(o / 1000).toFixed(2)} kW)`, '------------------------------', `机柜 U 位：${e}/${a} U，占用 ${i.toFixed(0)}%`, `剩余：${Math.max(a - e, 0)} U`, '', '说明：1W≈3.412BTU/h；制冷含 20% 余量。'].join('\n')
        },
        metrics: t => {
          const s = num(t.w, 2000), a = num(t.totalu, 42), e = num(t.usedu, 20)
          return [M('w', '功率', s, Math.max(5000, s), 'W', ORANGE), M('cool', '制冷', s * 1.2, Math.max(6000, s * 1.2), 'W', BLUE), M('u', '占用U', e, Math.max(a, e), 'U', TEAL), M('util', '占用率', a ? e / a * 100 : 0, 100, '%', AMBER)]
        },
      },
      {
        id: 'dcdrop', title: '直流供电压降', desc: '12/24/48V 摄像头等直流供电线损估算',
        fields: [
          { key: 'volt', label: '电压(V)', type: 'select', default: '12', options: ['12', '24', '48'] },
          { key: 'cur', label: '负载电流(A)', default: '2' },
          { key: 'area', label: '线径(mm²)', type: 'select', default: '0.75', options: ['0.5', '0.75', '1.0', '1.5', '2.5', '4.0'] },
          { key: 'dist', label: '单程距离(m)', default: '30' },
        ],
        compute: t => {
          const s = num(t.volt, 12), a = num(t.cur, 2), e = num(t.area, .75), n = num(t.dist, 30)
          if (e <= 0 || s <= 0) return '请输入有效的线径/电压。'
          const o = .0175 * 2 * n / e, i = a * o, c = s - i, d = i / s * 100
          const b = d > 10 ? '压降过大(>10%)，加粗线径/缩短距离/就近供电' : d > 5 ? '压降偏大(>5%)，建议优化' : '压降在合理范围'
          return [`供电电压：${s} V，负载电流：${a} A`, `线径：${e} mm²，单程：${n} m`, '------------------------------', `回路电阻：${o.toFixed(3)} Ω`, `线路压降：${i.toFixed(2)} V (${d.toFixed(1)}%)`, `末端电压：${c.toFixed(2)} V`, b].join('\n')
        },
        metrics: t => {
          const s = num(t.volt, 12), a = num(t.cur, 2), e = num(t.area, .75), n = num(t.dist, 30)
          const o = e > 0 ? .0175 * 2 * n / e : 0, i = a * o, c = s > 0 ? i / s * 100 : 0
          return [M('drop', '压降', i, Math.max(s * .2, i), 'V', c > 5 ? ROSE : TEAL), M('pct', '压降%', c, 20, '%', c > 5 ? ORANGE : BLUE), M('end', '末端', s - i, s, 'V', AMBER), M('r', '电阻', o, Math.max(1, o), 'Ω', SLATE)]
        },
      },
    ],
  },
  {
    id: 'wireless', label: '无线 / 覆盖', tools: [
      {
        id: 'ap_plan', title: 'AP 覆盖 · 带机量估算', desc: '按面积、终端数、并发率估算 AP 数量与回传带宽',
        fields: [
          { key: 'area', label: '覆盖面积(m²)', default: '800' }, { key: 'users', label: '终端总数', default: '120' },
          { key: 'concurrency', label: '并发率(%)', default: '60' }, { key: 'coverage', label: '单 AP 覆盖(m²)', default: '150' },
          { key: 'clients', label: '单 AP 建议带机', default: '30' }, { key: 'perUser', label: '人均带宽(Mbps)', default: '8' },
        ],
        compute: t => {
          const s = num(t.area, 800), a = num(t.users, 120), e = Math.min(100, Math.max(1, num(t.concurrency, 60))) / 100
          const n = Math.max(20, num(t.coverage, 150)), o = Math.max(5, num(t.clients, 30)), i = Math.max(.5, num(t.perUser, 8))
          if (s <= 0 || a <= 0) return '请输入有效的面积和终端数。'
          const c = Math.ceil(s / n), d = Math.ceil(a * e), b = Math.ceil(d / o), h = Math.max(1, c, b), w = d / h, P = w * i, k = d * i
          return [`覆盖需求：${c} 台（${s} m² ÷ ${n} m²/AP）`, `带机需求：${b} 台（并发 ${d} 人 ÷ ${o} 人/AP）`, '--------------------------------', `建议 AP 数量：${h} 台`, `单 AP 平均并发：${w.toFixed(1)} 人`, `单 AP 回传建议：${P.toFixed(0)} Mbps`, `整网无线回传：${k.toFixed(0)} Mbps`, '', '信道建议：', '  2.4G：1 / 6 / 11 三信道复用', '  5G：36/40/44/48/149/153/157/161 复用', '', '说明：办公/会议优先 5G；高密场景按 20~25 人/AP，', '      隔墙多、AP 功率低时需现场勘测并增加 AP。', '      回传按人均带宽估算，实际需给上行留 30% 余量。'].join('\n')
        },
        metrics: t => {
          const s = num(t.area, 800), a = num(t.users, 120), e = Math.min(100, Math.max(1, num(t.concurrency, 60))) / 100
          const n = Math.max(20, num(t.coverage, 150)), o = Math.max(5, num(t.clients, 30)), i = Math.max(.5, num(t.perUser, 8))
          const c = s > 0 ? Math.ceil(s / n) : 0, d = Math.ceil(a * e), b = o > 0 ? Math.ceil(d / o) : 0, h = Math.max(1, c, b)
          return [M('ap', 'AP 数量', h, Math.max(8, h), '台', TEAL), M('cover', '覆盖需求', c, Math.max(8, c), '台', BLUE), M('cap', '带机需求', b, Math.max(8, b), '台', ORANGE), M('users', '并发终端', d, Math.max(100, d), '人', AMBER), M('bw', '回传带宽', d * i, Math.max(500, d * i), 'Mbps', PURPLE)]
        },
      },
    ],
  },
  {
    id: 'fiber', label: '光纤 / 线缆', tools: [
      {
        id: 'optical', title: '光功率预算', desc: '链路损耗与富余度估算',
        fields: [
          { key: 'tx', label: '发射功率 Tx(dBm)', default: '-3' }, { key: 'rx', label: '接收灵敏度 Rx(dBm)', default: '-23' },
          { key: 'dist', label: '距离(km)', default: '10' }, { key: 'conn', label: '连接器数量', default: '2' }, { key: 'splice', label: '熔接点数量', default: '2' },
          { key: 'fiber', label: '光纤类型', type: 'select', default: '单模 1310nm (0.35dB/km)', options: ['单模 1310nm (0.35dB/km)', '单模 1550nm (0.22dB/km)', '多模 850nm (3.5dB/km)', '多模 1300nm (1.5dB/km)'] },
        ],
        compute: t => {
          const a = num(t.tx, -3), e = num(t.rx, -23), n = num(t.dist, 10), o = num(t.conn, 2), i = num(t.splice, 2), c = FIBER_MAP[t.fiber] || .35
          const d = c * n, b = o * .5, h = i * .1, w = d + b + h, P = a - e, k = P - w
          const m = k >= 3 ? '富余充足，链路可正常工作' : k >= 0 ? '富余偏低(<3dB)，建议留更多余量' : '预算不足，缩短距离或换模块'
          return [`链路总预算(Tx-Rx)：${P.toFixed(1)} dB`, '--------------------------------', `光纤损耗：${d.toFixed(2)} dB  (${c}×${n}km)`, `连接器损耗：${b.toFixed(2)} dB  (${o}×0.5)`, `熔接损耗：${h.toFixed(2)} dB  (${i}×0.1)`, `总损耗：${w.toFixed(2)} dB`, '--------------------------------', `链路富余度：${k.toFixed(2)} dB`, m, '', '常见光模块参考：', '千兆多模 SX 850nm ~550m | 万兆多模 SR 850nm ~300m', '千兆单模 LX 1310nm ~10km | 万兆单模 LR 1310nm ~10km', '千兆单模 1310nm ~20/40km | 万兆单模 ER 1550nm ~40km', '千兆单模 1550nm ~80km   | 万兆单模 ZR 1550nm ~80km', '单纤 BIDI 注意 Tx/Rx 波长配对。'].join('\n')
        },
        metrics: t => {
          const a = num(t.tx, -3), e = num(t.rx, -23)
          const n = (FIBER_MAP[t.fiber] || .35) * num(t.dist, 10) + num(t.conn, 2) * .5 + num(t.splice, 2) * .1
          const o = a - e, i = o - n
          return [M('budget', '预算', o, Math.max(30, o), 'dB', BLUE), M('loss', '总损耗', n, Math.max(30, n), 'dB', ORANGE), M('margin', '富余', i, Math.max(10, Math.abs(i)), 'dB', i >= 3 ? TEAL : ROSE), M('dist', '距离', num(t.dist, 10), Math.max(40, num(t.dist, 10)), 'km', AMBER)]
        },
      },
      {
        id: 'cable', title: '网线衰减 / 传输能力', desc: '估算插入损耗与千兆/万兆可达性',
        fields: [
          { key: 'cat', label: '线缆类别', type: 'select', default: '六类 Cat6', options: ['超五类 Cat5e', '六类 Cat6', '超六类 Cat6a', '七类 Cat7'] },
          { key: 'len', label: '线缆长度(m)', default: '50' },
        ],
        compute: t => {
          const [a, e] = CAT_MAP[t.cat] || [21.3, 55], n = num(t.len, 50), o = a * n / 100
          const i = [`线缆类别：${t.cat}`, `线缆长度：${n.toFixed(0)} m`, '--------------------------------', `估算插入损耗(@100MHz)：${o.toFixed(1)} dB`, '标准布线最大长度：100m（永久链路建议≤90m）', '']
          if (n <= 0) i.push('请输入有效长度。')
          else if (n <= 100) {
            i.push('长度在标准范围内', '  • 千兆(1000BASE-T)：支持(≤100m)')
            if (e >= n) i.push(`  • 万兆(10GBASE-T)：支持(该类≤${e}m)`)
            else if (e > 0) i.push(`  • 万兆：超出该类10G距离(${e}m)，建议缩短/升级`)
            else i.push('  • 万兆：该类不支持，建议 Cat6a 以上')
          } else i.push('超过 100m 标准限值', '  • 建议加交换机/中继，或改光纤')
          i.push('', '说明：插损为线性近似工程估算，以现场认证为准。')
          return i.join('\n')
        },
        metrics: t => {
          const [a, e] = CAT_MAP[t.cat] || [21.3, 55], n = num(t.len, 50)
          return [M('len', '长度', n, 100, 'm', n > 100 ? ROSE : TEAL), M('atten', '插损', a * n / 100, 30, 'dB', ORANGE), M('g1', '千兆', n <= 100 ? 100 : 0, 100, '%', BLUE), M('g10', '万兆', e > 0 && n <= e ? 100 : 0, 100, '%', AMBER)]
        },
      },
      {
        id: 'wiring', title: 'T568A/B 线序速查', desc: '网线水晶头/模块打线线序与交叉线做法',
        fields: [{ key: 'std', label: '线序标准', type: 'select', default: 'T568B', options: ['T568B', 'T568A'] }],
        compute: t => {
          const s = ['橙白', '橙', '绿白', '蓝', '蓝白', '绿', '棕白', '棕'], a = ['绿白', '绿', '橙白', '蓝', '蓝白', '橙', '棕白', '棕']
          const e = t.std === 'T568A' ? a : s
          return [`${t.std} 线序（面对水晶头铜片，从左到右）：`, '', ...e.map((n, o) => `  ${o + 1}  ${n}`), '', '口诀（T568B）：橙白橙、绿白蓝、蓝白绿、棕白棕', '交叉线：一端 T568A，另一端 T568B（现代设备 Auto-MDIX 可直通）。', '千兆必须 8 芯全接；百兆可只用 1/2/3/6。'].join('\n')
        },
        metrics: () => [],
      },
    ],
  },
  {
    id: 'net', label: '网络换算', tools: [
      {
        id: 'ipconv', title: 'IP 地址转换', desc: '点分十进制 ↔ 整数/十六进制/二进制',
        fields: [{ key: 'ip', label: 'IP 或整数', default: '192.168.1.10' }],
        compute: t => {
          const s = parseIp(t.ip)
          if (!s) return '无效输入，请检查格式。'
          const a = (s[0] << 24 | s[1] << 16 | s[2] << 8 | s[3]) >>> 0, e = s.join('.')
          const n = s.map(h => h.toString(2).padStart(8, '0')).join('.'), o = s.map(h => h.toString(16).toUpperCase().padStart(2, '0')).join('.')
          const i = s[0], c = i < 128 ? 'A' : i < 192 ? 'B' : i < 224 ? 'C' : i < 240 ? 'D(组播)' : 'E(保留)'
          const d = s[0] === 10 || s[0] === 172 && s[1] >= 16 && s[1] <= 31 || s[0] === 192 && s[1] === 168, b = s[0] === 127
          return [`点分十进制：${e}`, `整数(十进制)：${a}`, `十六进制：0x${a.toString(16).toUpperCase().padStart(8, '0')}  (${o})`, `二进制：${n}`, '----------------------------------', `传统分类：${c} 类`, `类型：${b ? '回环地址' : d ? '私有地址' : '公网地址'}`].join('\n')
        },
        metrics: t => {
          const s = parseIp(t.ip) || [0, 0, 0, 0]
          return [M('a', 'A', s[0], 255, '', TEAL), M('b', 'B', s[1], 255, '', BLUE), M('c', 'C', s[2], 255, '', ORANGE), M('d', 'D', s[3], 255, '', AMBER)]
        },
      },
      {
        id: 'cidr', title: '子网掩码速查', desc: 'CIDR /8~/32 速查表',
        fields: [{ key: 'prefix', label: '定位前缀', type: 'select', default: '/24', options: Array.from({ length: 25 }, (_, i) => `/${i + 8}`) }],
        compute: t => {
          const s = Number((t.prefix || '/24').replace('/', ''))
          const a = ['CIDR  子网掩码            可用主机数    总地址数', '-'.repeat(52)]
          for (let e = 8; e <= 32; e++) {
            const n = e === 0 ? 0 : (4294967295 << (32 - e)) >>> 0, o = [24, 16, 8, 0].map(b => n >>> b & 255).join('.')
            const i = 2 ** (32 - e)
            let c = 0
            if (e <= 30) c = Math.max(i - 2, 0); else if (e === 31) c = 2; else c = 1
            const d = e === s ? ' ◀' : ''
            a.push(`/${String(e).padEnd(3)}  ${o.padEnd(18)} ${String(c).padEnd(12)} ${i}${d}`)
          }
          a.push('', '记忆：/24=256(254可用)  /25=128  /26=64  /27=32', '      /28=16  /29=8  /30=4(2可用, 点对点)')
          return a.join('\n')
        },
        metrics: t => {
          const s = Number((t.prefix || '/24').replace('/', '')) || 24, a = 2 ** (32 - s)
          const e = s <= 30 ? Math.max(a - 2, 0) : s === 31 ? 2 : 1
          return [M('p', '前缀', s, 32, '', TEAL), M('host', '主机位', 32 - s, 24, '', BLUE), M('usable', '可用', e, Math.max(e, 1), '', ORANGE), M('total', '总数', a, Math.max(a, 1), '', AMBER)]
        },
      },
      {
        id: 'ip_plan', title: '网段规划 · 子网拆分', desc: '按 CIDR 计算可用范围，并按数量拆分子网',
        fields: [
          { key: 'cidr', label: 'CIDR', default: '192.168.10.0/24' },
          { key: 'split', label: '拆分子网数', type: 'select', default: '4', options: ['1', '2', '4', '8', '16', '32', '64', '128', '256'] },
        ],
        compute: t => {
          const s = (t.cidr || '').trim(), [a, e] = s.split('/'), n = parseIp(a || ''), o = Number(e)
          if (!n || !Number.isInteger(o) || o < 0 || o > 32) return '无效 CIDR，请输入如 192.168.10.0/24。'
          const i = (n[0] << 24 | n[1] << 16 | n[2] << 8 | n[3]) >>> 0, c = o === 0 ? 0 : (4294967295 << (32 - o)) >>> 0
          const d = (i & c) >>> 0, b = 2 ** (32 - o), h = (d + b - 1) >>> 0
          const w = o <= 30 ? Math.max(b - 2, 0) : o === 31 ? 2 : 1
          const P = o <= 30 ? (d + 1) >>> 0 : d, k = o <= 30 ? (h - 1) >>> 0 : h
          const B = Number(t.split || '1'), V = Math.round(Math.log2(Math.max(1, B))), A = o + V
          const v = [`网段：${ipStr(d)}/${o}`, `掩码：${ipStr(c)}`, `可用范围：${ipStr(P)} ~ ${ipStr(k)}`, `广播地址：${ipStr(h)}`, `可用主机：${w.toLocaleString()} 个`, '']
          if (A > 32) { v.push(`无法拆分为 ${B} 个子网：前缀将超过 /32。`); return v.join('\n') }
          const R = 2 ** (32 - A), T = Math.min(B, 16)
          v.push(`拆分为 ${B} 个子网（/${A}）：`)
          for (let m = 0; m < T; m++) {
            const f = (d + m * R) >>> 0, p = (f + R - 1) >>> 0
            const g = A <= 30 ? (f + 1) >>> 0 : f, S = A <= 30 ? (f + 1) >>> 0 : f, L = A <= 30 ? (p - 1) >>> 0 : p
            v.push(`${String(m + 1).padStart(3)}. ${ipStr(f)}/${A}  网关 ${ipStr(g)}  范围 ${ipStr(S)} ~ ${ipStr(L)}`)
          }
          if (B > T) v.push(`…… 其余 ${B - T} 个子网按同样步长顺延`)
          v.push('', '说明：规划前确认地址段未被占用；网关默认取子网第一个可用地址。')
          return v.join('\n')
        },
        metrics: t => {
          const s = (t.cidr || '').trim(), [a, e] = s.split('/'), n = parseIp(a || ''), o = Number(e)
          if (!n || !Number.isInteger(o) || o < 0 || o > 32) return []
          const i = 2 ** (32 - o), c = o <= 30 ? Math.max(i - 2, 0) : o === 31 ? 2 : 1
          const d = Math.max(1, Number(t.split || '1')), b = Math.round(Math.log2(d))
          const h = o + b <= 32 ? 2 ** (32 - (o + b)) : 0
          return [M('prefix', '前缀', o, 32, '', TEAL), M('usable', '可用主机', c, Math.max(c, 1), '', BLUE), M('split', '子网数', d, Math.max(256, d), '', ORANGE), M('per', '每子网地址', h, Math.max(h, 1), '', AMBER)]
        },
      },
      {
        id: 'bwtime', title: '带宽 · 下载时间', desc: '按文件大小与带宽估算传输耗时',
        fields: [
          { key: 'size', label: '文件大小', default: '10' },
          { key: 'unit', label: '单位', type: 'select', default: 'GB', options: ['MB', 'GB', 'TB'] },
          { key: 'bw', label: '带宽(Mbps)', default: '100' }, { key: 'util', label: '线路利用率(%)', default: '90' },
        ],
        compute: t => {
          const a = num(t.size), e = num(t.bw), n = num(t.util, 90) / 100
          const o = a * (UNIT_MAP[t.unit] || 1e9) * 8, i = e * 1e6 * n
          if (i <= 0 || a <= 0) return '请输入有效的文件大小与带宽。'
          const c = o / i, d = Math.floor(c / 3600), b = Math.floor(c % 3600 / 60), h = c % 60, w: string[] = []
          if (d) w.push(`${d} 小时`)
          if (b) w.push(`${b} 分`)
          w.push(`${h.toFixed(1)} 秒`)
          return [`文件大小：${a} ${t.unit}`, `带宽：${e} Mbps × 利用率 ${(n * 100).toFixed(0)}%`, '------------------------------', `理论下载时间：${w.join(' ')}`, `（合计约 ${c.toFixed(1)} 秒）`, '', '说明：Mbps 为比特/秒，1字节=8比特；', '      实际受协议开销、并发、拥塞影响。'].join('\n')
        },
        metrics: t => {
          const a = num(t.size), e = num(t.util, 90), n = a * (UNIT_MAP[t.unit] || 1e9) * 8
          const o = num(t.bw) * 1e6 * (e / 100), i = o > 0 ? n / o : 0
          return [M('bw', '带宽', num(t.bw), Math.max(100, num(t.bw)), 'Mbps', TEAL), M('min', '耗时', i / 60, Math.max(10, i / 60), '分', ORANGE), M('size', '大小', a, Math.max(20, a), t.unit, BLUE), M('util', '利用率', e, 100, '%', AMBER)]
        },
      },
      {
        id: 'dataunit', title: '数据单位换算', desc: 'bit / Byte / KB / MB / GB / TB 互换',
        fields: [
          { key: 'val', label: '数值', default: '100' },
          { key: 'from', label: '从', type: 'select', default: 'MB', options: ['bit', 'Byte', 'KB', 'MB', 'GB', 'TB', 'Kbit', 'Mbit', 'Gbit'] },
          { key: 'to', label: '到', type: 'select', default: 'Mbit', options: ['bit', 'Byte', 'KB', 'MB', 'GB', 'TB', 'Kbit', 'Mbit', 'Gbit'] },
        ],
        compute: t => {
          const a = num(t.val), e = a * (DATA_MAP[t.from] || 8) / (DATA_MAP[t.to] || 8)
          return [`${a} ${t.from}  =`, `  ${Number(e.toPrecision(6))} ${t.to}`, '--------------------------', '换算基准：1 Byte = 8 bit；', 'K/M/G/T 按 1000 进制(网络常用)。'].join('\n')
        },
        metrics: t => {
          const a = num(t.val) * (DATA_MAP[t.from] || 8)
          return [M('mb', 'MB', a / 8e6, Math.max(1, a / 8e6), '', TEAL), M('mbit', 'Mbit', a / 1e6, Math.max(1, a / 1e6), '', BLUE), M('gb', 'GB', a / 8e9, Math.max(1, a / 8e9), '', ORANGE), M('gbit', 'Gbit', a / 1e9, Math.max(1, a / 1e9), '', AMBER)]
        },
      },
      {
        id: 'base', title: '进制转换', desc: '十/十六/二/八 进制互转',
        fields: [
          { key: 'val', label: '数值', default: '255' },
          { key: 'from', label: '输入进制', type: 'select', default: '十进制', options: ['十进制', '十六进制', '二进制', '八进制'] },
        ],
        compute: t => {
          const a = t.val.trim(), e = RADIX_MAP[t.from] || 10
          if (!a) return '请输入数值。'
          try {
            let n = a
            if (e === 16) n = n.replace(/^0x/i, ''); else if (e === 2) n = n.replace(/^0b/i, ''); else if (e === 8) n = n.replace(/^0o/i, '')
            const ok = e === 16 ? /^[0-9a-f]+$/i : e === 2 ? /^[01]+$/ : e === 8 ? /^[0-7]+$/ : /^\d+$/
            if (!n || !ok.test(n)) throw new Error('bad')
            const i = parseInt(n, e)
            if (!Number.isSafeInteger(i)) throw new Error('bad')
            return [`十进制：${i}`, `十六进制：0x${i.toString(16).toUpperCase()}`, `二进制：0b${i.toString(2)}`, `八进制：0o${i.toString(8)}`].join('\n')
          } catch { return `“${a}” 不是有效的${t.from}数。` }
        },
        metrics: t => {
          try {
            const a = RADIX_MAP[t.from] || 10
            let e = t.val.trim()
            if (a === 16) e = e.replace(/^0x/i, ''); else if (a === 2) e = e.replace(/^0b/i, ''); else if (a === 8) e = e.replace(/^0o/i, '')
            const ok = a === 16 ? /^[0-9a-f]+$/i : a === 2 ? /^[01]+$/ : a === 8 ? /^[0-7]+$/ : /^\d+$/
            if (!e || !ok.test(e)) return []
            const o = parseInt(e, a)
            return Number.isSafeInteger(o)
              ? [M('dec', '十进制', o, Math.max(255, o), '', TEAL), M('hex', '十六进制长', o.toString(16).length, 8, '', BLUE), M('bin', '二进制位', o.toString(2).length, 32, '', ORANGE), M('oct', '八进制长', o.toString(8).length, 11, '', AMBER)]
              : []
          } catch { return [] }
        },
      },
      {
        id: 'raid', title: 'RAID 容量', desc: '估算不同 RAID 级别可用容量与容错',
        fields: [
          { key: 'level', label: 'RAID 级别', type: 'select', default: 'RAID5', options: ['RAID0', 'RAID1', 'RAID5', 'RAID6', 'RAID10'] },
          { key: 'n', label: '磁盘数量', default: '4' }, { key: 'size', label: '单盘容量(TB)', default: '4' },
        ],
        compute: t => {
          const s = t.level, a = num(t.n, 4), e = num(t.size, 4)
          if (a <= 0 || e <= 0) return '请输入有效的磁盘数量与容量。'
          let n = 0, o = '', i = ''
          if (s === 'RAID0') { n = a * e; o = '0 (无冗余)' }
          else if (s === 'RAID1') { n = e; o = `${a - 1} 块`; i = '镜像，容量=单盘' }
          else if (s === 'RAID5') { if (a < 3) return 'RAID5 至少需要 3 块盘。'; n = (a - 1) * e; o = '1 块' }
          else if (s === 'RAID6') { if (a < 4) return 'RAID6 至少需要 4 块盘。'; n = (a - 2) * e; o = '2 块' }
          else if (s === 'RAID10') { if (a < 4 || a % 2) return 'RAID10 需要偶数且 ≥4 块盘。'; n = a / 2 * e; o = '每组各 1 块' }
          const c = a * e, d = [`级别：${s}`, `磁盘：${a} 块 × ${e} TB = ${c} TB(裸容量)`, '------------------------------', `可用容量：约 ${n} TB`, `利用率：${(n / c * 100).toFixed(0)}%`, `容错：可坏 ${o}`]
          if (i) d.push(`说明：${i}`)
          return d.join('\n')
        },
        metrics: t => {
          const s = num(t.n, 4), a = num(t.size, 4), e = s * a
          let n = 0
          if (t.level === 'RAID0') n = e
          else if (t.level === 'RAID1') n = a
          else if (t.level === 'RAID5' && s >= 3) n = (s - 1) * a
          else if (t.level === 'RAID6' && s >= 4) n = (s - 2) * a
          else if (t.level === 'RAID10' && s >= 4 && s % 2 === 0) n = s / 2 * a
          return [M('raw', '裸容量', e, Math.max(e, 1), 'TB', BLUE), M('use', '可用', n, Math.max(e, 1), 'TB', TEAL), M('util', '利用率', e ? n / e * 100 : 0, 100, '%', ORANGE), M('n', '盘数', s, Math.max(12, s), '块', AMBER)]
        },
      },
    ],
  },
]

// ── 命令大全（与原始组件一致的分类与内容） ──
const CMDS: Record<string, string> = {
  'Windows 网络': `ipconfig /all                 查看全部网卡配置
ipconfig /release             释放 DHCP 地址
ipconfig /renew               重新获取 DHCP 地址
ipconfig /flushdns            清空 DNS 缓存
ipconfig /displaydns          查看 DNS 缓存
ping -t 目标                  持续 ping
ping -n 10 -l 1000 目标       指定次数/包大小
ping -a IP                    反查主机名
tracert 目标                  路由追踪
tracert -d 目标               不解析域名, 更快
pathping 目标                 路由+丢包统计
arp -a                        查看 ARP 表
arp -d *                      清空 ARP 表
route print                   查看路由表
route add 目标网段 mask 掩码 网关   加静态路由
netstat -ano                  连接与端口(含PID)
netstat -rn                   路由表
nslookup 域名                 DNS 查询
nslookup 域名 8.8.8.8         指定DNS查询
getmac                        查看本机MAC
telnet 主机 端口              测试端口连通(需开启)`,
  'Windows 系统/诊断': `netsh wlan show profiles      已保存的WiFi
netsh wlan show profile name=X key=clear  查看WiFi密码
netsh interface ip show config            查看IP配置
netsh interface ip set address "以太网" static IP 掩码 网关
netsh interface ip set dns "以太网" static 223.5.5.5
netsh int tcp show global      TCP 全局参数
netsh winsock reset            重置Winsock(修网络)
netsh int ip reset             重置TCP/IP栈
Test-NetConnection IP -Port 端口   PS: 测端口
Get-NetAdapter                 PS: 网卡列表
Get-NetIPAddress               PS: IP地址
Resolve-DnsName 域名           PS: DNS查询
sfc /scannow                   系统文件校验修复
shutdown /r /t 0               立即重启
tasklist / taskkill /PID x /F  进程查看/结束`,
  'Linux 网络': `ip addr / ip a                查看IP地址
ip -br a                      简洁显示IP
ip route / ip r               查看路由
ip route add 网段 via 网关     加静态路由
ip link set eth0 up/down       启停网卡
ping -c 4 目标                测试连通
traceroute 目标               路由追踪
mtr 目标                      实时路由+丢包
ss -tunlp                     监听端口与进程
ss -s                         连接统计
netstat -anp                  连接状态(旧)
dig 域名 / dig +short 域名     DNS 查询
host 域名 / nslookup 域名     DNS 查询
nmcli dev status              网卡状态
nmcli con show                连接配置
ethtool eth0                  网卡速率/双工
ethtool -S eth0               网卡收发/错包统计
curl -I http://url            查看HTTP头
curl -o file http://url       下载文件
nc -vz IP 端口                测端口连通`,
  'Linux 服务器': `top / htop                    实时资源
free -h                       内存使用
df -h                         磁盘空间
du -sh 目录                   目录大小
iostat -x 1                   磁盘IO
vmstat 1                      系统负载
systemctl status 服务         服务状态
systemctl restart 服务        重启服务
journalctl -u 服务 -f         跟踪服务日志
ps aux | grep 进程           查进程
kill -9 PID                   强杀进程
lsof -i:端口                  查端口占用
tail -f /var/log/messages     跟踪系统日志
firewall-cmd --list-all       防火墙规则(firewalld)
iptables -L -n                防火墙规则(iptables)
crontab -l / crontab -e       定时任务`,
  '华为交换机(VRP)': `system-view                     进入系统视图
sysname SW1                     修改设备名
quit / return                   退出/回用户视图
display version                 版本信息
display device                  单板/型号
display current-configuration   当前配置
display saved-configuration     已保存配置
display this                    当前视图配置
display interface brief         端口概览
display ip interface brief      三层口概览
vlan batch 10 20 30             批量建VLAN
vlan 10 / description 办公       建VLAN并描述
display vlan                    查看VLAN
interface GigabitEthernet0/0/1  进入端口
port link-type access           接入模式
port default vlan 10            端口划入VLAN
port link-type trunk            干道模式
port trunk pvid vlan 10         干道本征VLAN
port trunk allow-pass vlan all  干道放行VLAN
port link-type hybrid           混合模式
undo shutdown / shutdown        开/关端口
speed 1000 / duplex full        速率/双工
display mac-address             MAC地址表
display arp                     ARP表
display ip routing-table        路由表
ip route-static 0.0.0.0 0 网关  默认路由
interface Vlanif 10             三层VLAN口
  ip address IP 掩码            配三层IP
display stp brief               生成树状态
interface Eth-Trunk 1           创建聚合口
display transceiver interface verbose  光模块/光功率
display cpu-usage / memory-usage  CPU/内存
display interface GE0/0/1       端口收发/错包
reset counters interface GE0/0/1 清端口计数
display logbuffer               日志
telnet server enable / stelnet server enable  远程
save                            保存配置
reset saved-configuration / reboot  清空/重启
display current-configuration | include vlan  过滤查看`,
  '思科 Cisco(IOS)': `enable                          进入特权模式
configure terminal              进入全局配置
hostname SW1                    改设备名
end / exit                      返回/退出
show version                    版本信息
show running-config             当前配置
show startup-config             启动配置
show ip interface brief         端口IP概览
show interfaces status          端口状态
vlan 10 / name Office           建VLAN
show vlan brief                 查看VLAN
interface Gi0/1                 进入端口
interface range Gi0/1 - 24      批量端口
switchport mode access          接入模式
switchport access vlan 10       划入VLAN
switchport mode trunk           干道模式
switchport trunk encapsulation dot1q  封装(部分型号)
switchport trunk allowed vlan 10,20   放行VLAN
switchport trunk native vlan 10       本征VLAN
no shutdown / shutdown          开/关端口
speed 1000 / duplex full        速率/双工
show mac address-table          MAC地址表
show ip arp                     ARP表
show ip route                   路由表
ip route 0.0.0.0 0.0.0.0 网关   默认路由
interface Vlan 10               三层VLAN口
  ip address IP 掩码            配三层IP
show spanning-tree              生成树
spanning-tree mode rapid-pvst   STP模式
interface port-channel 1        聚合口
channel-group 1 mode active     加入聚合(LACP)
show etherchannel summary       聚合状态
show interfaces Gi0/1 transceiver detail  光模块
show processes cpu / memory     CPU/内存
show logging                    日志
show cdp neighbors              邻居发现(CDP)
copy running-config startup-config  保存(=write memory)
reload                          重启`,
  '锐捷 Ruijie(RGOS)': `enable                          进入特权模式
configure terminal              进入全局配置
hostname SW1                    改设备名
show version                    版本信息
show running-config             当前配置
show interfaces status          端口状态
show ip interface brief         端口IP概览
vlan 10 / name Office           建VLAN
show vlan                       查看VLAN
interface GigabitEthernet 0/1   进入端口
interface range g0/1-24         批量端口
switchport mode access          接入模式
switchport access vlan 10       划入VLAN
switchport mode trunk           干道模式
switchport trunk allowed vlan 10,20  放行VLAN
switchport trunk native vlan 10      本征VLAN
no shutdown / shutdown          开/关端口
show mac-address-table          MAC地址表
show arp                        ARP表
show ip route                   路由表
ip route 0.0.0.0 0.0.0.0 网关   默认路由
interface vlan 10               三层VLAN口
  ip address IP 掩码            配三层IP
show spanning-tree              生成树
spanning-tree mode rstp         STP模式
interface aggregateport 1       聚合口(AP)
port-group 1                    端口加入聚合
show aggregateport summary      聚合状态
show interfaces transceiver     光模块
show cpu / show memory          CPU/内存
show logging                    日志
copy running-config startup-config / write  保存
reload                          重启
说明: RGOS 与思科高度相似，聚合用 aggregateport。`,
  '华三 H3C(Comware)': `system-view                     进入系统视图
sysname SW1                     改设备名
quit / return                   退出/回用户视图
display version                 版本信息
display device                  单板/型号
display current-configuration   当前配置
display this                    当前视图配置
display interface brief         端口概览
vlan 10 / name Office           建VLAN
display vlan                    查看VLAN
interface GigabitEthernet1/0/1  进入端口
port link-type access           接入模式
port access vlan 10             端口划入VLAN
port link-type trunk            干道模式
port trunk permit vlan all      干道放行VLAN
port trunk pvid vlan 10         干道本征VLAN
port link-type hybrid           混合模式
undo shutdown / shutdown        开/关端口
display mac-address             MAC地址表
display arp                     ARP表
display ip routing-table        路由表
ip route-static 0.0.0.0 0 网关  默认路由
interface Vlan-interface 10     三层VLAN口
  ip address IP 掩码            配三层IP
display stp brief               生成树状态
stp global enable               全局启STP
interface Bridge-Aggregation 1  聚合口
port link-aggregation group 1   端口加入聚合
display link-aggregation verbose 聚合详情
display transceiver interface   光模块
display transceiver diagnosis interface  光功率
display cpu-usage / display memory  CPU/内存
display logbuffer               日志
save / reboot                   保存/重启
说明: H3C 与华为同源；接入用 port access vlan，
      干道放行用 port trunk permit vlan。`,
  '路由 / 三层': `华为: ip route-static 网段 掩码 下一跳    静态路由
思科: ip route 网段 掩码 下一跳           静态路由
查看: 华为 display ip routing-table / 思科 show ip route
华为: ospf 1 → area 0 → network ...      启OSPF
思科: router ospf 1 → network ... area 0 启OSPF
邻居: 华为 display ospf peer / 思科 show ip ospf neighbor
LSDB: 华为 display ospf lsdb / 思科 show ip ospf database
BGP:  bgp 65000 → peer/neighbor ...      建邻
查看: 华为 display bgp peer / 思科 show ip bgp summary
DHCP: 华为 dhcp enable + ip pool          服务
DHCP: 思科 ip dhcp pool NAME → network    服务
网关冗余: 华为 vrrp vrid 1 virtual-ip ...  VRRP
网关冗余: 思科 standby 1 ip ...            HSRP
NAT: 华为 nat outbound acl 2000
NAT: 思科 ip nat inside/outside + acl
静态ARP绑定 华为: arp static IP MAC`,
  'ACL / QoS / 安全': `华为: acl 2000(基本)/3000(高级)            创建ACL
华为: rule permit source 网段 反掩码        ACL规则
华为: traffic-filter inbound acl 3000      接口应用
思科: access-list 100 permit ip ...        扩展ACL
思科: ip access-group 100 in               接口应用
H3C:  acl advanced 3000 → rule permit ...  ACL
端口安全 华为: port-security enable
端口安全 思科: switchport port-security
DHCP Snooping 华为: dhcp snooping enable
DHCP Snooping 思科: ip dhcp snooping
IPSG/DAI: 防私接IP、ARP欺骗
限速 华为: qos car / traffic-policy
限速 思科: policy-map / service-policy
AAA: 华为 aaa / 思科 aaa new-model
SSH: 思科 crypto key generate rsa
SSH: 华为 stelnet server enable + rsa`,
  'STP / 环路 / 聚合': `查看: 华为 display stp brief / 思科 show spanning-tree
模式: 华为 stp mode rstp|mstp
模式: 思科 spanning-tree mode rapid-pvst
根桥: 华为 stp root primary
根桥: 思科 spanning-tree vlan 1 root primary
边缘口 华为: stp edged-port enable
边缘口 思科: spanning-tree portfast
BPDU保护 华为: stp bpdu-protection
BPDU保护 思科: spanning-tree bpduguard enable
环路检测 华为: loopback-detect enable
环路检测 H3C: loopback-detection enable
聚合 华为: interface Eth-Trunk 1 / mode lacp-static
聚合 思科: interface port-channel 1 / channel-group 1 mode active
聚合 锐捷: interface aggregateport 1 / port-group 1
聚合 H3C:  interface Bridge-Aggregation 1
环路征兆: 广播/非单播暴增、灯狂闪、大面积卡顿
处理: 启STP/环检 → 分段拔线 → 定位误接口`,
  'OLT-华为(MA5600T/5800)': `enable → config                进入配置
display ont autofind all       自动发现待注册ONT
interface gpon 0/1             进入GPON框/槽
ont add 0 sn-auth SN omci \\
  ont-lineprofile-id X ont-srvprofile-id X   注册ONT
ont confirm 0 ontid X sn-auth SN ...  确认注册
display ont info 0 1 all       PON口下ONT列表
display ont info summary 0/1/0 汇总信息
display ont optical-info 0 1 ontid X  ONT光功率
display ont register-info      注册历史
display ont version 0 1 ontid X  ONT版本
ont port native-vlan ...       ONT端口VLAN
service-port vlan X gpon 0/1/0 ont X gemport X  业务下发
display board 0                单板信息
display port state 0/1         PON口状态
display current-configuration  当前配置
save                           保存
提示: ONT收光 -8~-27dBm；lineprofile/srvprofile 需先建。`,
  'OLT-中兴(C300/C600)': `show gpon onu uncfg            未注册ONU
show gpon onu state gpon-olt_1/1/1  PON口ONU状态
interface gpon-olt_1/1/1       进入PON口
onu 1 type ZTE-F660 sn ZTEGxxxxxxxx  注册ONU
interface gpon-onu_1/1/1:1     进入ONU
tcont 1 profile PROF           创建TCONT
gemport 1 tcont 1              绑定GEM
service-port 1 vport 1 user-vlan X vlan X  业务
show gpon onu detail-info gpon-onu_1/1/1:1  ONU详情
show pon power onu-rx gpon-onu_1/1/1:1  ONU收光
show pon power attenuation ...  光衰
show running-config            当前配置
write / show version           保存/版本
提示: 命令随版本(C300/C600)略有差异，以实际为准。`,
  '无线 / AP': `华为AC: display ap all          AP列表
华为AC: display ap-run-info      AP运行信息
华为AC: display station all      在线终端
华为AC: display station assoc-info  终端关联
华为AC: display wlan ap-performance 性能
华为AC: display radio all        射频状态
华为AC: display vap all          VAP/SSID
思科WLC: show ap summary         AP汇总
思科WLC: show client summary     终端汇总
思科WLC: show wlan summary       SSID汇总
常查: 信道 / 功率 / 接入数 / 干扰 / SNR
2.4G 用 1/6/11 不重叠信道；5G 信道多优先用
终端信号 <-70dBm 体验差；漫游重叠覆盖 15~20%`,
  '抓包 / 诊断': `tcpdump -i eth0 -nn            基本抓包(Linux)
tcpdump -i eth0 host IP        指定主机
tcpdump -i eth0 port 80        指定端口
tcpdump -i eth0 -w a.pcap      存包供Wireshark
Windows: netsh trace start capture=yes  系统抓包
Windows: netsh trace stop      停止并生成etl
Wireshark: ip.addr==IP         按IP过滤
Wireshark: tcp.port==443       按端口
Wireshark: http / dns / arp    按协议
Wireshark: tcp.flags.syn==1    看握手
Wireshark: tcp.analysis.retransmission  重传
Wireshark: tcp.analysis.zero_window     零窗口
端口镜像 华为: observing-port + mirror to
端口镜像 思科: monitor session 1 source/destination`,
  '排障速查': `不通先看三层：网关 → 外网IP → DNS
  1) ping 网关         判断二层/本地
  2) ping 223.5.5.5    判断外网IP层
  3) ping www.baidu.com 判断DNS解析
端口不通：telnet IP 端口 / Test-NetConnection
时通时断：查双工、错包、环路、IP冲突(arp -a)
网速慢：查双工(半双工?)、光功率、错包计数、限速
IP冲突：arp -a 看同IP多MAC；改静态或查DHCP
环路：非单播暴增、灯狂闪 → 启STP/环检、分段拔线
PoE不上电：核对标准(af/at/bt)、总功率、网线质量/长度
光路：收光过低查熔接/法兰/弯折，过高查是否近距无衰减
DNS问题：换 223.5.5.5 / 119.29.29.29 验证`,
}

// ── 系统管理台（保留既有后端调用） ──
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

const groupId = ref(groups[0].id)
const toolId = ref(groups[0].tools[0].id)
const mode = ref<'calc' | 'cmds' | 'sys'>('calc')
const params = ref<Record<string, string>>({})
const catNames = Object.keys(CMDS)
const cat = ref(catNames[0])
const search = ref('')
const copied = ref(false)
const exportErr = ref('')
const msg = ref('')
const msgErr = ref(false)

const group = computed(() => groups.find(g => g.id === groupId.value) || groups[0])
const tool = computed(() => group.value.tools.find(t => t.id === toolId.value) || group.value.tools[0])
function resetParams(t: Tool) {
  const f: Record<string, string> = {}
  for (const p of t.fields) f[p.key] = p.default
  params.value = f
}
watch(tool, t => { if (mode.value === 'calc') resetParams(t) }, { immediate: true })
const resultText = computed(() => { try { return tool.value.compute(params.value) } catch (e) { return String(e) } })
const metrics = computed(() => { try { return tool.value.metrics(params.value) } catch { return [] } })
const cmdText = computed(() => {
  const m = search.value.trim().toLowerCase()
  if (!m) return CMDS[cat.value] || ''
  const f: string[] = []
  for (const [p, g] of Object.entries(CMDS)) {
    const s = g.split('\n').filter(L => L.toLowerCase().includes(m))
    if (s.length) { f.push(`【${p}】`); f.push(...s); f.push('') }
  }
  return f.join('\n') || `未找到包含 “${search.value}” 的命令`
})
function pickTool(g: string, t: string) { mode.value = 'calc'; groupId.value = g; toolId.value = t }
const fmtNum = (m: number) => Number.isFinite(m) ? (Math.abs(m) >= 100 ? String(Math.round(m)) : Math.abs(m) >= 10 ? m.toFixed(1) : m.toFixed(2)) : '—'
const pct = (m: Metric) => m.max ? Math.min(100, Math.max(0, m.value / m.max * 100)) : 0
async function copyCmds() {
  try { await navigator.clipboard.writeText(cmdText.value); copied.value = true; setTimeout(() => { copied.value = false }, 1200) } catch { /* ignore */ }
}
function exportCalc() {
  exportErr.value = ''
  try {
    const extra = Object.entries(params.value).map(([f, p]) => `${f}=${p}`).join('\n')
    downloadText(`工具箱_${tool.value.title}-${stamp()}.txt`, `${tool.value.title}\n${extra}\n\n${resultText.value}`)
  } catch (e: any) { exportErr.value = e?.message || String(e) }
}
function exportCmds() {
  exportErr.value = ''
  try {
    downloadText(`工具箱_命令-${stamp()}.txt`, `分类 ${cat.value}${search.value.trim() ? ` · 搜索 ${search.value.trim()}` : ''}\n\n${cmdText.value}`)
  } catch (e: any) { exportErr.value = e?.message || String(e) }
}
async function openSys(k: string) {
  msg.value = ''
  msgErr.value = false
  try { await NetopsOpenSystemTool(k); msg.value = '已打开 ' + k } catch (e: any) { msg.value = e?.message || String(e); msgErr.value = true }
}
</script>

<style scoped>
/* 深色海军蓝 + 青绿/橙；浅色主题经 :root[data-theme='light'] 覆盖同一组变量 */
.tb {
  --tb-bg0: #0d1b31;
  --tb-bg1: #0a1424;
  --tb-panel: #10203a;
  --tb-panel2: #16294a;
  --tb-inset: #0b1830;
  --tb-line: rgba(126, 166, 222, .16);
  --tb-line2: rgba(126, 166, 222, .32);
  --tb-text: #e9f1fc;
  --tb-muted: #92a9ca;
  --tb-cyan: #2dd4bf;
  --tb-cyan2: #22d3ee;
  --tb-orange: #fb923c;
  --tb-blue: #38bdf8;
  --tb-rose: #fb7185;
  --tb-amber: #fbbf24;
  --tb-green: #34d399;
  --tb-head0: #0f4c81;
  --tb-head1: #1565a8;
  --tb-on-accent: #05131f;
  display: flex;
  flex-direction: column;
  min-width: 0;
  border: 1px solid var(--tb-line);
  border-radius: 12px;
  background: var(--tb-panel);
  color: var(--tb-text);
  font-size: 12px;
  overflow: hidden;
}
:root[data-theme='light'] .tb {
  --tb-bg0: #f5f8fd;
  --tb-bg1: #edf2fa;
  --tb-panel: #ffffff;
  --tb-panel2: #f0f4fb;
  --tb-inset: #f6f9fd;
  --tb-line: rgba(28, 60, 110, .14);
  --tb-line2: rgba(28, 60, 110, .3);
  --tb-text: #17253d;
  --tb-muted: #52658a;
  --tb-cyan: #0d9488;
  --tb-cyan2: #0891b2;
  --tb-orange: #ea580c;
  --tb-blue: #0284c7;
  --tb-rose: #e11d48;
  --tb-amber: #b45309;
  --tb-green: #047857;
  --tb-head0: #0f4c81;
  --tb-head1: #1565a8;
  --tb-on-accent: #ffffff;
}
.tb :is(button, input, select):focus-visible { outline: 2px solid var(--tb-cyan2); outline-offset: 2px; }

/* 头部 */
.tb-header { flex: none; background: linear-gradient(90deg, var(--tb-head0), var(--tb-head1)); color: #fff; padding: 10px 14px; }
.tb-sub { font-size: 12px; color: #cfe2f5; }
.tb-export-err { margin: 6px 0 0; font-size: 12px; color: #fecaca; }

/* 主体 */
.tb-body { flex: 1; min-height: 0; display: grid; grid-template-columns: 200px minmax(0, 1fr); }
.tb-nav { border-right: 1px solid var(--tb-line); overflow: auto; padding: 8px 6px; background: var(--tb-panel); max-height: 640px; }
.tb-group { margin-bottom: 8px; }
.tb-g-title { font-size: 11px; font-weight: 700; color: var(--tb-cyan2); padding: 6px 8px 4px; }
.tb-nav-item { display: block; width: 100%; text-align: left; border: 0; background: transparent; color: var(--tb-text); padding: 7px 10px; border-radius: 6px; cursor: pointer; font-size: 12px; transition: background-color .15s, color .15s; }
.tb-nav-item:hover { background: var(--tb-panel2); }
.tb-nav-item.on { background: color-mix(in srgb, var(--tb-cyan2) 14%, transparent); color: var(--tb-cyan2); font-weight: 600; }

.tb-content { min-width: 0; min-height: 0; display: flex; flex-direction: column; background: var(--tb-bg1); }
.tb-btn { height: 28px; padding: 0 14px; border: 1px solid var(--tb-line2); border-radius: 7px; background: transparent; color: var(--tb-text); font-size: 12px; cursor: pointer; white-space: nowrap; transition: background-color .15s, border-color .15s; flex: none; }
.tb-btn:hover { background: var(--tb-panel2); }
.tb-inp { height: 28px; border: 1px solid var(--tb-line2); border-radius: 6px; background: var(--tb-panel2); color: var(--tb-text); padding: 0 8px; font-size: 12px; outline: none; min-width: 0; width: 100%; }
.tb-inp:focus { border-color: var(--tb-cyan2); }
.tb-box-title { font-size: 10px; font-weight: 600; letter-spacing: 1px; text-transform: uppercase; color: var(--tb-muted); margin-bottom: 8px; }

/* 工程计算 */
.tb-calc-hd { flex: none; padding: 12px 14px 4px; display: flex; justify-content: space-between; align-items: flex-start; gap: 12px; }
.tb-calc-hd h2 { margin: 0; font-size: 16px; color: var(--tb-cyan2); }
.tb-calc-hd p { margin: 4px 0 0; font-size: 12px; color: var(--tb-muted); }
.tb-calc-main { flex: 1; min-height: 0; display: grid; grid-template-columns: 280px minmax(0, 1fr); gap: 10px; padding: 8px 12px 12px; }
.tb-params, .tb-result-box, .tb-cmd-cats, .tb-cmd-out { border: 1px solid var(--tb-line); background: var(--tb-panel); border-radius: 10px; padding: 10px 12px; min-width: 0; overflow: auto; }
.tb-field { display: flex; flex-direction: column; gap: 4px; margin-bottom: 8px; font-size: 11px; color: var(--tb-muted); }
.tb-mini-metrics { display: flex; flex-direction: column; gap: 8px; margin-top: 10px; padding-top: 10px; border-top: 1px solid var(--tb-line); }
.tb-mm-row { display: flex; justify-content: space-between; align-items: baseline; gap: 8px; font-size: 11px; color: var(--tb-muted); margin-bottom: 3px; }
.tb-mm-row b { font-family: var(--font-mono, monospace); font-size: 12px; }
.tb-bar { height: 6px; border-radius: 3px; background: var(--tb-panel2); overflow: hidden; }
.tb-bar i { display: block; height: 100%; border-radius: 3px; transition: width .3s ease; }
.tb-result-box pre, .tb-cmd-out pre { margin: 0; font-family: var(--font-mono, 'JetBrains Mono Variable', monospace); font-size: 12px; line-height: 1.55; white-space: pre-wrap; word-break: break-all; color: var(--tb-text); }

/* 命令大全 */
.tb-cmd-top { flex: none; display: flex; align-items: center; gap: 8px; padding: 12px 14px 4px; flex-wrap: wrap; }
.tb-search { display: flex; align-items: center; gap: 6px; flex: 1; min-width: 200px; font-size: 11px; color: var(--tb-muted); }
.tb-cmd-main { flex: 1; min-height: 0; display: grid; grid-template-columns: 200px minmax(0, 1fr); gap: 10px; padding: 8px 12px 12px; }
.tb-cat-item { display: block; width: 100%; text-align: left; border: 0; background: transparent; color: var(--tb-text); padding: 6px 9px; border-radius: 6px; cursor: pointer; font-size: 12px; transition: background-color .15s, color .15s; }
.tb-cat-item:hover { background: var(--tb-panel2); }
.tb-cat-item.on { background: color-mix(in srgb, var(--tb-cyan2) 14%, transparent); color: var(--tb-cyan2); font-weight: 600; }

/* 系统管理台 */
.tb-sys-wrap { padding: 8px 12px 12px; overflow: auto; }
.tb-sys-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); gap: 8px; }
.tb-sys-card { display: flex; flex-direction: column; gap: 4px; text-align: left; padding: 10px 12px; border: 1px solid var(--tb-line); border-radius: 10px; background: var(--tb-panel); color: var(--tb-text); cursor: pointer; transition: border-color .15s, background-color .15s; }
.tb-sys-card:hover { border-color: var(--tb-cyan2); background: color-mix(in srgb, var(--tb-cyan2) 8%, var(--tb-panel)); }
.tb-sys-card b { font-size: 13px; }
.tb-sys-card span { font-size: 11px; color: var(--tb-muted); }
.tb-msg { margin: 10px 2px 0; font-size: 12px; color: var(--tb-muted); }
.tb-msg.err { color: var(--tb-rose); }

/* 响应式 */
@media (max-width: 1100px) {
  .tb-body { grid-template-columns: 170px minmax(0, 1fr); }
  .tb-calc-main { grid-template-columns: 240px minmax(0, 1fr); }
}
@media (max-width: 700px) {
  .tb-body { grid-template-columns: 1fr; }
  .tb-nav { max-height: 220px; border-right: 0; border-bottom: 1px solid var(--tb-line); }
  .tb-calc-main, .tb-cmd-main { grid-template-columns: 1fr; }
  .tb-result-box pre, .tb-cmd-out pre { max-height: 320px; }
}
@media (prefers-reduced-motion: reduce) {
  .tb-btn, .tb-nav-item, .tb-cat-item, .tb-sys-card, .tb-bar i { transition: none; }
}
</style>