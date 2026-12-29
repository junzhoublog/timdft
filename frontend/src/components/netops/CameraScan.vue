<template>
  <div class="ca">
    <!-- 四页签：扫描发现 / 厂商操控 / 在线预览 / 批量升级（对齐参考） -->
    <div class="ca-tabs" role="tablist" aria-label="摄像头功能">
      <button v-for="t in tabs" :key="t.key" type="button" class="ca-tab" :class="{ on: tab === t.key }" role="tab" :aria-selected="tab === t.key" @click="tab = t.key">{{ t.label }}</button>
    </div>

    <template v-if="tab === 'scan'">
    <!-- 参数卡 -->
    <section class="ca-ctrl">
      <div class="ca-row">
        <label>网段<input v-model="target" class="ca-inp grow" placeholder="192.168.1.0/24（组播模式可不填）" :disabled="loading || mode === 'multicast'" @keyup.enter="run" /></label>
        <label>模式
          <select v-model="mode" class="ca-inp sel" :disabled="loading">
            <option value="multicast">组播发现</option>
            <option value="fast">快速（常用端口）</option>
            <option value="deep">深度（无凭证指纹）</option>
          </select>
        </label>
        <label>线程<input v-model.number="concurrency" type="number" min="1" max="256" class="ca-inp num" :disabled="loading || mode === 'multicast'" /></label>
        <label>超时<input v-model.number="timeout" type="number" min="100" max="10000" step="100" class="ca-inp num" :disabled="loading" /><span class="ca-unit">ms</span></label>
        <span class="ca-actions">
          <button type="button" class="ca-btn" :disabled="loading" @click="clear">清空</button>
          <button type="button" class="ca-btn" :disabled="!result" @click="exportReport">导出</button>
          <button type="button" class="ca-btn primary" :disabled="loading" @click="run">{{ loading ? '扫描中…' : '开始扫描' }}</button>
        </span>
      </div>
      <p class="ca-hint">网段 {{ target.trim() || '组播发现' }} · {{ modeLabel }}<template v-if="subnetHint"> · {{ subnetHint }}</template></p>
      <p v-if="mode === 'deep'" class="ca-tip">深度模式会读取公开登录页、认证挑战和 RTSP 协商响应；不会尝试账号、密码或修改设备配置。厂商操控 / 改密 / 批量升级属高风险写操作，需在设备侧逐台授权后另行执行。</p>
      <p v-if="error" class="ca-err" role="alert"><span aria-hidden="true">⚠</span>{{ error }}</p>
    </section>

    <!-- 进度条（一次性扫描：进行中为流动指示，完成后满格） -->
    <section class="ca-prog-sec">
      <div class="ca-prog" role="progressbar" aria-label="扫描进度" :aria-valuenow="loading ? undefined : result ? 100 : 0" aria-valuemin="0" aria-valuemax="100">
        <i :class="{ live: loading }" :style="{ width: loading || result ? '100%' : '0%' }"></i>
      </div>
    </section>

    <!-- KPI -->
    <section class="ca-kpis">
      <div class="ca-kpi"><span>发现</span><b class="ok">{{ d?.found ?? 0 }}</b></div>
      <div class="ca-kpi"><span>品牌数</span><b class="cyan">{{ d?.brandDist.length ?? 0 }}</b></div>
      <div class="ca-kpi"><span>RTSP 可达</span><b>{{ rtspCount }}</b><small>端口 554 或 RTSP 响应</small></div>
      <div class="ca-kpi"><span>耗时</span><b>{{ elapsedS }}<small> s</small></b></div>
    </section>

    <!-- 品牌筛选 chips -->
    <section class="ca-filters" aria-label="品牌筛选">
      <button type="button" class="ca-chip" :class="{ on: brandFilter === 'all' }" :aria-pressed="brandFilter === 'all'" @click="brandFilter = 'all'">全部 <b>{{ d?.found ?? 0 }}</b></button>
      <button v-for="b in brandChips" :key="b.name" type="button" class="ca-chip" :class="{ on: brandFilter === b.name }" :style="{ '--c': b.color }" :aria-pressed="brandFilter === b.name" @click="brandFilter = b.name">
        <i aria-hidden="true"></i>{{ b.name }} <b>{{ b.count }}</b>
      </button>
      <span class="ca-shown">当前显示 {{ shownDevices.length }}</span>
    </section>

    <!-- 三列主体：设备卡片墙 / 品牌分布+端口分布 / 设备详情+日志 -->
    <div class="ca-body">
      <section class="ca-panel ca-wall">
        <div class="ca-sec">设备卡片 · 点击查看详情<span class="ca-count">{{ shownDevices.length }}</span></div>
        <div v-if="shownDevices.length" class="ca-cards">
          <button v-for="cam in shownDevices" :key="cam.ip" type="button" class="ca-dev" :class="{ on: sel?.ip === cam.ip }" :style="{ '--accent': brandColor(cam.brand) }" :aria-pressed="sel?.ip === cam.ip" :aria-label="`设备 ${cam.ip} ${cam.brand}`" @click="sel = cam">
            <span class="ca-dev-top"><b class="ca-ip">{{ cam.ip }}</b><span class="ca-brand">{{ cam.brand }}</span></span>
            <span class="ca-model">{{ cam.name || cam.hardware || '—' }}</span>
            <span class="ca-meta"><span class="ca-ports">{{ cam.ports ? '端口 ' + cam.ports : cam.method }}</span><span :class="cam.online ? 'ok' : 'bad'">{{ cam.online ? '在线' : '离线' }}</span></span>
            <span class="ca-sub">{{ cam.method }}{{ cam.xaddr ? ' · ' + cam.xaddr : '' }}</span>
          </button>
        </div>
        <div v-else class="ca-empty">{{ emptyText }}</div>
      </section>

      <div class="ca-mid">
        <section class="ca-panel">
          <div class="ca-sec">品牌分布</div>
          <div v-if="donutSegs.length" class="ca-donut-wrap">
            <svg class="ca-donut" width="176" height="176" viewBox="0 0 176 176" role="img" :aria-label="`品牌分布，共 ${d?.found ?? 0} 台设备`">
              <circle class="ca-donut-track" cx="88" cy="88" r="64" />
              <circle v-for="s in donutSegs" :key="s.name" class="ca-donut-seg" cx="88" cy="88" r="64" :style="{ stroke: s.color }" :stroke-dasharray="s.dash" :transform="`rotate(${s.angle} 88 88)`" />
              <text class="ca-donut-num" x="88" y="86" text-anchor="middle">{{ d?.found ?? 0 }}</text>
              <text class="ca-donut-cap" x="88" y="103" text-anchor="middle">台设备</text>
            </svg>
            <ul class="ca-legend">
              <li v-for="s in donutSegs" :key="s.name"><i :style="{ background: s.color }" aria-hidden="true"></i>{{ s.name }}<b>{{ s.count }}</b><small>{{ s.pct }}%</small></li>
            </ul>
          </div>
          <div v-else class="ca-empty">{{ loading ? '扫描中…' : '暂无数据' }}</div>
        </section>

        <section class="ca-panel">
          <div class="ca-sec">端口分布<span class="ca-sec-note">开放端口命中</span></div>
          <div v-if="portDist.length" class="ca-ports">
            <div v-for="p in portDist" :key="p.port" class="ca-portrow">
              <span class="ca-portnum">{{ p.port }}</span>
              <span class="ca-portbar"><i :style="{ width: p.pct + '%' }"></i></span>
              <b>{{ p.count }}</b>
            </div>
          </div>
          <div v-else class="ca-empty">—</div>
        </section>
      </div>

      <section class="ca-panel ca-detail">
        <div class="ca-sec">设备详情</div>
        <template v-if="sel">
          <div class="ca-d-ip" :style="{ color: brandColor(sel.brand) }">{{ sel.ip }}</div>
          <div class="ca-d-brand">{{ sel.brand }}<template v-if="sel.name"> · {{ sel.name }}</template></div>
          <div class="ca-d-tags">
            <span class="ca-tag" :style="{ background: brandColor(sel.brand) }">{{ sel.brand }}</span>
            <span class="ca-tag" :class="sel.online ? 'ok' : 'bad'">{{ sel.online ? '在线' : '离线' }}</span>
            <span class="ca-tag mute">{{ sel.method }}</span>
          </div>
          <div class="ca-d-block"><div class="ca-k">开放端口</div><div class="ca-v">{{ sel.ports || '—' }}</div></div>
          <div class="ca-d-block"><div class="ca-k">硬件</div><div class="ca-v">{{ sel.hardware || '—' }}</div></div>
          <div class="ca-d-block"><div class="ca-k">XAddr</div><div class="ca-v mono">{{ sel.xaddr || '—' }}</div></div>
          <div class="ca-d-block"><div class="ca-k">HTTP Server</div><div class="ca-v">{{ sel.httpServer || '—' }}</div></div>
          <div class="ca-d-block"><div class="ca-k">RTSP Server</div><div class="ca-v">{{ sel.rtspServer || '—' }}</div></div>
          <div class="ca-d-block"><div class="ca-k">HTTP 认证</div><div class="ca-v">{{ sel.httpAuth || '—' }}</div></div>
          <div class="ca-d-block"><div class="ca-k">RTSP 认证</div><div class="ca-v">{{ sel.rtspAuth || '—' }}</div></div>
          <div class="ca-d-block"><div class="ca-k">协议与写操作</div><div class="ca-v">改密/批量升级在「厂商操控」「批量升级」页签内执行，默认预演，确认授权后才真正下发；协议指纹/认证方式此处只读展示。</div></div>
        </template>
        <div v-else class="ca-empty">选择左侧设备卡片</div>
        <div class="ca-sec ca-logsec">运行日志</div>
        <pre class="ca-log">{{ result?.raw || '等待…' }}</pre>
      </section>
    </div>
    </template>

    <!-- 厂商操控 -->
    <template v-else-if="tab === 'ops'">
      <section class="ca-panel">
        <div class="ca-sec">授权运维说明</div>
        <p class="ca-tip">多国产厂商协议操控（ISAPI / CGI / LAPI / XM-CGI 等），Digest / Basic 认证设备账号密码。修改密码仅用于你有权管理的设备，遵守单位制度与法规。</p>
      </section>
      <div class="ca-grid2">
        <section class="ca-panel">
          <div class="ca-sec">连接参数 · 协议面 · 设备信息</div>
          <label class="ca-lab">设备（已发现）
            <select v-model="opsIp" class="ca-inp"><option v-for="c in deviceOptions" :key="c.ip" :value="c.ip">{{ c.ip }} · {{ c.brand }}</option></select>
          </label>
          <div class="ca-cred">
            <input v-model="rtspUser" class="ca-inp" placeholder="管理员账号（仅本次会话）" />
            <input v-model="rtspPass" type="password" class="ca-inp" placeholder="密码（不保存）" />
          </div>
          <label class="ca-lab sm">端口<input v-model.number="opsPort" type="number" min="1" max="65535" class="ca-inp num" /></label>
          <button type="button" class="ca-btn primary" :disabled="opsBusy || !opsIp" @click="probeOps">{{ opsBusy ? '探测中…' : '探测协议 / 读取信息' }}</button>
          <div v-if="opsInfo" class="ca-kv">
            <div><b>厂商</b><span>{{ opsInfo.manufacturer || '—' }}</span></div>
            <div><b>型号</b><span>{{ opsInfo.model || '—' }}</span></div>
            <div><b>固件版本</b><span>{{ opsInfo.firmware || '—' }}</span></div>
            <div><b>序列号</b><span>{{ opsInfo.serial || '—' }}</span></div>
            <div><b>HardwareId</b><span>{{ opsInfo.hardwareId || '—' }}</span></div>
          </div>
        </section>
        <section class="ca-panel">
          <div class="ca-sec">修改密码（ISAPI / CGI）</div>
          <label class="ca-lab">新密码（至少 8 位）<input v-model="newPass" type="password" class="ca-inp" placeholder="新密码，至少 8 位" /></label>
          <label class="ca-check"><input v-model="opsAuthorize" type="checkbox" />我确认对有权管理的设备执行改密，并已知可能影响录像 / 联动业务</label>
          <button type="button" class="ca-btn danger" :disabled="opsBusy || !opsIp" @click="changePassword">{{ opsBusy ? '执行中…' : '提交改密' }}</button>
          <p class="ca-tip">未勾选授权仅预演（不下发改密请求）；勾选后仍需二次确认。支持海康 ISAPI、大华 CGI、宇视 LAPI、雄迈/中维 CGI 等，改密因固件差异会尽量尝试兼容接口，不做爆破。</p>
        </section>
      </div>
      <pre v-if="opsRaw" class="ca-log">{{ opsRaw }}</pre>
    </template>

    <!-- 在线预览 -->
    <template v-else-if="tab === 'preview'">
      <section class="ca-panel">
        <div class="ca-sec">在线预览（JPEG 快照）</div>
        <div class="ca-pv-acts">
          <select v-model="previewIp" class="ca-inp grow"><option v-for="c in deviceOptions" :key="c.ip" :value="c.ip">{{ c.ip }} · {{ c.brand }}</option></select>
          <button type="button" class="ca-btn" @click="applyRtsp">生成 RTSP 地址</button>
          <button type="button" class="ca-btn primary" :disabled="snapLoading" @click="snapshot">{{ snapLoading ? '抓取中…' : '抓取快照' }}</button>
          <button type="button" class="ca-btn" @click="copyRtsp">{{ rtspCopied ? '已复制' : '复制' }}</button>
          <label class="ca-check"><input v-model="autoRefresh" type="checkbox" />25s 刷新</label>
        </div>
        <input v-model="rtspUrl" class="ca-inp rtsp" placeholder="RTSP 地址，应用内置 FFmpeg 解码；也可复制到 VLC / PotPlayer，路径按厂商规则生成，点击下方生成" />
        <div class="ca-cred">
          <input v-model="rtspUser" class="ca-inp" placeholder="账号（可选，仅本次会话）" />
          <input v-model="rtspPass" type="password" class="ca-inp" placeholder="密码（不保存）" />
        </div>
        <p class="ca-pv-hint">填写凭证后可抓取快照或播放 RTSP。实时播放使用本地 FFmpeg 解码，不经公网中转；本页提供单帧快照，连续视频请复制地址到 VLC。</p>
        <p v-if="snapError" class="ca-err" role="alert">{{ snapError }}</p>
        <img v-if="snapImg" class="ca-snap" :src="snapImg" alt="摄像头快照" />
        <div v-else class="ca-empty">填写凭证后可抓取快照</div>
      </section>
      <details class="ca-note">
        <summary>协议说明</summary>
        <ul class="ca-sugs">
          <li>海康 / 萤石：ISAPI 抓图</li>
          <li>大华 / 乐橙：CGI snapshot</li>
          <li>宇视：LAPI Snapshot</li>
          <li>雄迈 / 中维：snap.jpg / images_cgi</li>
          <li>华为 / 天视达 / 科达 / TP-LINK / 旷视：多路径兜底</li>
          <li>认证：HTTP Digest / Basic；组播发现见扫描页</li>
        </ul>
      </details>
    </template>

    <!-- 批量升级 -->
    <template v-else-if="tab === 'upgrade'">
      <section class="ca-panel">
        <div class="ca-sec">批量升级安全说明</div>
        <p class="ca-tip">仅支持海康、大华、宇视。必须使用管理员凭证。工具不自动判定固件与型号 / 硬件版本是否匹配，须逐台人工确认。默认先灰度一台，后续队列顺序执行，失败即停，禁止并行刷写。</p>
      </section>
      <div class="ca-grid2">
        <section class="ca-panel">
          <div class="ca-sec">固件与执行</div>
          <label class="ca-lab">选择固件（本机路径）<input v-model="firmware" class="ca-inp" placeholder="例如 D:\firmware\DS-2CD2xxx-V5.7.x.bin" /></label>
          <div class="ca-cred">
            <input v-model="rtspUser" class="ca-inp" placeholder="管理员账号（仅本次会话）" />
            <input v-model="rtspPass" type="password" class="ca-inp" placeholder="密码（不保存）" />
          </div>
          <div class="ca-pv-acts">
            <button type="button" class="ca-btn" :disabled="upBusy || !upTargets.length" @click="readVersion">读取当前版本</button>
            <button type="button" class="ca-btn" :disabled="upBusy || !firmware || !upTargets.length" @click="upgradeGray">灰度升级首台</button>
            <button type="button" class="ca-btn danger" :disabled="upBusy || !firmware || upTargets.length < 2" @click="upgradeQueue">开始后续队列</button>
            <button type="button" class="ca-btn" :disabled="!upRows.length" @click="exportUpgrade">导出报告</button>
          </div>
          <p class="ca-tip">适配说明（例如：DS-2CD2xxx 同硬件版本 V5.7.x，仅供记录）。请先在「扫描发现」中识别出海康、大华或宇视设备。未确认授权前只预演。</p>
          <label class="ca-check"><input v-model="upAuthorize" type="checkbox" />我确认对有权管理的设备执行固件升级，已备份配置并确认固件匹配</label>
          <pre v-if="upRaw" class="ca-log">{{ upRaw }}</pre>
        </section>
        <section class="ca-panel">
          <div class="ca-sec">扫描结果中的海康 / 大华 / 宇视（多选）</div>
          <div class="ca-up-list">
            <label v-for="c in upCandidates" :key="c.ip" class="ca-check row"><input v-model="c.checked" type="checkbox" />{{ c.ip }} · {{ c.brand }}</label>
            <div v-if="!upCandidates.length" class="ca-empty">请先在「扫描发现」中识别设备</div>
          </div>
          <div class="ca-sec">进度 · {{ upRows.length }} 台 · 已选 {{ upTargets.length }} · 已确认 {{ upConfirmed }}</div>
          <table class="ca-tbl">
            <thead><tr><th>IP</th><th>结果</th></tr></thead>
            <tbody><tr v-for="r in upRows" :key="r.ip"><td class="mono">{{ r.ip }}</td><td>{{ r.result }}</td></tr></tbody>
          </table>
        </section>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { NetopsPSStart, NetopsPSStatus, NetopsPSStop, NetopsLocalSettings, NetopsCameraSnapshot } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { parseCamera, type Camera } from './parse'
