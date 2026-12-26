<template>
  <div class="sc">
    <!-- 页签 + 导出 -->
    <div class="sc-tabs" role="tablist" aria-label="子网计算页签">
      <button v-for="t in tabs" :key="t.key" type="button" role="tab" class="sc-tab" :class="{ active: tab === t.key }" :aria-selected="tab === t.key" @click="tab = t.key">{{ t.label }}</button>
      <span class="sc-tabs-gap"></span>
      <button type="button" class="sc-btn" :disabled="!hasResult" @click="exportReport">导出</button>
    </div>
    <p v-if="error" class="sc-err" role="alert"><span aria-hidden="true">⚠</span>{{ error }}</p>

    <!-- IPv4 -->
    <template v-if="tab === 'ipv4'">
      <section class="sc-ctrl">
        <div class="sc-row">
          <input v-model="cidr" class="sc-inp grow" placeholder="192.168.1.0/24" aria-label="IPv4 CIDR" @keyup.enter="calc" />
          <button type="button" class="sc-btn primary" @click="calc">计算</button>
        </div>
      </section>
      <section v-if="!detail" class="sc-panel sc-hero">
        <svg width="44" height="44" viewBox="0 0 48 48" fill="none" aria-hidden="true">
          <rect x="6" y="6" width="14" height="14" rx="3" stroke="currentColor" stroke-width="2" stroke-opacity=".7" />
          <rect x="28" y="6" width="14" height="14" rx="3" stroke="currentColor" stroke-width="2" stroke-opacity=".45" />
          <rect x="6" y="28" width="14" height="14" rx="3" stroke="currentColor" stroke-width="2" stroke-opacity=".45" />
          <rect x="28" y="28" width="14" height="14" rx="3" stroke="currentColor" stroke-width="2" stroke-opacity=".7" />
          <path d="M20 13h8M13 20v8M35 20v8M20 35h8" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-opacity=".6" />
        </svg>
        <p class="t">输入 CIDR 后点击「计算」</p>
        <p class="s">网络地址 · 掩码/反掩码 · 主机范围 · 32 位网络位可视化</p>
      </section>
      <template v-else>
        <p v-if="detail.error" class="sc-err" role="alert"><span aria-hidden="true">⚠</span>{{ detail.error }}</p>
        <div v-else class="sc-body">
          <div class="sc-card main">
            <div class="sc-big">{{ detail.network }}/{{ detail.prefix }}</div>
            <div class="sc-bits" aria-label="网络位 / 主机位">
              <span v-for="(b, i) in bits" :key="i" class="sc-bit" :class="{ on: b.on, oct: b.oct }" :title="`bit ${i}`"></span>
            </div>
            <div class="sc-bit-legend">
              <span class="net">网络位 {{ detail.prefix }}</span>
              <span class="host">主机位 {{ 32 - detail.prefix }}</span>
              <span>类别 {{ detail.class || '—' }}</span>
            </div>
          </div>
          <div class="sc-viz">
            <section class="sc-panel">
              <div class="sc-sec">地址构成</div>
              <div v-if="addrSegs.length" class="sc-donut-wrap">
                <svg class="sc-donut" width="176" height="176" viewBox="0 0 176 176" role="img" :aria-label="`地址构成：可用主机 ${detail.usable}，总地址 ${detail.totalHosts}`">
                  <circle class="sc-donut-track" cx="88" cy="88" r="64" />
                  <circle v-for="s in addrSegs" :key="s.label" class="sc-donut-seg" cx="88" cy="88" r="64" :style="{ stroke: s.color }" :stroke-dasharray="s.dash" :transform="`rotate(${s.angle} 88 88)`" />
                  <text class="sc-donut-num" x="88" y="86" text-anchor="middle" :style="{ fontSize: String(detail.totalHosts).length > 7 ? '15px' : '24px' }">{{ detail.totalHosts }}</text>
                  <text class="sc-donut-cap" x="88" y="103" text-anchor="middle">总地址</text>
                </svg>
                <ul class="sc-legend">
                  <li v-for="s in addrSegs" :key="s.label"><i :style="{ background: s.color }" aria-hidden="true"></i>{{ s.label }}<b>{{ s.count }}</b><small>{{ s.pct }}%</small></li>
                </ul>
              </div>
              <div v-else class="sc-empty">暂无数据</div>
            </section>
            <section class="sc-panel">
              <div class="sc-sec">网络字节</div>
              <svg v-if="octetBars.length" class="sc-chart" width="320" height="176" viewBox="0 0 320 176" role="img" aria-label="网络地址四个字节取值柱状图">
                <g v-for="f in [0, 0.5, 1]" :key="f">
                  <line class="sc-grid-line" x1="36" x2="308" :y1="142 - 124 * f" :y2="142 - 124 * f" />
                  <text class="sc-tick" x="30" :y="145 - 124 * f" text-anchor="end">{{ Math.round(255 * f) }}</text>
                </g>
                <line class="sc-axis" x1="36" x2="308" y1="142" y2="142" />
                <g v-for="b in octetBars" :key="b.label">
                  <rect :x="b.x" :y="b.y" :width="b.w" :height="b.h" rx="3" :style="{ fill: 'var(--sc-c2)' }">
                    <title>{{ b.label }} · {{ b.v }}</title>
                  </rect>
                  <text class="sc-val" :x="b.cx" :y="b.y - 5" text-anchor="middle">{{ b.v }}</text>
                  <text class="sc-tick" :x="b.cx" y="158" text-anchor="middle">{{ b.label }}</text>
                </g>
              </svg>
              <div v-else class="sc-empty">暂无数据</div>
            </section>
          </div>
          <div class="sc-grid">
            <div class="sc-card"><span>网络地址</span><b>{{ detail.network }}</b></div>
            <div class="sc-card"><span>广播地址</span><b>{{ detail.broadcast || '—' }}</b></div>
            <div class="sc-card"><span>子网掩码</span><b>{{ detail.netmask || '—' }}</b></div>
            <div class="sc-card"><span>反掩码</span><b>{{ detail.wildcard || '—' }}</b></div>
            <div class="sc-card"><span>可用主机</span><b>{{ detail.usable }}</b></div>
            <div class="sc-card"><span>主机范围</span><b>{{ detail.first }} — {{ detail.last }}</b></div>
          </div>
        </div>
      </template>
    </template>

    <!-- IPv6 -->
    <template v-else-if="tab === 'ipv6'">
      <section class="sc-ctrl">
        <div class="sc-row">
          <input v-model="cidr6" class="sc-inp grow" placeholder="2001:db8::/32" aria-label="IPv6 CIDR" @keyup.enter="calc6" />
          <button type="button" class="sc-btn primary" @click="calc6">计算</button>
        </div>
      </section>
      <section v-if="!detail6" class="sc-panel sc-hero">
        <svg width="44" height="44" viewBox="0 0 48 48" fill="none" aria-hidden="true">
          <circle cx="24" cy="24" r="18" stroke="currentColor" stroke-width="2" stroke-opacity=".5" />
          <ellipse cx="24" cy="24" rx="8" ry="18" stroke="currentColor" stroke-width="2" stroke-opacity=".7" />
          <path d="M6 24h36M9 15h30M9 33h30" stroke="currentColor" stroke-width="2" stroke-opacity=".4" />
        </svg>
        <p class="t">输入 IPv6 CIDR 后点击「计算」</p>
        <p class="s">网络前缀 · 地址数 · 首末地址 · 压缩形式</p>
      </section>
      <template v-else>
        <p v-if="detail6.error" class="sc-err" role="alert"><span aria-hidden="true">⚠</span>{{ detail6.error }}</p>
        <div v-else class="sc-grid">
          <div class="sc-card"><span>CIDR</span><b>{{ detail6.network }}/{{ detail6.prefix }}</b></div>
          <div class="sc-card"><span>网络前缀</span><b>{{ detail6.network }}</b></div>
          <div class="sc-card"><span>前缀长度</span><b>/{{ detail6.prefix }}</b></div>
          <div class="sc-card"><span>掩码</span><b>{{ detail6.netmask || '—' }}</b></div>
          <div class="sc-card"><span>地址数</span><b>{{ detail6.totalHosts }}</b></div>
          <div class="sc-card"><span>首地址</span><b>{{ detail6.first }}</b></div>
          <div class="sc-card"><span>末地址</span><b>{{ detail6.last }}</b></div>
          <div class="sc-card"><span>压缩形式</span><b>{{ detail6.compressed || detail6.network }}</b></div>
        </div>
      </template>
    </template>

    <!-- 路由汇总 -->
    <template v-else-if="tab === 'summary'">
      <section class="sc-ctrl">
        <div class="sc-row">
          <button type="button" class="sc-btn primary" @click="doSum">汇总</button>
          <span class="sc-hint">每行一条 IPv4 CIDR，自动聚合为超网</span>
        </div>
        <textarea v-model="sumInput" class="sc-area" rows="5" placeholder="192.168.0.0/24&#10;192.168.1.0/24&#10;192.168.2.0/24" aria-label="待汇总 CIDR 列表"></textarea>
      </section>
      <section v-if="!sumRows.length" class="sc-panel sc-hero">
        <svg width="44" height="44" viewBox="0 0 48 48" fill="none" aria-hidden="true">
          <path d="M8 12h12M8 24h12M8 36h12" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-opacity=".5" />
          <path d="M20 12c8 0 8 12 14 12M20 24h14M20 36c8 0 8-12 14-12" stroke="currentColor" stroke-width="2" stroke-opacity=".7" />
          <circle cx="38" cy="24" r="4" stroke="currentColor" stroke-width="2" />
        </svg>
        <p class="t">输入 CIDR 列表后点击「汇总」</p>
        <p class="s">相邻网段自动聚合 · 展示汇总路由与覆盖明细</p>
      </section>
      <template v-else>
        <div v-for="(s, i) in sumRows" :key="s.cidr + i" class="sc-body">
          <div class="sc-grid sum">
            <div class="sc-card main"><span>汇总路由</span><b class="sc-big">{{ s.cidr }}</b></div>
            <div class="sc-card"><span>前缀</span><b>/{{ s.prefix }}</b></div>
            <div class="sc-card"><span>覆盖条数</span><b>{{ s.count }}</b></div>
          </div>
          <section class="sc-panel">
            <div class="sc-sec">被覆盖网段<span class="sc-count">{{ (s.covered || []).length }}</span></div>
            <div class="sc-scroll">
              <table class="sc-tbl">
                <thead><tr><th>#</th><th>被覆盖网段</th></tr></thead>
                <tbody>
                  <tr v-for="(c, j) in s.covered || []" :key="c + j"><td>{{ j + 1 }}</td><td>{{ c }}</td></tr>
                </tbody>
              </table>
            </div>
          </section>
        </div>
      </template>
    </template>

    <!-- VLSM -->
    <template v-else-if="tab === 'vlsm'">
      <section class="sc-ctrl">
        <div class="sc-row">
          <input v-model="vlsmBase" class="sc-inp mid" placeholder="基网 CIDR" aria-label="VLSM 基网" />
          <button type="button" class="sc-btn primary" @click="doVLSM">分配</button>
          <span class="sc-hint">按需求从大到小分配变长子网</span>
        </div>
        <textarea v-model="vlsmReqs" class="sc-area" rows="4" placeholder="名称,主机数 每行一条" aria-label="VLSM 需求列表"></textarea>
      </section>
      <section v-if="!vlsmRows.length" class="sc-panel sc-hero">
        <svg width="44" height="44" viewBox="0 0 48 48" fill="none" aria-hidden="true">
          <rect x="6" y="10" width="36" height="8" rx="2" stroke="currentColor" stroke-width="2" stroke-opacity=".7" />
          <rect x="6" y="22" width="22" height="8" rx="2" stroke="currentColor" stroke-width="2" stroke-opacity=".5" />
          <rect x="6" y="34" width="14" height="8" rx="2" stroke="currentColor" stroke-width="2" stroke-opacity=".35" />
        </svg>
        <p class="t">填写基网与需求后点击「分配」</p>
        <p class="s">名称,主机数 每行一条 · 地址空间占用与分配占比可视化</p>
      </section>
      <template v-else>
        <section class="sc-panel">
          <div class="sc-sec">地址空间占用</div>
          <div class="sc-bar" role="img" aria-label="各网段地址空间占用比例">
            <div v-for="s in spaceSegs" :key="s.cidr + s.name" class="sc-seg" :style="{ width: s.pct + '%', background: s.color }" :title="`${s.name} ${s.cidr} · ${s.allocated}`">
              <span v-if="s.pct > 8">{{ s.name }}</span>
            </div>
          </div>
        </section>
        <div class="sc-vlsm-body">
          <section class="sc-panel">
            <div class="sc-sec">分配占比</div>
            <div v-if="vlsmSegs.length" class="sc-donut-wrap">
              <svg class="sc-donut" width="176" height="176" viewBox="0 0 176 176" role="img" aria-label="VLSM 分配占比">
                <circle class="sc-donut-track" cx="88" cy="88" r="64" />
                <circle v-for="s in vlsmSegs" :key="s.label" class="sc-donut-seg" cx="88" cy="88" r="64" :style="{ stroke: s.color }" :stroke-dasharray="s.dash" :transform="`rotate(${s.angle} 88 88)`" />
                <text class="sc-donut-num" x="88" y="86" text-anchor="middle">{{ vlsmTotal }}</text>
                <text class="sc-donut-cap" x="88" y="103" text-anchor="middle">已分配地址</text>
              </svg>
              <ul class="sc-legend">
                <li v-for="s in vlsmSegs" :key="s.label"><i :style="{ background: s.color }" aria-hidden="true"></i>{{ s.label }}<b>{{ s.count }}</b><small>{{ s.pct }}%</small></li>
              </ul>
            </div>
            <div v-else class="sc-empty">无成功分配</div>
          </section>
          <section class="sc-panel">
            <div class="sc-sec">分配明细<span class="sc-count">{{ vlsmRows.length }}</span></div>
            <div class="sc-scroll">
              <table class="sc-tbl">
                <thead><tr><th>序号</th><th>名称</th><th>需求</th><th>分配</th><th>CIDR</th><th>首主机</th><th>末主机</th><th>总主机</th><th>范围</th></tr></thead>
                <tbody>
                  <tr v-for="(r, i) in vlsmRows" :key="r.name + i">
                    <td class="muted">{{ i + 1 }}</td>
                    <td>{{ r.name }}</td>
                    <td>{{ r.need }}</td>
                    <td :class="{ bad: r.error }">{{ r.alloc || r.error }}</td>
                    <td>{{ r.network ? r.network + '/' + r.prefix : '—' }}</td>
                    <td class="mono">{{ bounds(r)?.first || '—' }}</td>
                    <td class="mono">{{ bounds(r)?.last || '—' }}</td>
                    <td class="mono">{{ bounds(r)?.total ?? '—' }}</td>
                    <td class="muted">{{ r.range || '—' }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </section>
        </div>
      </template>
    </template>

    <!-- 子网划分 -->
    <template v-else-if="tab === 'split'">
      <section class="sc-ctrl">
        <div class="sc-row">
          <input v-model="splitBase" class="sc-inp mid" placeholder="192.168.0.0/24" aria-label="基网 CIDR" />
          <label class="sc-field">新前缀
            <input v-model.number="splitPrefix" type="number" min="1" max="32" class="sc-inp num" />
          </label>
          <button type="button" class="sc-btn primary" @click="doSplit">划分</button>
          <span v-if="splitRows.length" class="sc-hint">共 {{ splitRows.length }} 个子网</span>
        </div>
      </section>
      <section v-if="!splitRows.length" class="sc-panel sc-hero">
        <svg width="44" height="44" viewBox="0 0 48 48" fill="none" aria-hidden="true">
          <rect x="6" y="8" width="36" height="10" rx="2" stroke="currentColor" stroke-width="2" stroke-opacity=".7" />
          <path d="M24 18v6M12 24v6M36 24v6M12 24h24" stroke="currentColor" stroke-width="2" stroke-opacity=".5" />
          <rect x="6" y="30" width="12" height="10" rx="2" stroke="currentColor" stroke-width="2" stroke-opacity=".5" />
          <rect x="30" y="30" width="12" height="10" rx="2" stroke="currentColor" stroke-width="2" stroke-opacity=".5" />
        </svg>
        <p class="t">输入基网与新前缀后点击「划分」</p>
        <p class="s">等长子网划分 · 子网块示意 · 完整明细表</p>
      </section>
      <template v-else>
        <section class="sc-panel">
          <div class="sc-sec">子网块示意（前 {{ Math.min(32, splitRows.length) }} 个）</div>
          <svg class="sc-chart" width="640" height="140" viewBox="0 0 640 140" role="img" aria-label="子网块示意图">
            <line class="sc-grid-line" x1="30" x2="630" y1="24" y2="24" />
            <line class="sc-axis" x1="30" x2="630" y1="112" y2="112" />
            <g v-for="b in splitBars" :key="b.i">
              <rect :x="b.x" :y="b.y" :width="b.w" :height="b.h" rx="2" :style="{ fill: 'var(--sc-c1)' }">
                <title>{{ b.cidr }}</title>
              </rect>
              <text class="sc-tick" :x="b.cx" y="126" text-anchor="middle">#{{ b.i }}</text>
            </g>
          </svg>
        </section>
        <section class="sc-panel">
          <div class="sc-sec">子网列表<span class="sc-count">{{ splitRows.length }}</span></div>
          <div class="sc-scroll">
            <table class="sc-tbl">
              <thead><tr><th>#</th><th>CIDR</th><th>网络</th><th>广播</th><th>主机范围</th></tr></thead>
              <tbody>
                <tr v-for="(r, i) in splitRows.slice(0, 256)" :key="r.network + i">
                  <td>{{ i + 1 }}</td>
                  <td>{{ r.network }}/{{ r.prefix }}</td>
                  <td>{{ r.network }}</td>
                  <td>{{ r.broadcast }}</td>
                  <td class="muted">{{ r.first }} — {{ r.last }}</td>
                </tr>
              </tbody>
            </table>
            <p v-if="splitRows.length > 256" class="sc-note">仅显示前 256 条，完整结果可导出查看。</p>
          </div>
        </section>
      </template>
    </template>

    <!-- 反掩码 -->
    <template v-else>
      <section class="sc-ctrl">
        <div class="sc-row">
          <input v-model="maskInput" class="sc-inp mid" placeholder="24 或 255.255.255.0" aria-label="前缀或掩码" @keyup.enter="doMask" />
          <button type="button" class="sc-btn primary" @click="doMask">转换</button>
          <span class="sc-hint">前缀 / 子网掩码 / 反掩码互转</span>
        </div>
      </section>
      <section v-if="!maskRes" class="sc-panel sc-hero">
        <svg width="44" height="44" viewBox="0 0 48 48" fill="none" aria-hidden="true">
          <path d="M10 16h20M10 24h28M10 32h16" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-opacity=".55" />
          <path d="M34 12l6 4-6 4M38 28l-6 4 6 4" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" stroke-opacity=".8" />
        </svg>
        <p class="t">输入前缀或掩码后点击「转换」</p>
        <p class="s">如 24、/24 或 255.255.255.0 · 附 32 位掩码可视化</p>
      </section>
      <template v-else>
        <p v-if="maskRes.error" class="sc-err" role="alert"><span aria-hidden="true">⚠</span>{{ maskRes.error }}</p>
        <div v-else class="sc-wild">
          <div class="sc-card highlight"><span>前缀</span><b>/{{ maskRes.prefix }}</b></div>
          <div class="sc-card"><span>子网掩码</span><b>{{ maskRes.mask }}</b></div>
          <div class="sc-card"><span>反掩码</span><b>{{ maskRes.wild }}</b></div>
          <div class="sc-bits-panel">
            <div class="sc-bits" aria-label="掩码位">
              <span v-for="(b, i) in wildBits" :key="i" class="sc-bit" :class="{ on: b.on, oct: b.oct }" :title="`bit ${i}`"></span>
            </div>
          </div>
        </div>
      </template>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NetopsSubnetDetail, NetopsSubnetSplit, NetopsVLSMAlloc, NetopsRouteSummarize, NetopsMaskConvert } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'

const tabs = [
  { key: 'ipv4', label: 'IPv4' },
  { key: 'ipv6', label: 'IPv6' },
  { key: 'summary', label: '路由汇总' },
  { key: 'vlsm', label: 'VLSM' },
  { key: 'split', label: '子网划分' },
  { key: 'wild', label: '反掩码' },
]
const tab = ref('ipv4')
const error = ref('')
const cidr = ref('192.168.1.0/24')
const detail = ref<any>(null)
const cidr6 = ref('2001:db8::/32')
const detail6 = ref<any>(null)
const splitBase = ref('192.168.0.0/24')
const splitPrefix = ref(26)
const splitRows = ref<any[]>([])
const vlsmBase = ref('10.0.0.0/16')
const vlsmReqs = ref('办公区,50\n监控,20\n访客,10')
const vlsmRows = ref<any[]>([])
const sumInput = ref('192.168.0.0/24\n192.168.1.0/24\n192.168.2.0/24\n192.168.3.0/24')
const sumRows = ref<any[]>([])
const maskInput = ref('24')
const maskRes = ref<any>(null)
const hasResult = computed(() => !!(detail.value || detail6.value || splitRows.value.length || vlsmRows.value.length || sumRows.value.length || maskRes.value))

// 32 位网络位条：前 prefix 位点亮，奇数字节降低透明度区分
const bits = computed(() => {
  const n = detail.value?.prefix ?? 0
  return Array.from({ length: 32 }, (_, i) => ({ on: i < n, oct: Math.floor(i / 8) % 2 === 1 }))
})
const wildBits = computed(() => {
  const n = Number(maskRes.value?.prefix) || 0
  return Array.from({ length: 32 }, (_, i) => ({ on: i < n, oct: Math.floor(i / 8) % 2 === 1 }))
})