import { downloadText, stamp } from './export'

const target = ref('')
const mode = ref('multicast')
const concurrency = ref(50)
const timeout = ref(1500)
const loading = ref(false)
const error = ref('')
const result = ref<any>(null)
const sel = ref<Camera | null>(null)
const brandFilter = ref('all')
const elapsedMs = ref<number | null>(null)
const d = computed(() => (result.value && !result.value.error ? parseCamera(result.value) : null))
const MODE_LABELS: Record<string, string> = { multicast: '组播发现', fast: '快速', deep: '深度指纹' }
const modeLabel = computed(() => MODE_LABELS[mode.value] || mode.value)
const elapsedS = computed(() => (elapsedMs.value != null ? (elapsedMs.value / 1000).toFixed(1) : '—'))

const shownDevices = computed(() => {
  const list = d.value?.devices || []
  return brandFilter.value === 'all' ? list : list.filter(c => c.brand === brandFilter.value)
})
const emptyText = computed(() => {
  if (loading.value) return '扫描中，发现设备后展示…'
  if (!d.value) return '开始扫描后显示摄像头卡片'
  if (!d.value.found) return '未发现目标设备'
  return '当前品牌没有设备'
})
const rtspCount = computed(() =>
  (d.value?.devices || []).filter(c => (c.ports || '').split(',').map(s => s.trim()).includes('554') || !!c.rtspServer).length)

// 品牌色板：按品牌计数排序依次取色，深浅主题各一套（与圆环/卡片/筛选 chip 共用）
const BRAND_VARS = ['--ca-b1', '--ca-b2', '--ca-b3', '--ca-b4', '--ca-b5', '--ca-b6', '--ca-b7', '--ca-b8']
const brandColor = (name: string) => {
  const i = (d.value?.brandDist || []).findIndex(b => b.name === name)
  return `var(${BRAND_VARS[(i >= 0 ? i : 0) % BRAND_VARS.length]})`
}
const brandChips = computed(() => (d.value?.brandDist || []).map(b => ({ name: b.name, count: b.count, color: brandColor(b.name) })))

// 圆环：每段用 dasharray 画弧，rotate 累加角度从 12 点方向顺时针排布
const DONUT_R = 64
const DONUT_C = 2 * Math.PI * DONUT_R
const donutSegs = computed(() => {
  const list = d.value?.brandDist || []
  const total = list.reduce((s, b) => s + b.count, 0)
  if (!total) return []
  let acc = 0
  return list.map(b => {
    const frac = b.count / total
    const len = frac * DONUT_C
    const gap = list.length > 1 ? Math.min(2.5, len * 0.3) : 0
    const draw = Math.max(len - gap, 0.5)
    const seg = { name: b.name, count: b.count, color: brandColor(b.name), pct: Math.round(frac * 100), dash: `${draw} ${DONUT_C - draw}`, angle: acc * 360 - 90 }
    acc += frac
    return seg
  })
})