// 圆环：dasharray 画弧，rotate 累加角度从 12 点方向顺时针排布
const DONUT_R = 64
const DONUT_C = 2 * Math.PI * DONUT_R
function mkSegs(list: { label: string; count: number; color: string }[]) {
  const items = list.filter(x => x.count > 0)
  const total = items.reduce((s, x) => s + x.count, 0)
  if (!total) return []
  let acc = 0
  return items.map(x => {
    const frac = x.count / total
    const len = frac * DONUT_C
    const gap = items.length > 1 ? Math.min(2.5, len * 0.3) : 0
    const draw = Math.max(len - gap, 0.5)
    const seg = { ...x, pct: Math.round(frac * 100), dash: `${draw} ${DONUT_C - draw}`, angle: acc * 360 - 90 }
    acc += frac
    return seg
  })
}
const addrSegs = computed(() => {
  if (!detail.value || detail.value.error) return []
  const usable = Number(detail.value.usable) || 0
  const total = Number(detail.value.totalHosts) || 0
  return mkSegs([
    { label: '可用主机', count: usable, color: 'var(--sc-c1)' },
    { label: '网络/广播', count: Math.max(0, total - usable), color: 'var(--sc-c7)' },
  ])
})
const octetBars = computed(() => {
  if (!detail.value || detail.value.error || detail.value.family !== 'IPv4') return []
  const vals = String(detail.value.network || '').split('.').map(Number)
  if (vals.length !== 4 || vals.some(v => Number.isNaN(v))) return []
  const slot = 272 / 4
  return vals.map((v, i) => {
    const h = Math.max(2, Math.round(v / 255 * 124))
    const x = 36 + i * slot + (slot - 36) / 2
    return { label: `第${i + 1}字节`, v, x, y: 142 - h, w: 36, h, cx: x + 18 }
  })
})
const vlsmAllocs = computed(() => vlsmRows.value.filter(r => !r.error && Number(r.alloc) > 0))
const vlsmTotal = computed(() => vlsmAllocs.value.reduce((s, r) => s + (Number(r.alloc) || 0), 0))
const VLSM_COLORS = ['var(--sc-c1)', 'var(--sc-c2)', 'var(--sc-c3)', 'var(--sc-c4)', 'var(--sc-c5)', 'var(--sc-c6)']
const vlsmSegs = computed(() => mkSegs(vlsmAllocs.value.map((r, i) => ({ label: r.name, count: Number(r.alloc) || 0, color: VLSM_COLORS[i % VLSM_COLORS.length] }))))
const spaceSegs = computed(() => {
  const total = vlsmTotal.value || 1
  return vlsmAllocs.value.map((r, i) => ({
    name: r.name,
    pct: Math.max(2, (Number(r.alloc) || 0) / total * 100),
    color: VLSM_COLORS[i % VLSM_COLORS.length],
    cidr: `${r.network}/${r.prefix}`,
    allocated: r.alloc,
  }))
})
const splitBars = computed(() => {
  const list = splitRows.value.slice(0, 32)
  if (!list.length) return []
  const slot = 600 / list.length
  const w = Math.min(16, slot * 0.62)
  return list.map((r, i) => {
    const x = 30 + i * slot + (slot - w) / 2
    return { i: i + 1, cidr: `${r.network}/${r.prefix}`, x, y: 24, w, h: 88, cx: x + w / 2 }
  })
})