// 端口分布：当前筛选设备的开放端口命中计数 Top8
const portDist = computed(() => {
  const m = new Map<string, number>()
  for (const c of shownDevices.value) {
    for (const p of (c.ports || '').split(',')) {
      const t = p.trim()
      if (t) m.set(t, (m.get(t) || 0) + 1)
    }
  }
  const list = [...m.entries()].map(([port, count]) => ({ port, count }))
    .sort((a, b) => b.count - a.count || Number(a.port) - Number(b.port)).slice(0, 8)
  const max = Math.max(1, ...list.map(p => p.count))
  return list.map(p => ({ ...p, pct: Math.round((p.count / max) * 100) }))
})

// 网段范围提示：CIDR → 网络号/可用主机范围（与参考工具一致，/31、/32 特判）
const ipToInt = (s: string): number | null => {
  const p = s.trim().split('.')
  if (p.length !== 4) return null
  const n = p.map(Number)
  if (n.some(x => !Number.isInteger(x) || x < 0 || x > 255)) return null
  return (((n[0] << 24) >>> 0) + (n[1] << 16) + (n[2] << 8) + n[3]) >>> 0
}
const intToIp = (v: number) => [(v >>> 24) & 255, (v >>> 16) & 255, (v >>> 8) & 255, v & 255].join('.')
const subnetHint = computed(() => {
  if (mode.value === 'multicast') return ''
  const s = target.value.trim()
  if (!s) return ''
  if (!s.includes('/')) return ipToInt(s) != null ? `${s}/32 · 单台主机` : ''
  const [ip, m] = s.split('/')
  const bits = Number(m)
  const v = ipToInt(ip)
  if (v == null || !Number.isInteger(bits) || bits < 0 || bits > 32) return ''
  const mask = bits === 0 ? 0 : (0xFFFFFFFF << (32 - bits)) >>> 0
  const net = (v & mask) >>> 0
  const bcast = (net | (~mask >>> 0)) >>> 0
  const first = bits >= 31 ? net : net + 1
  const last = bits >= 31 ? bcast : bcast - 1
  const count = bits >= 31 ? bcast - net + 1 : bcast - net - 1
  const range = `${intToIp(first)} – ${intToIp(last)}，共 ${count} 台`
  return net !== v ? `按掩码实际扫描 ${intToIp(net)}/${bits}（${range}）` : range
})

function clear() {
  result.value = null
  sel.value = null
  error.value = ''
  brandFilter.value = 'all'
  elapsedMs.value = null
}

// 异步扫描作业（对应 start_camera_scan / stop_camera_scan），轮询而非阻塞
const jobId = ref('')
let pollTimer: ReturnType<typeof setInterval> | null = null
async function poll() {
  if (!jobId.value) return
  try {
    const st = await NetopsPSStatus(jobId.value)
    if (!st.done) return
    if (pollTimer) { clearInterval(pollTimer); pollTimer = null }
    result.value = st.result
    if (st.result?.error) error.value = st.result.error
    else sel.value = d.value?.devices[0] || null
    loading.value = false
  } catch (e: any) {
    error.value = e?.message || String(e)
    if (pollTimer) { clearInterval(pollTimer); pollTimer = null }
    loading.value = false
  }
}
async function run() {
  if (loading.value) return
  if (mode.value !== 'multicast' && !target.value.trim()) {
    error.value = '快速/深度模式请输入摄像头 IP 或网段'
    return
  }
  loading.value = true
  error.value = ''
  result.value = null
  sel.value = null
  brandFilter.value = 'all'
  const t0 = Date.now()
  try {
    const workers = Math.max(1, Math.min(256, concurrency.value || 50))
    const timeoutMs = Math.max(100, Math.min(10000, timeout.value || 1500))
    let extra = `-Concurrency ${workers} -TimeoutMs ${timeoutMs}`
    if (mode.value === 'deep') extra += ' -Ports 80,443,554,8000,8080,3702,8899,9000'
    else if (mode.value === 'fast') extra += ' -Ports 80,554,8000,8080'
    const t = mode.value === 'multicast' ? '' : target.value.trim()
    jobId.value = await NetopsPSStart('camera', t, extra)
    pollTimer = setInterval(() => { elapsedMs.value = Date.now() - t0; poll() }, 1000)
    await poll()
  } catch (e: any) {
    error.value = e?.message || String(e)
    loading.value = false
  }
}

// 默认按主网卡带出 /24 网段（参考界面网段默认有值），组播模式不受影响
const parseJsonList = (s: string) => { try { const v = JSON.parse(s); return Array.isArray(v) ? v : v ? [v] : [] } catch { return [] } }
const VIRTUAL_RE = /(vpn|tap|tun|virtual|vmware|virtualbox|hyper-v|loopback|zerotier|tailscale|wireguard|ppp|bluetooth|蓝牙|虚拟)/i
async function loadDefaultCidr() {
  if (target.value.trim()) return
  try {
    const s = await NetopsLocalSettings()
    const ad = parseJsonList(s.adapters)
    const ip = parseJsonList(s.ip)
    const main = ad.find((a: any) => {
      const desc = String(a.InterfaceDescription || '') + String(a.Name || '')
      return a.Status === 'Up' && !VIRTUAL_RE.test(desc) && ip.some((r: any) => r.InterfaceAlias === a.Name)
    }) || ad[0]
    const r = ip.find((x: any) => x.InterfaceAlias === main?.Name)
    if (r?.IPAddress) target.value = `${r.IPAddress.split('.').slice(0, 3).join('.')}.0/24`
  } catch { /* 保留手填网段 */ }
}
onMounted(loadDefaultCidr)
onUnmounted(() => {
  if (pollTimer) clearInterval(pollTimer)
  if (refreshTimer) clearInterval(refreshTimer)
  if (jobId.value) NetopsPSStop(jobId.value).catch(() => {})
})