async function calc() {
  error.value = ''
  try {
    const d = await NetopsSubnetDetail(cidr.value.trim())
    if (d && d.family === 'IPv6') { detail6.value = d; tab.value = 'ipv6' } else { detail.value = d }
  } catch (e: any) { detail.value = null; error.value = e?.message || String(e) }
}
async function calc6() {
  error.value = ''
  try {
    const d = await NetopsSubnetDetail(cidr6.value.trim())
    if (d && d.family === 'IPv4') { detail.value = d; tab.value = 'ipv4' } else { detail6.value = d }
  } catch (e: any) { detail6.value = null; error.value = e?.message || String(e) }
}
async function doSplit() {
  error.value = ''
  try { splitRows.value = (await NetopsSubnetSplit(splitBase.value.trim(), splitPrefix.value)) || [] } catch (e: any) { splitRows.value = []; error.value = e?.message || String(e) }
}
// 由后端返回的网段/前缀推导首末可用主机与总地址数（/31、/32 按点对点特例）
function bounds(r: any): { first: string; last: string; total: number } | null {
  const p = Number(r?.prefix)
  if (!r?.network || !Number.isFinite(p) || p < 0 || p > 32) return null
  const parts = String(r.network).split('.').map(Number)
  if (parts.length !== 4 || parts.some(n => !Number.isFinite(n) || n < 0 || n > 255)) return null
  const ip = (((parts[0] << 24) >>> 0) + (parts[1] << 16) + (parts[2] << 8) + parts[3]) >>> 0
  const size = Math.pow(2, 32 - p)
  const first = p >= 31 ? ip : (ip + 1) >>> 0
  const last = p >= 31 ? (ip + size - 1) >>> 0 : (ip + size - 2) >>> 0
  const f = (n: number) => [(n >>> 24) & 255, (n >>> 16) & 255, (n >>> 8) & 255, n & 255].join('.')
  return { first: f(first), last: f(last), total: size }
}