// 在线预览（JPEG 快照，只读）：按品牌生成 RTSP 地址，凭证仅内存使用且日志脱敏
const rtspUrl = ref('')
const rtspUser = ref('')
const rtspPass = ref('')
const snapImg = ref('')
const snapError = ref('')
const snapLoading = ref(false)
const rtspCopied = ref(false)
function defaultRtsp(cam: Camera | null) {
  if (!cam) return ''
  const b = (cam.brand || '').toLowerCase()
  if (/海康|hikvision|萤石/.test(b)) return `rtsp://${cam.ip}:554/ISAPI/Streaming/channels/101`
  if (/大华|dahua|乐橙/.test(b)) return `rtsp://${cam.ip}:554/cam/realmonitor?channel=1&subtype=0`
  if (/宇视|uniview/.test(b)) return `rtsp://${cam.ip}:554/media/video1`
  if (/雄迈|中维|xm/.test(b)) return `rtsp://${cam.ip}:554/11`
  return `rtsp://${cam.ip}:554/`
}
watch(sel, cam => { rtspUrl.value = defaultRtsp(cam); snapImg.value = ''; snapError.value = '' })
function withCred(url: string) {
  if (!rtspUser.value) return url
  return url.replace('rtsp://', `rtsp://${encodeURIComponent(rtspUser.value)}:${encodeURIComponent(rtspPass.value)}@`)
}
function applyRtsp() { rtspUrl.value = withCred(defaultRtsp(sel.value) || rtspUrl.value) }
async function copyRtsp() {
  try { await navigator.clipboard.writeText(rtspUrl.value); rtspCopied.value = true; setTimeout(() => { rtspCopied.value = false }, 1500) } catch { /* 剪贴板不可用 */ }
}
async function snapshot() {
  if (!sel.value || snapLoading.value) return
  if (!rtspUrl.value.trim()) applyRtsp()
  snapLoading.value = true
  snapError.value = ''
  snapImg.value = ''
  try {
    const r = await NetopsCameraSnapshot(sel.value.ip, withCred(rtspUrl.value.trim()))
    if (r.image) snapImg.value = 'data:image/jpeg;base64,' + r.image
    else snapError.value = r.error || '快照未生成（鉴权失败、RTSP 不可达或缺少 ffmpeg）'
  } catch (e: any) {
    snapError.value = e?.message || String(e)
  } finally {
    snapLoading.value = false
  }
}

/* ---- 四页签与厂商操控/在线预览/批量升级 ---- */
const tabs = [
  { key: 'scan', label: '扫描发现' },
  { key: 'ops', label: '厂商操控' },
  { key: 'preview', label: '在线预览' },
  { key: 'upgrade', label: '批量升级' },
] as const
const tab = ref<'scan' | 'ops' | 'preview' | 'upgrade'>('scan')
const deviceOptions = computed<Camera[]>(() => d.value?.devices || [])
const previewIp = computed({
  get: () => sel.value?.ip || '',
  set: v => { sel.value = deviceOptions.value.find(c => c.ip === v) || null },
})
const auth = () => `${rtspUser.value}:${rtspPass.value}`

// 统一调用内嵌 CLI camera 动作（组播发现 + 指定目标），等待作业结束并返回原始结果
async function runAction(target: string, extra: string) {
  const id = await NetopsPSStart('camera', target, extra)
  for (;;) {
    const st = await NetopsPSStatus(id)
    if (st.done) return st.result
    await new Promise(r => setTimeout(r, 800))
  }
}

// 厂商操控：探测协议/读取信息（只读）
const opsIp = ref('')
const opsPort = ref(80)
const opsBusy = ref(false)
const opsInfo = ref<any>(null)
const opsRaw = ref('')
const newPass = ref('')
const opsAuthorize = ref(false)
watch(tab, v => {
  if (v === 'ops' && !opsIp.value && sel.value) opsIp.value = sel.value.ip
  if (v === 'upgrade') syncUpCandidates()
  if (v !== 'preview') autoRefresh.value = false
})
async function probeOps() {
  if (!opsIp.value || opsBusy.value) return
  if (!rtspUser.value) { opsRaw.value = '请先填写管理员账号与密码（仅本次会话使用，不保存）。'; return }
  opsBusy.value = true
  opsRaw.value = ''
  opsInfo.value = null
  try {
    const r = await runAction(opsIp.value, `-Auth ${auth()}`)
    opsRaw.value = r?.raw || ''
    const line = (opsRaw.value.match(/onvif_auth ip=\S+ (.*)/) || [])[1] || ''
    if (line) {
      const get = (k: string) => (line.match(new RegExp(k + '=([^\\s]+)')) || [])[1] || ''
      opsInfo.value = {
        manufacturer: get('Manufacturer'), model: get('Model'),
        firmware: get('FirmwareVersion'), serial: get('SerialNumber'), hardwareId: get('HardwareId'),
      }
    }
  } catch (e: any) { opsRaw.value = e?.message || String(e) } finally { opsBusy.value = false }
}
// 修改密码：未勾选授权 → 预演；勾选并二次确认 → 真正执行（CLI 侧同样要求 -ConfirmChangePassword）
async function changePassword() {
  if (!opsIp.value || opsBusy.value) return
  if (newPass.value.length < 8) { opsRaw.value = '新密码至少 8 位。'; return }
  if (!rtspUser.value) { opsRaw.value = '请先填写管理员账号与密码。'; return }
  if (opsAuthorize.value && !window.confirm(`确认把 ${opsIp.value} 的管理员密码改为新密码？此操作不可回退。`)) return
  opsBusy.value = true
  opsRaw.value = ''
  try {
    const extra = `-Auth ${auth()} -ChangePassword ${newPass.value}` + (opsAuthorize.value ? ' -ConfirmChangePassword' : '')
    const r = await runAction(opsIp.value, extra)
    opsRaw.value = r?.raw || ''
  } catch (e: any) { opsRaw.value = e?.message || String(e) } finally { opsBusy.value = false }
}

// 在线预览：25s 自动刷新快照
const autoRefresh = ref(false)
let refreshTimer: ReturnType<typeof setInterval> | null = null
watch(autoRefresh, on => {
  if (refreshTimer) { clearInterval(refreshTimer); refreshTimer = null }
  if (on) refreshTimer = setInterval(() => { if (tab.value === 'preview') snapshot() }, 25000)
})