async function doVLSM() {
  error.value = ''
  const reqs = vlsmReqs.value.split('\n').map(l => l.trim()).filter(Boolean).map(l => {
    const [name, n] = l.split(',')
    return { name: (name || '').trim(), hosts: parseInt((n || '0').trim(), 10) || 0 }
  }).filter(r => r.hosts > 0)
  try { vlsmRows.value = (await NetopsVLSMAlloc(vlsmBase.value.trim(), reqs)) || [] } catch (e: any) { vlsmRows.value = []; error.value = e?.message || String(e) }
}
async function doSum() {
  error.value = ''
  try { sumRows.value = (await NetopsRouteSummarize(sumInput.value.split('\n').map(l => l.trim()).filter(Boolean))) || [] } catch (e: any) { sumRows.value = []; error.value = e?.message || String(e) }
}
async function doMask() {
  error.value = ''
  try { maskRes.value = await NetopsMaskConvert(maskInput.value.trim()) } catch (e: any) { maskRes.value = null; error.value = e?.message || String(e) }
}
function exportReport() {
  const parts: string[] = [`子网计算 · ${tabs.find(t => t.key === tab.value)?.label}`]
  if (detail.value) parts.push(JSON.stringify(detail.value, null, 2))
  if (detail6.value) parts.push(JSON.stringify(detail6.value, null, 2))
  if (splitRows.value.length) parts.push(`划分 ${splitRows.value.length} 个子网\n` + splitRows.value.map(r => `${r.network}/${r.prefix}\t${r.broadcast}\t${r.first}-${r.last}`).join('\n'))
  if (vlsmRows.value.length) parts.push('VLSM\n' + vlsmRows.value.map(r => `${r.name}\t需求${r.need}\t分配${r.alloc || r.error}\t${r.network || ''}/${r.prefix || ''}`).join('\n'))
  if (sumRows.value.length) parts.push('路由汇总\n' + sumRows.value.map(r => `${r.cidr}\t覆盖${r.count}\t${r.covered.join(',')}`).join('\n'))
  if (maskRes.value) parts.push(JSON.stringify(maskRes.value))
  downloadText(`子网计算-${stamp()}.txt`, parts.join('\n\n'))
}
</script>