// 批量升级：灰度首台 + 队列串行 + 失败即停
const firmware = ref('')
const upAuthorize = ref(false)
const upBusy = ref(false)
const upRaw = ref('')
const upCandidates = ref<(Camera & { checked: boolean })[]>([])
const upRows = ref<{ ip: string; result: string }[]>([])
const upTargets = computed(() => upCandidates.value.filter(c => c.checked).map(c => c.ip))
const upConfirmed = computed(() => upRows.value.length)
function syncUpCandidates() {
  const prev = new Set(upTargets.value)
  upCandidates.value = deviceOptions.value
    .filter(c => /海康|hikvision|大华|dahua|宇视|uniview/i.test(c.brand || ''))
    .map(c => ({ ...c, checked: prev.has(c.ip) }))
}
watch(deviceOptions, syncUpCandidates)
async function runUpgrade(ips: string[]) {
  if (!ips.length || upBusy.value) return
  if (!rtspUser.value) { upRaw.value = '请先填写管理员账号与密码。'; return }
  upBusy.value = true
  try {
    for (const ip of ips) {
      const extra = `-Auth ${auth()} -Upgrade -Firmware "${firmware.value}" -Brand auto` + (upAuthorize.value ? ' -ConfirmUpgrade' : '')
      const r = await runAction(ip, extra)
      const raw = r?.raw || ''
      upRaw.value = raw
      const results = [...raw.matchAll(/upgrade ip=(\S+).*?result=([^\s]+(?:\s[^\r\n]*)?)/g)]
      if (results.length) {
        for (const m of results) upRows.value.push({ ip: m[1], result: m[2] })
      } else {
        upRows.value.push({ ip, result: raw.split('\n').filter(Boolean).slice(-1)[0] || '无输出' })
      }
      // 失败即停（预演文案不视为失败）
      if (/result=failed/i.test(raw)) { upRaw.value += '\n已按「失败即停」中止后续队列。'; break }
    }
  } catch (e: any) { upRaw.value = e?.message || String(e) } finally { upBusy.value = false }
}
async function upgradeGray() {
  if (!upTargets.value.length) return
  upRows.value = []
  upRaw.value = ''
  await runUpgrade(upTargets.value.slice(0, 1))
}
async function upgradeQueue() {
  if (upTargets.value.length < 2) { upRaw.value = '请先灰度首台，再执行后续队列。'; return }
  await runUpgrade(upTargets.value.slice(1))
}
async function readVersion() {
  if (!upTargets.value.length) return
  opsIp.value = upTargets.value[0]
  upRaw.value = ''
  upBusy.value = true
  try {
    const r = await runAction(upTargets.value[0], `-Auth ${auth()}`)
    upRaw.value = r?.raw || ''
  } catch (e: any) { upRaw.value = e?.message || String(e) } finally { upBusy.value = false }
}
function exportUpgrade() {
  if (!upRows.value.length) return
  downloadText(`摄像头批量升级-${stamp()}.txt`,
    `固件 ${firmware.value}\n目标 ${upTargets.value.join(', ')}\n\nIP\t结果\n${upRows.value.map(r => `${r.ip}\t${r.result}`).join('\n')}\n\n${upRaw.value}`)
}

function exportReport() {
  if (!d.value) return
  const rows = d.value.devices.map(c => `${c.ip}\t${c.brand}\t${c.name}\t${c.ports}\t${c.method}`).join('\n')
  downloadText(`摄像头扫描-${stamp()}.txt`, `发现 ${d.value.found} 台\n\nIP\t品牌\t名称\t端口\t发现方式\n${rows}\n\n${result.value?.raw || ''}`)
}
</script>

<style scoped>
/* 深色海军蓝 + 青绿/紫；浅色主题经 :root[data-theme='light'] 覆盖同一组变量 */
.ca {
  --ca-bg0: #0d1b31;
  --ca-bg1: #0a1424;
  --ca-panel: #10203a;
  --ca-panel2: #16294a;
  --ca-inset: #0b1830;
  --ca-line: rgba(126, 166, 222, 0.16);
  --ca-line2: rgba(126, 166, 222, 0.32);
  --ca-text: #e9f1fc;
  --ca-muted: #92a9ca;
  --ca-cyan: #2dd4bf;
  --ca-cyan2: #22d3ee;
  --ca-cyan-soft: rgba(45, 212, 191, 0.13);
  --ca-purple: #a78bfa;
  --ca-purple-soft: rgba(167, 139, 250, 0.16);
  --ca-green: #34d399;
  --ca-amber: #fbbf24;
  --ca-rose: #fb7185;
  --ca-btn-text: #0b1322;
  --ca-on-tag: #071322;
  --ca-b1: #38bdf8;
  --ca-b2: #fbbf24;
  --ca-b3: #fb7185;
  --ca-b4: #34d399;
  --ca-b5: #a78bfa;
  --ca-b6: #fb923c;
  --ca-b7: #2dd4bf;
  --ca-b8: #94a3b8;

  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--ca-line);
  border-radius: 12px;
  background: linear-gradient(180deg, var(--ca-bg0), var(--ca-bg1));
  color: var(--ca-text);
  font-size: 12px;
  min-width: 0;
}
:root[data-theme='light'] .ca {
  --ca-bg0: #f5f8fd;
  --ca-bg1: #edf2fa;
  --ca-panel: #ffffff;
  --ca-panel2: #f0f4fb;
  --ca-inset: #f6f9fd;
  --ca-line: rgba(28, 60, 110, 0.14);
  --ca-line2: rgba(28, 60, 110, 0.3);
  --ca-text: #17253d;
  --ca-muted: #52658a;
  --ca-cyan: #0d9488;
  --ca-cyan2: #0891b2;
  --ca-cyan-soft: rgba(13, 148, 136, 0.1);
  --ca-purple: #7c3aed;
  --ca-purple-soft: rgba(124, 58, 237, 0.1);
  --ca-green: #047857;
  --ca-amber: #b45309;
  --ca-rose: #e11d48;
  --ca-btn-text: #ffffff;
  --ca-on-tag: #ffffff;
  --ca-b1: #0284c7;
  --ca-b2: #b45309;
  --ca-b3: #be123c;
  --ca-b4: #047857;
  --ca-b5: #6d28d9;
  --ca-b6: #c2410c;
  --ca-b7: #0f766e;
  --ca-b8: #475569;
}

.ca :is(button, input, select):focus-visible {
  outline: 2px solid var(--ca-cyan2);
  outline-offset: 2px;
}

/* ── 参数卡 ── */
.ca-ctrl {
  border: 1px solid var(--ca-line);
  background: var(--ca-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.ca-row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.ca-row label { display: flex; align-items: center; gap: 5px; font-size: 11px; color: var(--ca-muted); white-space: nowrap; }
.ca-inp {
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--ca-line2);
  border-radius: 7px;
  background: var(--ca-panel2);
  color: var(--ca-text);
  font-size: 12px;
  font-family: inherit;
  outline: none;
  min-width: 0;
}
.ca-inp:focus { border-color: var(--ca-cyan2); }
.ca-inp:disabled { opacity: .5; cursor: not-allowed; }
.ca-inp.grow { flex: 1 1 180px; width: auto; min-width: 150px; }
.ca-inp.sel { width: 150px; }
.ca-inp.num { width: 64px; }
.ca-unit { font-size: 11px; color: var(--ca-muted); }
.ca-actions { display: inline-flex; gap: 6px; margin-left: auto; }
.ca-btn {
  height: 28px;
  padding: 0 14px;
  border: 1px solid var(--ca-line2);
  border-radius: 7px;
  background: transparent;
  color: var(--ca-text);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  transition: background-color .15s ease, border-color .15s ease, box-shadow .15s ease;
}
.ca-btn:hover:not(:disabled) { background: var(--ca-panel2); }
.ca-btn:disabled { opacity: .45; cursor: not-allowed; }
.ca-btn.primary {
  background: linear-gradient(135deg, var(--ca-purple), var(--ca-cyan));
  border-color: transparent;
  color: var(--ca-btn-text);
  font-weight: 700;
}
.ca-btn.primary:hover:not(:disabled) { box-shadow: 0 0 14px color-mix(in srgb, var(--ca-cyan) 45%, transparent); }
.ca-hint { margin: 8px 0 0; font-size: 11px; color: var(--ca-muted); }
.ca-tip { margin: 6px 0 0; font-size: 11px; line-height: 1.5; color: var(--ca-muted); }
.ca-err {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin: 8px 0 0;
  padding: 7px 10px;
  border-radius: 8px;
  font-size: 12px;
  color: var(--ca-rose);
  background: color-mix(in srgb, var(--ca-rose) 10%, transparent);
  border: 1px solid color-mix(in srgb, var(--ca-rose) 35%, transparent);
}

/* ── 进度 ── */
.ca-prog-sec { padding: 0 2px; }
.ca-prog { height: 6px; border-radius: 3px; background: var(--ca-panel2); border: 1px solid var(--ca-line); overflow: hidden; }
.ca-prog i {
  position: relative;
  display: block;
  height: 100%;
  border-radius: 3px;
  background: linear-gradient(90deg, var(--ca-purple), var(--ca-cyan));
  transition: width .4s ease;
  overflow: hidden;
}
.ca-prog i.live::after {
  content: '';
  position: absolute;
  inset: 0;
  background: linear-gradient(90deg, transparent, rgba(255, 255, 255, .35), transparent);
  transform: translateX(-100%);
  animation: ca-sweep 1.6s ease-in-out infinite;
}
@keyframes ca-sweep { to { transform: translateX(100%); } }

/* ── KPI ── */
.ca-kpis { display: grid; grid-template-columns: repeat(4, 1fr); gap: 8px; }
.ca-kpi {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 10px;
  border: 1px solid var(--ca-line);
  border-radius: 10px;
  background: var(--ca-panel);
  min-width: 0;
}
.ca-kpi span { font-size: 10px; letter-spacing: .5px; color: var(--ca-muted); }
.ca-kpi b { font-size: 17px; font-family: var(--font-mono); line-height: 1.2; }
.ca-kpi small { font-size: 10px; font-family: var(--font-mono); color: var(--ca-muted); }
.ca-kpi b.ok { color: var(--ca-green); }
.ca-kpi b.cyan { color: var(--ca-cyan2); }

/* ── 品牌筛选 chips ── */
.ca-filters { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.ca-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border: 1px solid var(--ca-line2);
  border-radius: 999px;
  background: var(--ca-panel);
  color: var(--ca-muted);
  font-size: 11px;
  cursor: pointer;
  transition: background-color .15s ease, border-color .15s ease, color .15s ease;
}
.ca-chip i { width: 8px; height: 8px; border-radius: 50%; background: var(--c, var(--ca-cyan2)); }
.ca-chip b { font-family: var(--font-mono); font-weight: 600; }
.ca-chip.on { color: var(--ca-text); border-color: var(--c, var(--ca-cyan2)); background: color-mix(in srgb, var(--c, var(--ca-cyan2)) 16%, transparent); }
.ca-shown { margin-left: auto; font-size: 11px; color: var(--ca-muted); }

/* ── 面板通用 ── */
.ca-panel {
  display: flex;
  flex-direction: column;
  min-width: 0;
  border: 1px solid var(--ca-line);
  background: var(--ca-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.ca-sec {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 8px;
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 1px;
  text-transform: uppercase;
  color: var(--ca-muted);
}
.ca-sec-note { margin-left: auto; font-size: 10px; font-weight: 400; letter-spacing: 0; text-transform: none; }
.ca-count {
  margin-left: auto;
  padding: 1px 7px;
  border-radius: 999px;
  font-family: var(--font-mono);
  font-size: 10px;
  color: var(--ca-cyan2);
  background: color-mix(in srgb, var(--ca-cyan2) 12%, transparent);
}
.ca-empty {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  min-height: 96px;
  padding: 16px;
  color: var(--ca-muted);
  font-size: 12px;
}

/* ── 三列主体 ── */
.ca-body { display: grid; grid-template-columns: 1.35fr .85fr .95fr; gap: 10px; align-items: stretch; }
.ca-cards {
  flex: 1;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(168px, 1fr));
  gap: 8px;
  align-content: start;
  max-height: 360px;
  overflow-y: auto;
  padding: 4px;
}
.ca-dev {
  display: flex;
  flex-direction: column;
  gap: 2px;
  text-align: left;
  padding: 8px 10px;
  border: 1px solid var(--ca-line);
  border-left: 3px solid var(--accent, var(--ca-cyan));
  border-radius: 10px;
  background: var(--ca-panel2);
  color: var(--ca-text);
  font-size: 12px;
  cursor: pointer;
  overflow: hidden;
  transition: border-color .15s ease, background-color .15s ease, box-shadow .15s ease;
}
.ca-dev:hover { border-color: color-mix(in srgb, var(--accent) 50%, var(--ca-line)); background: color-mix(in srgb, var(--accent) 10%, var(--ca-panel2)); }
.ca-dev.on { border-color: var(--accent); background: color-mix(in srgb, var(--accent) 14%, var(--ca-panel2)); box-shadow: 0 4px 14px color-mix(in srgb, var(--accent) 22%, transparent); }
.ca-dev-top { display: flex; justify-content: space-between; align-items: baseline; gap: 6px; }
.ca-ip { font-family: var(--font-mono); font-size: 13px; font-weight: 700; }
.ca-brand { font-size: 10px; font-weight: 700; color: var(--accent); white-space: nowrap; }
.ca-model { margin-top: 3px; font-size: 12px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.ca-meta { display: flex; justify-content: space-between; gap: 6px; margin-top: 4px; font-size: 10.5px; color: var(--ca-muted); }
.ca-ports { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ca-meta .ok { color: var(--ca-green); white-space: nowrap; }
.ca-meta .bad { color: var(--ca-rose); white-space: nowrap; }
.ca-sub { margin-top: 3px; font-size: 10px; color: var(--ca-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

.ca-mid { display: flex; flex-direction: column; gap: 10px; min-width: 0; }
.ca-mid .ca-panel { flex: 1; }

/* ── 品牌圆环 ── */
.ca-donut-wrap { flex: 1; display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 12px; }
.ca-donut { flex: none; width: 176px; height: 176px; }
.ca-donut-track { fill: none; stroke: color-mix(in srgb, var(--ca-b8) 25%, transparent); stroke-width: 18; }
.ca-donut-seg { fill: none; stroke-width: 18; }
.ca-donut-num { fill: var(--ca-text); font-family: var(--font-mono); font-size: 26px; font-weight: 700; }
.ca-donut-cap { fill: var(--ca-muted); font-size: 10px; }
.ca-legend { flex: 1; min-width: 118px; list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 5px; }
.ca-legend li { display: flex; align-items: center; gap: 6px; font-size: 11px; color: var(--ca-muted); }
.ca-legend i { flex: none; width: 8px; height: 8px; border-radius: 2px; }
.ca-legend b { margin-left: auto; font-family: var(--font-mono); color: var(--ca-text); }
.ca-legend small { font-family: var(--font-mono); font-size: 10px; }

/* ── 端口分布 ── */
.ca-ports { display: flex; flex-direction: column; gap: 6px; }
.ca-portrow { display: grid; grid-template-columns: 44px 1fr 26px; align-items: center; gap: 8px; font-size: 11px; }
.ca-portnum { font-family: var(--font-mono); color: var(--ca-muted); }
.ca-portbar { height: 8px; border-radius: 4px; background: var(--ca-panel2); border: 1px solid var(--ca-line); overflow: hidden; }
.ca-portbar i { display: block; height: 100%; border-radius: 4px; background: linear-gradient(90deg, var(--ca-cyan2), var(--ca-purple)); }
.ca-portrow b { font-family: var(--font-mono); text-align: right; color: var(--ca-text); }

/* ── 设备详情 ── */
.ca-d-ip { font-family: var(--font-mono); font-size: 22px; font-weight: 800; line-height: 1.1; }
.ca-d-brand { margin: 2px 0 8px; font-size: 13px; }
.ca-d-tags { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 10px; }
.ca-tag { padding: 3px 8px; border-radius: 999px; font-size: 10.5px; font-weight: 700; color: var(--ca-on-tag); }
.ca-tag.ok { background: var(--ca-green); }
.ca-tag.bad { background: var(--ca-rose); }
.ca-tag.mute { background: var(--ca-panel2); color: var(--ca-muted); border: 1px solid var(--ca-line2); font-weight: 500; }
.ca-d-block { margin-bottom: 8px; }
.ca-k { margin-bottom: 2px; font-size: 10px; letter-spacing: .5px; color: var(--ca-muted); }
.ca-v { font-size: 12px; line-height: 1.5; word-break: break-all; user-select: text; -webkit-user-select: text; }
.ca-v.mono { font-family: var(--font-mono); font-size: 11px; }
.ca-logsec { margin-top: 10px; }
.ca-log {
  flex: 1;
  margin: 0;
  padding: 8px;
  border: 1px solid var(--ca-line);
  border-radius: 8px;
  background: var(--ca-inset);
  font-family: var(--font-mono);
  font-size: 10.5px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-all;
  min-height: 120px;
  max-height: 220px;
  overflow-y: auto;
  color: var(--ca-text);
  user-select: text;
  -webkit-user-select: text;
}

/* ── 响应式 ── */
@media (max-width: 1100px) {
  .ca-body { grid-template-columns: 1fr 1fr; }
  .ca-wall { grid-column: 1 / -1; }
}
@media (max-width: 900px) {
  .ca-kpis { grid-template-columns: repeat(2, 1fr); }
  .ca-actions { margin-left: 0; }
}
@media (max-width: 720px) {
  .ca-body { grid-template-columns: 1fr; }
  .ca-wall { grid-column: auto; }
  .ca-shown { margin-left: 0; flex-basis: 100%; }
}

@media (prefers-reduced-motion: reduce) {
  .ca *, .ca *::before, .ca *::after {
    animation-duration: .01ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: .01ms !important;
  }
}
.ca-preview { display: flex; flex-direction: column; gap: 6px; }
.ca-preview .ca-inp { width: 100%; box-sizing: border-box; }
.ca-cred { display: grid; grid-template-columns: 1fr 1fr; gap: 6px; }
.ca-pv-acts { display: flex; flex-wrap: wrap; gap: 6px; }
.ca-pv-hint { margin: 0; font-size: 11px; color: var(--ca-muted, #8b9bb4); line-height: 1.5; }
.ca-snap { width: 100%; border-radius: 8px; border: 1px solid rgba(148, 163, 184, .2); }
.ca-tabs { display: flex; gap: 4px; }
.ca-tab { padding: 5px 12px; border-radius: 6px; border: 1px solid transparent; background: transparent; color: var(--ca-muted, #8b9bb4); font-size: 12px; cursor: pointer; }
.ca-tab.on { color: var(--ca-text, #e8eef9); border-color: var(--ca-line, rgba(148, 163, 184, .3)); background: var(--ca-panel2, #162033); }
.ca-grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
@media (max-width: 900px) { .ca-grid2 { grid-template-columns: 1fr; } }
.ca-lab { display: flex; flex-direction: column; gap: 4px; font-size: 11px; color: var(--ca-muted, #8b9bb4); margin: 6px 0; }
.ca-lab.sm { max-width: 120px; }
.ca-check { display: flex; align-items: center; gap: 6px; font-size: 11px; color: var(--ca-muted, #8b9bb4); margin: 6px 0; }
.ca-check.row { display: flex; }
.ca-kv { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 6px; margin-top: 8px; }
.ca-kv > div { display: flex; flex-direction: column; gap: 2px; padding: 6px 8px; border-radius: 6px; background: var(--ca-panel2, #162033); }
.ca-kv b { font-size: 10px; color: var(--ca-muted, #8b9bb4); font-weight: 500; }
.ca-kv span { font-size: 12px; word-break: break-all; }
.ca-note { border: 1px solid var(--ca-line, rgba(148, 163, 184, .2)); border-radius: 10px; padding: 8px 12px; }
.ca-note summary { cursor: pointer; font-size: 11px; color: var(--ca-muted, #8b9bb4); }
.ca-sugs { margin: 8px 0 0; padding-left: 18px; font-size: 11px; color: var(--ca-muted, #8b9bb4); line-height: 1.7; }
.ca-up-list { display: flex; flex-direction: column; gap: 2px; max-height: 180px; overflow: auto; margin-bottom: 8px; }
.ca-tbl { width: 100%; border-collapse: collapse; font-size: 11px; }
.ca-tbl th, .ca-tbl td { padding: 4px 8px; border-bottom: 1px solid var(--ca-line, rgba(148, 163, 184, .15)); text-align: left; }
.ca-tbl th { color: var(--ca-muted, #8b9bb4); font-weight: 600; }
</style>