<style scoped>
/* 深色海军蓝 + 青绿/紫；浅色主题经 :root[data-theme='light'] 覆盖同一组变量 */
.sc {
  --sc-bg0: #0d1b31;
  --sc-bg1: #0a1424;
  --sc-panel: #10203a;
  --sc-panel2: #16294a;
  --sc-inset: #0b1830;
  --sc-line: rgba(126, 166, 222, 0.16);
  --sc-line2: rgba(126, 166, 222, 0.32);
  --sc-text: #e9f1fc;
  --sc-muted: #92a9ca;
  --sc-cyan: #2dd4bf;
  --sc-cyan2: #22d3ee;
  --sc-purple: #a78bfa;
  --sc-rose: #fb7185;
  --sc-on-accent: #05131f;
  --sc-c1: #2dd4bf;
  --sc-c2: #38bdf8;
  --sc-c3: #fbbf24;
  --sc-c4: #fb923c;
  --sc-c5: #a78bfa;
  --sc-c6: #34d399;
  --sc-c7: #94a3b8;

  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--sc-line);
  border-radius: 12px;
  background: linear-gradient(180deg, var(--sc-bg0), var(--sc-bg1));
  color: var(--sc-text);
  font-size: 12px;
  min-width: 0;
}
:root[data-theme='light'] .sc {
  --sc-bg0: #f5f8fd;
  --sc-bg1: #edf2fa;
  --sc-panel: #ffffff;
  --sc-panel2: #f0f4fb;
  --sc-inset: #f6f9fd;
  --sc-line: rgba(28, 60, 110, 0.14);
  --sc-line2: rgba(28, 60, 110, 0.3);
  --sc-text: #17253d;
  --sc-muted: #52658a;
  --sc-cyan: #0d9488;
  --sc-cyan2: #0891b2;
  --sc-purple: #7c3aed;
  --sc-rose: #e11d48;
  --sc-on-accent: #ffffff;
  --sc-c1: #0d9488;
  --sc-c2: #0284c7;
  --sc-c3: #d97706;
  --sc-c4: #ea580c;
  --sc-c5: #7c3aed;
  --sc-c6: #059669;
  --sc-c7: #64748b;
}
.sc :is(button, input, select, textarea):focus-visible {
  outline: 2px solid var(--sc-cyan2);
  outline-offset: 2px;
}

/* ── 页签 ── */
.sc-tabs {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 3px;
  border: 1px solid var(--sc-line);
  border-radius: 10px;
  background: var(--sc-panel);
  overflow-x: auto;
}
.sc-tabs-gap { flex: 1; }
.sc-tab {
  appearance: none;
  border: 0;
  background: transparent;
  color: var(--sc-muted);
  font-size: 12px;
  font-weight: 600;
  padding: 7px 14px;
  border-radius: 8px;
  cursor: pointer;
  white-space: nowrap;
  transition: background-color .15s ease, color .15s ease;
}
.sc-tab:hover { color: var(--sc-text); background: var(--sc-panel2); }
.sc-tab.active {
  color: var(--sc-text);
  background: color-mix(in srgb, var(--sc-cyan) 15%, transparent);
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--sc-cyan) 35%, transparent);
}

/* ── 参数卡 / 控件 ── */
.sc-ctrl {
  display: flex;
  flex-direction: column;
  gap: 8px;
  border: 1px solid var(--sc-line);
  background: var(--sc-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.sc-row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.sc-field { display: flex; align-items: center; gap: 5px; font-size: 11px; color: var(--sc-muted); white-space: nowrap; }
.sc-hint { font-size: 11px; color: var(--sc-muted); }
.sc-inp {
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--sc-line2);
  border-radius: 7px;
  background: var(--sc-panel2);
  color: var(--sc-text);
  font-size: 12px;
  font-family: inherit;
  outline: none;
  min-width: 0;
}
.sc-inp:focus { border-color: var(--sc-cyan2); }
.sc-inp.grow { flex: 1; min-width: 180px; }
.sc-inp.mid { width: 220px; }
.sc-inp.num { width: 72px; }
.sc-area {
  width: 100%;
  border: 1px solid var(--sc-line2);
  border-radius: 8px;
  background: var(--sc-inset);
  color: var(--sc-text);
  padding: 8px;
  font-family: var(--font-mono, monospace);
  font-size: 12px;
  line-height: 1.5;
  resize: vertical;
  outline: none;
}
.sc-area:focus { border-color: var(--sc-cyan2); }
.sc-btn {
  height: 28px;
  padding: 0 14px;
  border: 1px solid var(--sc-line2);
  border-radius: 7px;
  background: transparent;
  color: var(--sc-text);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  transition: background-color .15s ease, border-color .15s ease, box-shadow .15s ease;
}
.sc-btn:hover:not(:disabled) { background: var(--sc-panel2); }
.sc-btn:disabled { opacity: .45; cursor: not-allowed; }
.sc-btn.primary {
  background: linear-gradient(135deg, var(--sc-cyan2), var(--sc-cyan));
  border-color: transparent;
  color: var(--sc-on-accent);
  font-weight: 700;
}
.sc-btn.primary:hover:not(:disabled) { box-shadow: 0 0 14px color-mix(in srgb, var(--sc-cyan2) 45%, transparent); }
.sc-err {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin: 0;
  padding: 7px 10px;
  border-radius: 8px;
  font-size: 12px;
  color: var(--sc-rose);
  background: color-mix(in srgb, var(--sc-rose) 10%, transparent);
  border: 1px solid color-mix(in srgb, var(--sc-rose) 35%, transparent);
}

/* ── 面板 / 卡片 ── */
.sc-body { display: flex; flex-direction: column; gap: 10px; }
.sc-panel {
  display: flex;
  flex-direction: column;
  min-width: 0;
  border: 1px solid var(--sc-line);
  background: var(--sc-panel);
  border-radius: 10px;
  padding: 10px 12px;
}
.sc-sec {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 8px;
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 1px;
  text-transform: uppercase;
  color: var(--sc-muted);
}
.sc-count {
  margin-left: auto;
  padding: 1px 7px;
  border-radius: 999px;
  font-family: var(--font-mono, monospace);
  font-size: 10px;
  color: var(--sc-cyan2);
  background: color-mix(in srgb, var(--sc-cyan2) 12%, transparent);
}
.sc-empty {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  min-height: 72px;
  padding: 16px;
  color: var(--sc-muted);
  font-size: 12px;
}
.sc-hero { align-items: center; justify-content: center; gap: 8px; padding: 36px 16px; text-align: center; }
.sc-hero svg { color: var(--sc-cyan2); opacity: .9; }
.sc-hero p { margin: 0; }
.sc-hero .t { font-size: 13px; font-weight: 600; color: var(--sc-text); }
.sc-hero .s { font-size: 11px; color: var(--sc-muted); }
.sc-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px; }
.sc-grid.sum { grid-template-columns: 1.4fr 1fr 1fr; }
.sc-card {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 10px 12px;
  border: 1px solid var(--sc-line);
  border-radius: 10px;
  background: var(--sc-panel);
  min-width: 0;
}
.sc-card span { font-size: 11px; color: var(--sc-muted); }
.sc-card b { font-family: var(--font-mono, monospace); font-size: 13px; word-break: break-all; }
.sc-card b.bad { color: var(--sc-rose); }
.sc-card.main { border-left: 3px solid var(--sc-cyan); }
.sc-card.highlight { border-left: 3px solid var(--sc-purple); }
.sc-big { font-size: 22px; font-weight: 800; font-family: var(--font-mono, monospace); color: var(--sc-cyan); line-height: 1.25; word-break: break-all; }
.sc-card .sc-big { font-size: 18px; }

/* ── 位条 ── */
.sc-bits { display: flex; gap: 2px; margin: 8px 0; flex-wrap: nowrap; overflow-x: auto; padding-bottom: 2px; }
.sc-bit {
  width: 10px;
  height: 16px;
  border-radius: 2px;
  background: var(--sc-panel2);
  border: 1px solid var(--sc-line);
  flex: 0 0 auto;
}
.sc-bit.on { background: var(--sc-cyan); border-color: var(--sc-cyan); }
.sc-bit.oct { opacity: .85; }
.sc-bit-legend { display: flex; flex-wrap: wrap; gap: 12px; font-size: 11px; color: var(--sc-muted); }
.sc-bit-legend .net { color: var(--sc-cyan); }
.sc-bit-legend .host { color: var(--sc-purple); }
.sc-bits-panel {
  grid-column: 1 / -1;
  border: 1px solid var(--sc-line);
  border-radius: 10px;
  background: var(--sc-panel);
  padding: 10px 12px;
}
.sc-bits-panel .sc-bits { margin: 0; }

/* ── 图表 ── */
.sc-viz { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
.sc-chart { display: block; width: 100%; height: auto; }
.sc-grid-line { stroke: var(--sc-line2); stroke-width: 1; stroke-dasharray: 3 4; }
.sc-axis { stroke: var(--sc-line2); stroke-width: 1; }
.sc-tick { fill: var(--sc-muted); font-family: var(--font-mono, monospace); font-size: 9px; }
.sc-val { fill: var(--sc-text); font-family: var(--font-mono, monospace); font-size: 10px; }
.sc-donut-wrap { flex: 1; display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 12px; }
.sc-donut { flex: none; width: 176px; height: 176px; }
.sc-donut-track { fill: none; stroke: color-mix(in srgb, var(--sc-c7) 25%, transparent); stroke-width: 18; }
.sc-donut-seg { fill: none; stroke-width: 18; }
.sc-donut-num { fill: var(--sc-text); font-family: var(--font-mono, monospace); font-size: 24px; font-weight: 700; }
.sc-donut-cap { fill: var(--sc-muted); font-size: 10px; }
.sc-legend { flex: 1; min-width: 118px; list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 5px; }
.sc-legend li { display: flex; align-items: center; gap: 6px; font-size: 11px; color: var(--sc-muted); }
.sc-legend i { flex: none; width: 8px; height: 8px; border-radius: 2px; }
.sc-legend b { margin-left: auto; font-family: var(--font-mono, monospace); color: var(--sc-text); }
.sc-legend small { font-family: var(--font-mono, monospace); font-size: 10px; }

/* ── VLSM 空间条 ── */
.sc-bar {
  display: flex;
  height: 28px;
  border-radius: 6px;
  overflow: hidden;
  background: var(--sc-panel2);
  border: 1px solid var(--sc-line);
}
.sc-seg {
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--sc-on-accent);
  font-size: 10px;
  font-weight: 600;
  min-width: 2px;
  overflow: hidden;
  white-space: nowrap;
}
.sc-vlsm-body { display: grid; grid-template-columns: 300px 1fr; gap: 10px; align-items: stretch; }

/* ── 反掩码 ── */
.sc-wild { display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px; }

/* ── 表格 ── */
.sc-scroll { max-height: 340px; overflow: auto; }
.sc-tbl { width: 100%; border-collapse: collapse; font-size: 12px; }
.sc-tbl th, .sc-tbl td {
  text-align: left;
  padding: 6px 8px;
  border-bottom: 1px solid var(--sc-line);
  font-family: var(--font-mono, monospace);
  vertical-align: top;
}
.sc-tbl th {
  color: var(--sc-muted);
  font-weight: 600;
  position: sticky;
  top: 0;
  background: var(--sc-panel);
  z-index: 1;
}
.sc-tbl td.muted { color: var(--sc-muted); }
.sc-tbl td.bad { color: var(--sc-rose); }
.sc-note { margin: 8px 0 0; font-size: 11px; color: var(--sc-muted); }

/* ── 响应式 ── */
@media (max-width: 1000px) {
  .sc-viz, .sc-vlsm-body { grid-template-columns: 1fr; }
  .sc-grid, .sc-grid.sum, .sc-wild { grid-template-columns: 1fr 1fr; }
}
@media (max-width: 640px) {
  .sc-grid, .sc-grid.sum, .sc-wild { grid-template-columns: 1fr; }
  .sc-inp.mid { width: 100%; }
}

@media (prefers-reduced-motion: reduce) {
  .sc *, .sc *::before, .sc *::after {
    animation-duration: .01ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: .01ms !important;
  }
}
</style>