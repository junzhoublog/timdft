<template>
  <div class="ct">
    <!-- 页签（父组件已有标题） -->
    <div class="ct-tabs" role="tablist" aria-label="连接测试工具切换">
      <button v-for="t in tabs" :key="t.key" type="button" role="tab" class="ct-tab" :class="{ active: tab === t.key }" :aria-selected="tab === t.key" @click="tab = t.key">{{ t.label }}</button>
    </div>

    <!-- ══ DNS 查询 ══ -->
    <section v-show="tab === 'dns'" class="ct-root">
      <div class="ct-panel">
        <div class="ct-sec">DNS 查询（系统解析器）</div>
        <div class="ct-row">
          <input v-model="domain" class="ct-inp grow" placeholder="域名" :disabled="busy" @keyup.enter="dns" />
          <button type="button" class="ct-btn primary" :disabled="busy" @click="dns">{{ busy ? '查询中…' : '查询' }}</button>
          <button type="button" class="ct-btn" :disabled="!dnsRes" @click="exp('DNS查询', dnsRes)">导出</button>
          <span v-if="busy" class="ct-pulse" aria-hidden="true"></span>
        </div>
        <p v-if="error" class="ct-err" role="alert">{{ error }}</p>
      </div>
      <div v-if="dnsRes" class="ct-kpi">
        <div><em>域名</em><b class="sm">{{ dnsRes.domain }}</b></div>
        <div><em>IPv4</em><b class="ok">{{ dnsIpv4.length }}</b></div>
        <div><em>IPv6</em><b>{{ dnsIpv6.length }}</b></div>
        <div><em>耗时</em><b>{{ dnsRes.elapsedMs.toFixed(1) }} ms</b></div>
      </div>
      <div class="ct-mid dns">
        <section class="ct-panel">
          <div class="ct-sec">记录类型占比</div>
          <div v-if="dnsSegs.length" class="ct-donut-wrap">
            <svg class="ct-donut" width="150" height="150" viewBox="0 0 176 176" role="img" aria-label="A 与 AAAA 记录占比">
              <circle class="ct-donut-track" cx="88" cy="88" r="64" />
              <circle v-for="s in dnsSegs" :key="s.label" class="ct-donut-seg" cx="88" cy="88" r="64" :style="{ stroke: s.color }" :stroke-dasharray="s.dash" :transform="`rotate(${s.angle} 88 88)`" />
              <text class="ct-donut-num" x="88" y="86" text-anchor="middle">{{ dnsRes.records.length }}</text>
              <text class="ct-donut-cap" x="88" y="103" text-anchor="middle">记录</text>
            </svg>
            <ul class="ct-legend">
              <li v-for="s in dnsSegs" :key="s.label"><i :style="{ background: s.color }" aria-hidden="true"></i>{{ s.label }}<b>{{ s.count }}</b></li>
            </ul>
          </div>
          <div v-else class="ct-empty">{{ busy ? '查询中…' : '暂无数据' }}</div>
        </section>
        <section class="ct-panel">
          <div class="ct-sec">近期查询耗时</div>
          <svg v-if="dnsHistBars.bars.length" class="ct-chart" :width="dnsHistBars.W" :height="dnsHistBars.H" :viewBox="`0 0 ${dnsHistBars.W} ${dnsHistBars.H}`" role="img" aria-label="近期查询耗时柱状图">
            <g v-for="f in [0, 0.5, 1]" :key="f">
              <line class="ct-grid" :x1="dnsHistBars.L" :x2="dnsHistBars.R" :y1="dnsHistBars.B - (dnsHistBars.B - dnsHistBars.T) * f" :y2="dnsHistBars.B - (dnsHistBars.B - dnsHistBars.T) * f" />
              <text class="ct-tick" :x="dnsHistBars.L - 5" :y="dnsHistBars.B - (dnsHistBars.B - dnsHistBars.T) * f + 3" text-anchor="end">{{ Math.round(dnsHistBars.max * f) }}</text>
            </g>
            <g v-for="b in dnsHistBars.bars" :key="b.label + b.x">
              <rect class="ct-vbar" :x="b.x" :y="b.y" :width="b.w" :height="b.h" rx="3" :style="{ fill: b.color }"><title>{{ b.title }} · {{ b.value.toFixed(1) }} ms</title></rect>
              <text class="ct-tick" :x="b.cx" :y="dnsHistBars.B + 12" text-anchor="middle">{{ b.label }}</text>
            </g>
            <text class="ct-tick" :x="dnsHistBars.L" y="10">ms</text>
          </svg>
          <div v-else class="ct-empty">查询后形成趋势</div>
        </section>
        <section class="ct-panel">
          <div class="ct-sec">解析结果</div>
          <div class="ct-list">
            <div v-for="r in dnsIpv4" :key="'4' + r" class="ct-chip v4"><span>A</span>{{ r }}</div>
            <div v-for="r in dnsIpv6" :key="'6' + r" class="ct-chip v6"><span>AAAA</span>{{ r }}</div>
            <div v-if="dnsRes && !dnsRes.records.length" class="ct-empty">无记录</div>
            <div v-if="!dnsRes" class="ct-empty">点击查询</div>
          </div>
        </section>
      </div>
    </section>

    <!-- ══ 站点测试 ══ -->
    <section v-show="tab === 'site'" class="ct-root">
      <div class="ct-panel">
        <div class="ct-sec">站点连通 · TCP 探测</div>
        <div class="ct-row">
          <input v-model="customHost" class="ct-inp grow" placeholder="自定义主机（可选），如 192.168.0.1:443" :disabled="busy" @keyup.enter="site" />
          <button type="button" class="ct-btn primary" :disabled="busy" @click="site">{{ busy ? '测试中…' : '开始测试' }}</button>
          <button type="button" class="ct-btn" :disabled="!siteRes.length" @click="exp('站点连通', siteRes)">导出</button>
          <span v-if="busy" class="ct-pulse" aria-hidden="true"></span>
        </div>
        <p v-if="error" class="ct-err" role="alert">{{ error }}</p>
      </div>
      <template v-if="siteRes.length">
        <div class="ct-kpi">
          <div><em>成功</em><b class="ok">{{ siteOk }}</b></div>
          <div><em>失败</em><b :class="siteRes.length - siteOk ? 'fail' : ''">{{ siteRes.length - siteOk }}</b></div>
          <div><em>平均延迟</em><b>{{ siteAvg.toFixed(1) }} ms</b></div>
          <div><em>总览</em><b :class="siteOk === siteRes.length ? 'ok' : 'fail'">{{ siteOk === siteRes.length ? '全通' : siteOk ? '有阻断' : '阻断' }}</b></div>
        </div>
        <div class="ct-steps">
          <div v-for="(r, i) in siteRes" :key="i" class="ct-step" :class="r.ok ? 'ok' : 'fail'">
            <span class="n">{{ i + 1 }}</span>
            <div><b>{{ r.name }}</b><em>{{ r.ok ? r.latencyMs.toFixed(1) + ' ms' : '阻断' }}</em></div>
          </div>
        </div>
        <div class="ct-mid site">
          <section class="ct-panel">
            <div class="ct-sec">延迟柱状</div>
            <svg v-if="siteBars.bars.length" class="ct-chart" :width="siteBars.W" :height="siteBars.H" :viewBox="`0 0 ${siteBars.W} ${siteBars.H}`" role="img" aria-label="站点延迟柱状图">
              <g v-for="f in [0, 0.5, 1]" :key="f">
                <line class="ct-grid" :x1="siteBars.L" :x2="siteBars.R" :y1="siteBars.B - (siteBars.B - siteBars.T) * f" :y2="siteBars.B - (siteBars.B - siteBars.T) * f" />
                <text class="ct-tick" :x="siteBars.L - 5" :y="siteBars.B - (siteBars.B - siteBars.T) * f + 3" text-anchor="end">{{ Math.round(siteBars.max * f) }}</text>
              </g>
              <g v-for="b in siteBars.bars" :key="b.label + b.x">
                <rect class="ct-vbar" :x="b.x" :y="b.y" :width="b.w" :height="b.h" rx="3" :style="{ fill: b.color }"><title>{{ b.title }} · {{ b.value.toFixed(1) }} ms</title></rect>
                <text class="ct-tick" :x="b.cx" :y="siteBars.B + 12" text-anchor="middle">{{ b.label }}</text>
              </g>
              <text class="ct-tick" :x="siteBars.L" y="10">ms</text>
            </svg>
            <div v-else class="ct-empty">{{ busy ? '测试中…' : '暂无数据' }}</div>
          </section>
          <section class="ct-panel">
            <div class="ct-sec">成败</div>
            <div v-if="siteSegs.length" class="ct-donut-wrap">
              <svg class="ct-donut" width="150" height="150" viewBox="0 0 176 176" role="img" aria-label="成功与失败占比">
                <circle class="ct-donut-track" cx="88" cy="88" r="64" />
                <circle v-for="s in siteSegs" :key="s.label" class="ct-donut-seg" cx="88" cy="88" r="64" :style="{ stroke: s.color }" :stroke-dasharray="s.dash" :transform="`rotate(${s.angle} 88 88)`" />
                <text class="ct-donut-num" x="88" y="86" text-anchor="middle">{{ siteRes.length }}</text>
                <text class="ct-donut-cap" x="88" y="103" text-anchor="middle">站点</text>
              </svg>
              <ul class="ct-legend">
                <li v-for="s in siteSegs" :key="s.label"><i :style="{ background: s.color }" aria-hidden="true"></i>{{ s.label }}<b>{{ s.count }}</b></li>
              </ul>
            </div>
            <div v-else class="ct-empty">{{ busy ? '测试中…' : '暂无数据' }}</div>
          </section>
          <section class="ct-panel">
            <div class="ct-sec">质量雷达</div>
            <svg v-if="siteRadar" class="ct-chart" :width="siteRadar.W" :height="siteRadar.H" :viewBox="`0 0 ${siteRadar.W} ${siteRadar.H}`" role="img" aria-label="站点质量雷达图">
              <polygon v-for="(ring, i) in siteRadar.rings" :key="i" class="ct-radar-ring" :points="ring" />
              <line v-for="(a, i) in siteRadar.axes" :key="'a' + i" class="ct-radar-axis" :x1="siteRadar.cx" :y1="siteRadar.cy" :x2="a.x" :y2="a.y" />
              <polygon class="ct-radar-area" :points="siteRadar.area" />
              <circle v-for="(p, i) in siteRadar.pts" :key="'p' + i" class="ct-radar-pt" :cx="p.x" :cy="p.y" r="3" />
              <text v-for="(l, i) in siteRadar.labels" :key="'l' + i" class="ct-tick" :x="l.x" :y="l.y" :text-anchor="l.anchor">{{ l.text }}</text>
            </svg>
            <div v-else class="ct-empty">{{ busy ? '测试中…' : '暂无数据' }}</div>
          </section>
        </div>
        <section class="ct-panel">
          <div class="ct-sec">明细</div>
          <div class="ct-table-wrap">
            <table class="ct-tbl">
              <thead><tr><th>项目</th><th>主机</th><th>端口</th><th>成功</th><th>时延 ms</th><th>详情</th></tr></thead>
              <tbody>
                <tr v-for="(r, i) in siteRes" :key="i">
                  <td>{{ r.name }}</td><td class="mono">{{ r.host }}</td><td class="mono">{{ r.port }}</td>
                  <td :class="r.ok ? 'ok' : 'fail'">{{ r.ok ? '是' : '否' }}</td>
                  <td class="mono">{{ r.latencyMs.toFixed(1) }}</td><td class="muted">{{ r.detail }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
      </template>
      <div v-else class="ct-hero"><p class="t">点击「开始测试」探测常用站点与自定义主机</p><p class="s">百度 / 阿里 DNS / 腾讯 DNS / 本机 22·3389 · 成败与延迟可视化</p></div>
    </section>

    <!-- ══ Telnet 端口 ══ -->
    <section v-show="tab === 'telnet'" class="ct-root">
      <div class="ct-panel">
        <div class="ct-sec">Telnet 端口 · TCP 握手可视化</div>
        <div class="ct-row">
          <input v-model="telnetHost" class="ct-inp grow" placeholder="主机，或 telnet 写法：www.baidu.com 80" :disabled="busy" @change="parseTelnet" @keyup.enter="telnet" />
          <input v-model.number="telnetPort" type="number" min="1" max="65535" class="ct-inp port" title="端口" :disabled="busy" />
          <input v-model.number="telnetTimeout" type="number" min="1" max="30" class="ct-inp port" title="超时秒" :disabled="busy" />
          <button type="button" class="ct-btn primary" :disabled="busy" @click="telnet">{{ busy ? '测试中…' : '测试' }}</button>
          <button type="button" class="ct-btn" :disabled="!telnetHistory.length" @click="exp('Telnet端口', telnetHistory)">导出</button>
        </div>
        <div class="ct-row">
          <button v-for="q in telnetQuick" :key="q.label" type="button" class="ct-btn sm" :disabled="busy" @click="telnetHost = q.host; telnetPort = q.port">{{ q.label }}</button>
        </div>
        <p v-if="error" class="ct-err" role="alert">{{ error }}</p>
      </div>
      <div v-if="telnetLatest" class="ct-kpi">
        <div><em>状态</em><b :class="telnetLatest.ok ? 'ok' : 'fail'">{{ telnetLatest.ok ? '连通' : '失败' }}</b></div>
        <div><em>目标</em><b class="sm">{{ telnetLatest.target }}</b></div>
        <div><em>延迟</em><b>{{ telnetLatest.ok ? telnetLatest.rttMs + ' ms' : '—' }}</b></div>
        <div><em>历史次数</em><b>{{ telnetHistory.length }}</b></div>
      </div>
      <div class="ct-mid telnet">
        <section class="ct-panel">
          <div class="ct-sec">握手延迟仪表</div>
          <svg v-if="telnetGauge" class="ct-gauge" width="200" height="150" viewBox="0 0 200 150" role="img" :aria-label="`握手延迟 ${telnetGauge.text}`">
            <path class="ct-gauge-track" :d="gaugeArc(100, 95, 70, -135, 135)" />
            <path v-if="telnetGauge.frac > 0" class="ct-gauge-fill" :d="gaugeArc(100, 95, 70, -135, -135 + 270 * telnetGauge.frac)" :style="{ stroke: telnetGauge.color }" />
            <text class="ct-gauge-num" x="100" y="92" text-anchor="middle" :style="{ fill: telnetGauge.color }">{{ telnetGauge.text }}</text>
            <text class="ct-gauge-cap" x="100" y="112" text-anchor="middle">0 – 1000 ms</text>
          </svg>
          <div v-else class="ct-empty">{{ busy ? '测试中…' : '等待测试' }}</div>
        </section>
        <section class="ct-panel">
          <div class="ct-sec">近期测试</div>
          <svg v-if="telnetHistBars.bars.length" class="ct-chart" :width="telnetHistBars.W" :height="telnetHistBars.H" :viewBox="`0 0 ${telnetHistBars.W} ${telnetHistBars.H}`" role="img" aria-label="近期测试延迟柱状图">
            <g v-for="f in [0, 0.5, 1]" :key="f">
              <line class="ct-grid" :x1="telnetHistBars.L" :x2="telnetHistBars.R" :y1="telnetHistBars.B - (telnetHistBars.B - telnetHistBars.T) * f" :y2="telnetHistBars.B - (telnetHistBars.B - telnetHistBars.T) * f" />
              <text class="ct-tick" :x="telnetHistBars.L - 5" :y="telnetHistBars.B - (telnetHistBars.B - telnetHistBars.T) * f + 3" text-anchor="end">{{ Math.round(telnetHistBars.max * f) }}</text>
            </g>
            <g v-for="b in telnetHistBars.bars" :key="b.label + b.x">
              <rect class="ct-vbar" :x="b.x" :y="b.y" :width="b.w" :height="b.h" rx="3" :style="{ fill: b.color }"><title>{{ b.title }} · {{ b.ok ? b.value + ' ms' : '失败' }}</title></rect>
              <text class="ct-tick" :x="b.cx" :y="telnetHistBars.B + 12" text-anchor="middle">{{ b.label }}</text>
            </g>
            <text class="ct-tick" :x="telnetHistBars.L" y="10">ms</text>
          </svg>
          <div v-else class="ct-empty">多次测试后显示趋势</div>
        </section>
      </div>
    </section>

    <!-- ══ MTU 测试 ══ -->
    <section v-show="tab === 'mtu'" class="ct-root">
      <div class="ct-panel">
        <div class="ct-sec">MTU 路径探测（Ping DF）</div>
        <div class="ct-row">
          <input v-model="mtuHost" class="ct-inp grow" placeholder="目标主机" :disabled="busy" @keyup.enter="mtu" />
          <button type="button" class="ct-btn primary" :disabled="busy" @click="mtu">{{ busy ? '探测中…' : '开始测试' }}</button>
          <button type="button" class="ct-btn" :disabled="!mtuRes" @click="exp('MTU探测', mtuRes)">导出</button>
          <span v-if="busy" class="ct-pulse" aria-hidden="true"></span>
        </div>
        <p v-if="error" class="ct-err" role="alert">{{ error }}</p>
      </div>
      <template v-if="mtuRes">
        <div class="ct-kpi">
          <div><em>最大 MTU</em><b class="ok">{{ mtuRes.maxMtu || '—' }}</b></div>
          <div><em>可达档位</em><b>{{ mtuOkCount }} / {{ mtuRes.rows.length }}</b></div>
          <div><em>目标</em><b class="sm">{{ mtuRes.host }}</b></div>
          <div><em>建议</em><b class="sm">{{ mtuRes.suggestion }}</b></div>
        </div>
        <div class="ct-mid mtu">
          <section class="ct-panel">
            <div class="ct-sec">各 MTU 可达性</div>
            <svg v-if="mtuBars.bars.length" class="ct-chart" :width="mtuBars.W" :height="mtuBars.H" :viewBox="`0 0 ${mtuBars.W} ${mtuBars.H}`" role="img" aria-label="各 MTU 档位可达性">
              <line class="ct-grid" :x1="mtuBars.L" :x2="mtuBars.R" :y1="mtuBars.B" :y2="mtuBars.B" />
              <line class="ct-grid" :x1="mtuBars.L" :x2="mtuBars.R" :y1="mtuBars.T" :y2="mtuBars.T" />
              <text class="ct-tick" :x="mtuBars.L - 5" :y="mtuBars.B + 3" text-anchor="end">断</text>
              <text class="ct-tick" :x="mtuBars.L - 5" :y="mtuBars.T + 3" text-anchor="end">通</text>
              <g v-for="b in mtuBars.bars" :key="b.label">
                <rect class="ct-vbar" :x="b.x" :y="b.y" :width="b.w" :height="b.h" rx="3" :style="{ fill: b.color }"><title>MTU {{ b.title }} · payload {{ b.payload }} · {{ b.ok ? '可达' : '不可达' }}</title></rect>
                <text class="ct-tick" :x="b.cx" :y="mtuBars.B + 12" text-anchor="middle">{{ b.label }}</text>
              </g>
              <text class="ct-tick" :x="mtuBars.L" y="10">MTU</text>
            </svg>
            <div v-else class="ct-empty">{{ busy ? '逐档探测中…' : '暂无数据' }}</div>
          </section>
          <section class="ct-panel">
            <div class="ct-sec">最大可用</div>
            <svg v-if="mtuGauge" class="ct-gauge" width="200" height="150" viewBox="0 0 200 150" role="img" :aria-label="`最大可用 MTU ${mtuRes.maxMtu}`">
              <path class="ct-gauge-track" :d="gaugeArc(100, 95, 70, -135, 135)" />
              <path class="ct-gauge-fill" :d="gaugeArc(100, 95, 70, -135, -135 + 270 * mtuGauge.frac)" :style="{ stroke: mtuGauge.color }" />
              <text class="ct-gauge-num" x="100" y="92" text-anchor="middle">{{ mtuRes.maxMtu }}</text>
              <text class="ct-gauge-cap" x="100" y="112" text-anchor="middle">最大 MTU · 500 – 1500</text>
            </svg>
            <div v-else class="ct-empty">{{ busy ? '探测中…' : '暂无数据' }}</div>
          </section>
          <section class="ct-panel">
            <div class="ct-sec">明细</div>
            <div class="ct-table-wrap">
              <table class="ct-tbl">
                <thead><tr><th>MTU</th><th>Payload</th><th>结果</th></tr></thead>
                <tbody>
                  <tr v-for="r in mtuRes.rows" :key="r.mtu" :class="{ best: r.mtu === mtuRes.maxMtu && r.ok }">
                    <td class="mono">{{ r.mtu }}</td><td class="mono">{{ r.payload }}</td><td :class="r.ok ? 'ok' : 'fail'">{{ r.ok ? '可达' : '不可达' }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </section>
        </div>
      </template>
      <div v-else class="ct-hero"><p class="t">输入目标主机后点击「开始测试」</p><p class="s">Don't-Fragment 逐档探测 · 找出路径最大 MTU</p></div>
    </section>

    <!-- ══ SSL 检查 ══ -->
    <section v-show="tab === 'ssl'" class="ct-root">
      <div class="ct-panel">
        <div class="ct-sec">SSL / TLS 证书可视化</div>
        <div class="ct-row">
          <input v-model="sslHost" class="ct-inp grow" placeholder="域名或 URL，如 www.baidu.com" :disabled="busy" @keyup.enter="ssl" />
          <button type="button" class="ct-btn primary" :disabled="busy" @click="ssl">{{ busy ? '检查中…' : '检查证书' }}</button>
          <button type="button" class="ct-btn" :disabled="!sslRes" @click="exp('SSL证书', sslRes)">导出</button>
          <span v-if="busy" class="ct-pulse" aria-hidden="true"></span>
        </div>
        <p v-if="error" class="ct-err" role="alert">{{ error }}</p>
      </div>
      <template v-if="sslRes">
        <p v-if="sslRes.error" class="ct-err" role="alert">{{ sslRes.error }}</p>
        <template v-else>
          <div class="ct-kpi">
            <div><em>健康度</em><b :class="sslHealth.cls">{{ sslHealth.label }}</b></div>
            <div><em>剩余天数</em><b :class="sslHealth.cls">{{ sslRes.daysLeft }}</b></div>
            <div><em>协议</em><b class="sm">{{ sslRes.protocol }}</b></div>
            <div><em>颁发者</em><b class="sm">{{ sslRes.issuer }}</b></div>
          </div>
          <div class="ct-mid ssl">
            <section class="ct-panel">
              <div class="ct-sec">有效期仪表</div>
              <svg v-if="sslGauge" class="ct-gauge" width="200" height="150" viewBox="0 0 200 150" role="img" :aria-label="`证书剩余有效期 ${sslRes.daysLeft} 天`">
                <path class="ct-gauge-track" :d="gaugeArc(100, 95, 70, -135, 135)" />
                <path v-if="sslGauge.frac > 0" class="ct-gauge-fill" :d="gaugeArc(100, 95, 70, -135, -135 + 270 * sslGauge.frac)" :style="{ stroke: sslGauge.color }" />
                <text class="ct-gauge-num" x="100" y="92" text-anchor="middle" :style="{ fill: sslGauge.color }">{{ sslRes.daysLeft }} 天</text>
                <text class="ct-gauge-cap" x="100" y="112" text-anchor="middle">剩余有效期 · 0 – 365</text>
              </svg>
              <div v-else class="ct-empty">{{ busy ? '拉取证书…' : '暂无数据' }}</div>
            </section>
            <section class="ct-panel">
              <div class="ct-sec">证书详情</div>
              <div class="ct-kv">
                <div><em>主机</em><b>{{ sslRes.host }}</b></div>
                <div><em>主题</em><b>{{ sslRes.subject }}</b></div>
                <div><em>颁发者</em><b>{{ sslRes.issuer }}</b></div>
                <div><em>有效期</em><b>{{ sslRes.notBefore }} ~ {{ sslRes.notAfter }}</b></div>
                <div><em>套件</em><b>{{ sslRes.cipher }}</b></div>
                <div><em>序列号</em><b class="muted">{{ sslRes.serial }}</b></div>
                <div><em>DNS 名</em><b class="muted">{{ (sslRes.dnsNames || []).join(', ') || '—' }}</b></div>
              </div>
            </section>
          </div>
        </template>
      </template>
      <div v-else class="ct-hero"><p class="t">输入域名后点击「检查证书」</p><p class="s">有效期 · 协议 · 颁发者 · 套件与 SAN 一目了然</p></div>
    </section>

    <!-- ══ 密码生成 ══ -->
    <section v-show="tab === 'pw'" class="ct-root">
      <div class="ct-panel">
        <div class="ct-sec">密码生成 · 强度可视化</div>
        <div class="ct-row">
          <label class="ct-field">长度<input v-model.number="pwLen" type="number" min="6" max="64" class="ct-inp port" /></label>
          <label class="ct-chk"><input v-model="pwUpper" type="checkbox" /> 大写</label>
          <label class="ct-chk"><input v-model="pwLower" type="checkbox" /> 小写</label>
          <label class="ct-chk"><input v-model="pwDigit" type="checkbox" /> 数字</label>
          <label class="ct-chk"><input v-model="pwSpecial" type="checkbox" /> 特殊</label>
          <button type="button" class="ct-btn primary" @click="genPw">生成</button>
          <button type="button" class="ct-btn" :disabled="!pw" @click="copyPw">{{ copied ? '已复制' : '复制' }}</button>
        </div>
      </div>
      <div class="ct-kpi">
        <div><em>强度</em><b :style="{ color: pwInfo.color }">{{ pwStrength }}</b></div>
        <div><em>长度</em><b>{{ pw.length }}</b></div>
        <div><em>字符集</em><b>{{ pwPool.length }}</b></div>
        <div><em>熵估计</em><b>{{ pwEntropy }} bit</b></div>
      </div>
      <div class="ct-pw-box">
        <div class="ct-pw mono">{{ pw || '—' }}</div>
        <div class="ct-pw-bar"><i :style="{ width: pwInfo.pct + '%', background: pwInfo.color }"></i></div>
      </div>
      <div class="ct-mid pw">
        <section class="ct-panel">
          <div class="ct-sec">强度仪表</div>
          <svg class="ct-gauge" width="200" height="150" viewBox="0 0 200 150" role="img" :aria-label="`密码强度 ${pwStrength}`">
            <path class="ct-gauge-track" :d="gaugeArc(100, 95, 70, -135, 135)" />
            <path class="ct-gauge-fill" :d="gaugeArc(100, 95, 70, -135, -135 + 270 * pwInfo.pct / 100)" :style="{ stroke: pwInfo.color }" />
            <text class="ct-gauge-num" x="100" y="92" text-anchor="middle" :style="{ fill: pwInfo.color }">{{ pwStrength }}</text>
            <text class="ct-gauge-cap" x="100" y="112" text-anchor="middle">熵 {{ pwEntropy }} bit</text>
          </svg>
        </section>
        <section class="ct-panel">
          <div class="ct-sec">字符集构成</div>
          <div v-if="pwSegs.length" class="ct-donut-wrap">
            <svg class="ct-donut" width="150" height="150" viewBox="0 0 176 176" role="img" aria-label="启用的字符集类别">
              <circle class="ct-donut-track" cx="88" cy="88" r="64" />
              <circle v-for="s in pwSegs" :key="s.label" class="ct-donut-seg" cx="88" cy="88" r="64" :style="{ stroke: s.color }" :stroke-dasharray="s.dash" :transform="`rotate(${s.angle} 88 88)`" />
              <text class="ct-donut-num" x="88" y="86" text-anchor="middle">{{ pwSegs.length }}</text>
              <text class="ct-donut-cap" x="88" y="103" text-anchor="middle">类别</text>
            </svg>
            <ul class="ct-legend">
              <li v-for="s in pwSegs" :key="s.label"><i :style="{ background: s.color }" aria-hidden="true"></i>{{ s.label }}</li>
            </ul>
          </div>
          <div v-else class="ct-empty">请至少勾选一类字符</div>
        </section>
        <section class="ct-panel">
          <div class="ct-sec">最近生成</div>
          <div class="ct-list">
            <div v-for="(p, i) in pwHistory" :key="i" class="ct-chip plain mono">{{ p }}</div>
            <div v-if="!pwHistory.length" class="ct-empty">点击生成</div>
          </div>
        </section>
      </div>
    </section>

    <!-- ══ 连接统计 ══ -->
    <section v-show="tab === 'stats'" class="ct-root">
      <div class="ct-panel">
        <div class="ct-sec">连接统计 · 多维可视化</div>
        <div class="ct-row">
          <button type="button" class="ct-btn primary" :disabled="busy" @click="stats">刷新统计</button>
          <button type="button" class="ct-btn" :disabled="busy || !statsRes" @click="showDetail = !showDetail">{{ showDetail ? '收起明细' : '详细统计' }}</button>
          <button type="button" class="ct-btn" :disabled="!statsRes" @click="exp('连接统计', statsRes)">导出</button>
          <span v-if="busy" class="ct-pulse" aria-hidden="true"></span>
          <span v-if="statsRes" class="ct-hint">TCP 连接快照 · Get-NetTCPConnection</span>
        </div>
        <p v-if="error" class="ct-err" role="alert">{{ error }}</p>
      </div>
      <template v-if="statsRes">
        <div class="ct-kpi">
          <div><em>总连接</em><b>{{ statsRes.total }}</b></div>
          <div><em>ESTABLISHED</em><b class="ok">{{ establishedCount }}</b></div>
          <div><em>TCP / UDP</em><b>{{ statsRes.total }} / 0</b></div>
          <div><em>远程 IP</em><b>{{ statsRes.uniqueRemote }}</b></div>
        </div>
        <div class="ct-mid stats">
          <section class="ct-panel">
            <div class="ct-sec">状态分布</div>
            <div v-if="stateSegs.length" class="ct-donut-wrap">
              <svg class="ct-donut" width="150" height="150" viewBox="0 0 176 176" role="img" aria-label="连接状态分布">
                <circle class="ct-donut-track" cx="88" cy="88" r="64" />
                <circle v-for="s in stateSegs" :key="s.label" class="ct-donut-seg" cx="88" cy="88" r="64" :style="{ stroke: s.color }" :stroke-dasharray="s.dash" :transform="`rotate(${s.angle} 88 88)`" />
                <text class="ct-donut-num" x="88" y="86" text-anchor="middle">{{ statsRes.total }}</text>
                <text class="ct-donut-cap" x="88" y="103" text-anchor="middle">连接</text>
              </svg>
              <ul class="ct-legend">
                <li v-for="s in stateSegs" :key="s.label"><i :style="{ background: s.color }" aria-hidden="true"></i>{{ s.label }}<b>{{ s.count }}</b></li>
              </ul>
            </div>
            <div v-else class="ct-empty">{{ busy ? '加载中…' : '暂无' }}</div>
          </section>
          <section class="ct-panel">
            <div class="ct-sec">服务端口命中</div>
            <svg v-if="serviceBars.bars.length" class="ct-chart" :width="serviceBars.W" :height="serviceBars.H" :viewBox="`0 0 ${serviceBars.W} ${serviceBars.H}`" role="img" aria-label="服务端口命中柱状图">
              <g v-for="f in [0, 0.5, 1]" :key="f">
                <line class="ct-grid" :x1="serviceBars.L" :x2="serviceBars.R" :y1="serviceBars.B - (serviceBars.B - serviceBars.T) * f" :y2="serviceBars.B - (serviceBars.B - serviceBars.T) * f" />
                <text class="ct-tick" :x="serviceBars.L - 5" :y="serviceBars.B - (serviceBars.B - serviceBars.T) * f + 3" text-anchor="end">{{ Math.round(serviceBars.max * f) }}</text>
              </g>
              <g v-for="b in serviceBars.bars" :key="b.label">
                <rect class="ct-vbar" :x="b.x" :y="b.y" :width="b.w" :height="b.h" rx="3" :style="{ fill: b.color }"><title>{{ b.label }} · {{ b.value }}</title></rect>
                <text class="ct-tick" :x="b.cx" :y="serviceBars.B + 12" text-anchor="middle">{{ b.label }}</text>
              </g>
            </svg>
            <div v-else class="ct-empty">无常见服务命中</div>
          </section>
          <section class="ct-panel">
            <div class="ct-sec">Top 远程 IP</div>
            <svg v-if="remoteBars.bars.length" class="ct-chart" :width="remoteBars.W" :height="remoteBars.H" :viewBox="`0 0 ${remoteBars.W} ${remoteBars.H}`" role="img" aria-label="Top 远程 IP 连接数">
              <g v-for="b in remoteBars.bars" :key="b.label">
                <text class="ct-hlab" :x="remoteBars.labelW" :y="b.y + 15" text-anchor="end">{{ b.label }}</text>
                <rect class="ct-htrack" :x="remoteBars.labelW + 4" :y="b.y + 6" :width="remoteBars.barW" height="11" rx="3" />
                <rect class="ct-hfill" :x="remoteBars.labelW + 4" :y="b.y + 6" :width="b.w" height="11" rx="3"><title>{{ b.label }} · {{ b.value }} 条连接</title></rect>
                <text class="ct-hval" :x="remoteBars.labelW + 8 + b.w" :y="b.y + 15">{{ b.value }}</text>
              </g>
            </svg>
            <div v-else class="ct-empty">{{ busy ? '加载中…' : '暂无' }}</div>
          </section>
        </div>
        <section v-if="showDetail" class="ct-panel">
          <div class="ct-sec">按远程 IP 明细</div>
          <div class="ct-table-wrap">
            <table class="ct-tbl">
              <thead><tr><th>远程 IP</th><th>连接数</th><th>远程端口</th><th>本地端口</th></tr></thead>
              <tbody>
                <tr v-for="r in detailRows" :key="r.remote">
                  <td class="mono">{{ r.remote }}</td><td class="mono">{{ r.count }}</td><td class="mono muted">{{ r.remotePorts }}</td><td class="mono muted">{{ r.localPorts }}</td>
                </tr>
                <tr v-if="!detailRows.length"><td colspan="4" class="ct-empty-cell">暂无明细</td></tr>
              </tbody>
            </table>
          </div>
        </section>
      </template>
      <div v-else class="ct-hero"><p class="t">点击「刷新统计」读取当前 TCP 连接</p><p class="s">状态分布 · 服务命中 · Top 远程 IP · 按远程聚合明细</p></div>
    </section>

    <!-- ══ 端口进程 ══ -->
    <section v-show="tab === 'ports'" class="ct-root">
      <div class="ct-panel ct-toolbar">
        <div class="ct-row">
          <input v-model="portFilter" class="ct-inp port" placeholder="端口筛选" :disabled="busy" @keyup.enter="ports" />
          <button type="button" class="ct-btn primary" :disabled="busy" @click="ports">{{ busy ? '刷新中…' : '刷新' }}</button>
          <button type="button" class="ct-btn" :disabled="!portRows.length" @click="exp('端口进程', portShown)">导出</button>
          <label class="ct-chk"><input v-model="onlyListen" type="checkbox" /> 仅监听</label>
          <label class="ct-chk"><input v-model="onlyKnown" type="checkbox" /> 仅已识别</label>
          <span v-if="busy" class="ct-pulse" aria-hidden="true"></span>
          <template v-if="portRows.length">
            <span class="ct-pill">共 {{ portRows.length }}</span>
            <span class="ct-pill ok">识别 {{ knownCount }}</span>
            <span class="ct-pill warn">LISTEN {{ listenCount }}</span>
            <span class="ct-pill">显示 {{ portShown.length }}</span>
          </template>
        </div>
        <p v-if="error" class="ct-err" role="alert">{{ error }}</p>
      </div>
      <div class="ct-body ports">
        <section class="ct-panel">
          <div class="ct-sec">端口 · 服务识别 · 进程</div>
          <div class="ct-table-wrap tall">
            <table v-if="portShown.length" class="ct-tbl">
              <thead><tr><th>协议</th><th>端口</th><th>服务</th><th>分类</th><th>本地</th><th>状态</th><th>PID</th><th>进程</th><th>风险</th></tr></thead>
              <tbody>
                <tr v-for="(r, i) in portShown" :key="i" :class="[{ listen: r.state === 'Listen' }, riskClass(r.risk)]">
                  <td>TCP</td><td class="mono port-num">{{ r.localPort || '—' }}</td>
                  <td :class="{ unk: r.service === '未识别' }">{{ r.service }}</td>
                  <td>{{ r.category }}</td><td class="mono muted">{{ r.local }}</td><td>{{ r.state }}</td>
                  <td class="mono">{{ r.pid }}</td><td class="mono">{{ r.process || '—' }}</td>
                  <td :class="r.risk === '高' ? 'fail' : r.risk === '中' ? 'warn' : 'ok'">{{ r.risk }}</td>
                </tr>
              </tbody>
            </table>
            <div v-else class="ct-empty">{{ busy ? '读取中…' : '无匹配数据' }}</div>
          </div>
        </section>
        <aside class="ct-charts">
          <section class="ct-panel">
            <div class="ct-sec">服务分布</div>
            <div v-if="svcSegs.length" class="ct-donut-wrap">
              <svg class="ct-donut" width="132" height="132" viewBox="0 0 176 176" role="img" aria-label="服务分布">
                <circle class="ct-donut-track" cx="88" cy="88" r="64" />
                <circle v-for="s in svcSegs" :key="s.label" class="ct-donut-seg" cx="88" cy="88" r="64" :style="{ stroke: s.color }" :stroke-dasharray="s.dash" :transform="`rotate(${s.angle} 88 88)`" />
                <text class="ct-donut-num" x="88" y="86" text-anchor="middle">{{ portShown.length }}</text>
                <text class="ct-donut-cap" x="88" y="103" text-anchor="middle">条目</text>
              </svg>
              <ul class="ct-legend">
                <li v-for="s in svcSegs" :key="s.label"><i :style="{ background: s.color }" aria-hidden="true"></i>{{ s.label }}<b>{{ s.count }}</b></li>
              </ul>
            </div>
            <div v-else class="ct-empty">—</div>
          </section>
          <section class="ct-panel">
            <div class="ct-sec">服务分类</div>
            <svg v-if="catBars.bars.length" class="ct-chart" :width="catBars.W" :height="catBars.H" :viewBox="`0 0 ${catBars.W} ${catBars.H}`" role="img" aria-label="服务分类柱状图">
              <g v-for="f in [0, 0.5, 1]" :key="f">
                <line class="ct-grid" :x1="catBars.L" :x2="catBars.R" :y1="catBars.B - (catBars.B - catBars.T) * f" :y2="catBars.B - (catBars.B - catBars.T) * f" />
                <text class="ct-tick" :x="catBars.L - 5" :y="catBars.B - (catBars.B - catBars.T) * f + 3" text-anchor="end">{{ Math.round(catBars.max * f) }}</text>
              </g>
              <g v-for="b in catBars.bars" :key="b.label">
                <rect class="ct-vbar" :x="b.x" :y="b.y" :width="b.w" :height="b.h" rx="3" :style="{ fill: b.color }"><title>{{ b.label }} · {{ b.value }}</title></rect>
                <text class="ct-tick" :x="b.cx" :y="catBars.B + 12" text-anchor="middle">{{ b.label }}</text>
              </g>
            </svg>
            <div v-else class="ct-empty">—</div>
          </section>
          <section class="ct-panel">
            <div class="ct-sec">进程 Top</div>
            <svg v-if="procBars.bars.length" class="ct-chart" :width="procBars.W" :height="procBars.H" :viewBox="`0 0 ${procBars.W} ${procBars.H}`" role="img" aria-label="进程连接数 Top">
              <g v-for="b in procBars.bars" :key="b.label">
                <text class="ct-hlab" :x="procBars.labelW" :y="b.y + 15" text-anchor="end">{{ b.label }}</text>
                <rect class="ct-htrack" :x="procBars.labelW + 4" :y="b.y + 6" :width="procBars.barW" height="11" rx="3" />
                <rect class="ct-hfill amber" :x="procBars.labelW + 4" :y="b.y + 6" :width="b.w" height="11" rx="3"><title>{{ b.title }} · {{ b.value }}</title></rect>
                <text class="ct-hval" :x="procBars.labelW + 8 + b.w" :y="b.y + 15">{{ b.value }}</text>
              </g>
            </svg>
            <div v-else class="ct-empty">—</div>
          </section>
        </aside>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { NetopsDnsLookup, NetopsSiteTest, NetopsConnTest, NetopsMtuProbe, NetopsSslCheck, NetopsConnStats, NetopsPortProcess } from '../../../bindings/github.com/junzhoublog/timdft/app'
import { downloadText, stamp } from './export'

const tabs = [
  { key: 'dns', label: 'DNS查询' }, { key: 'site', label: '站点测试' }, { key: 'telnet', label: 'Telnet端口' },
  { key: 'mtu', label: 'MTU测试' }, { key: 'ssl', label: 'SSL检查' }, { key: 'pw', label: '密码生成' },
  { key: 'stats', label: '连接统计' }, { key: 'ports', label: '端口进程' },
]
const tab = ref('dns')
const busy = ref(false)
const error = ref('')

// ── 图表几何 helpers（SVG 显式尺寸 + viewBox 等比缩放） ──
const PALETTE = ['var(--ct-cyan)', 'var(--ct-blue)', 'var(--ct-amber)', 'var(--ct-orange)', 'var(--ct-purple)', 'var(--ct-slate)', 'var(--ct-rose)', 'var(--ct-green)']
const DONUT_R = 64
const DONUT_C = 2 * Math.PI * DONUT_R
function donutSegs(list: { label: string; count: number; color: string }[]) {
  const items = list.filter(x => x.count > 0)
  const total = items.reduce((a, x) => a + x.count, 0)
  if (!total) return []
  let angle = -90
  return items.map(x => {
    const frac = x.count / total
    const seg = { ...x, pct: Math.round(frac * 100), dash: `${frac * DONUT_C} ${DONUT_C}`, angle }
    angle += frac * 360
    return seg
  })
}
type VItem = { label: string; value: number; color: string; title?: string; ok?: boolean; payload?: number;[k: string]: any }
function vbarLayout(items: VItem[], W = 300, H = 150) {
  const L = 36, R = W - 8, T = 14, B = H - 26
  const max = Math.max(1, ...items.map(i => i.value))
  const slot = (R - L) / Math.max(1, items.length)
  const bw = Math.min(34, slot * 0.62)
  const bars = items.map((it, i) => {
    const h = Math.max(2, Math.round((B - T) * it.value / max))
    const x = L + slot * i + (slot - bw) / 2
    return { ...it, x, y: B - h, h, w: bw, cx: x + bw / 2 }
  })
  return { bars, max, L, R, T, B, W, H }
}
function hbarLayout(items: VItem[], W = 300, rowH = 20, labelW = 92) {
  const max = Math.max(1, ...items.map(i => i.value))
  const barW = W - labelW - 40
  const bars = items.map((it, i) => ({ ...it, w: Math.max(3, Math.round(barW * it.value / max)), y: i * rowH }))
  return { bars, H: Math.max(40, items.length * rowH + 10), labelW, barW, W }
}
const gpt = (cx: number, cy: number, r: number, deg: number) => {
  const a = deg * Math.PI / 180
  return [cx + r * Math.sin(a), cy - r * Math.cos(a)]
}
function gaugeArc(cx: number, cy: number, r: number, a0: number, a1: number) {
  const [x0, y0] = gpt(cx, cy, r, a0)
  const [x1, y1] = gpt(cx, cy, r, a1)
  return `M ${x0.toFixed(1)} ${y0.toFixed(1)} A ${r} ${r} 0 ${a1 - a0 > 180 ? 1 : 0} 1 ${x1.toFixed(1)} ${y1.toFixed(1)}`
}
function radarLayout(labels: string[], values: number[], W = 220, H = 190) {
  const cx = W / 2, cy = H / 2 + 4, R = 62, n = labels.length
  const pt = (i: number, r: number) => {
    const a = 2 * Math.PI * i / n
    return { x: cx + r * Math.sin(a), y: cy - r * Math.cos(a) }
  }
  const rings = [0.25, 0.5, 0.75, 1].map(f => Array.from({ length: n }, (_, i) => { const p = pt(i, R * f); return `${p.x.toFixed(1)},${p.y.toFixed(1)}` }).join(' '))
  const axes = Array.from({ length: n }, (_, i) => pt(i, R))
  const pts = values.map((v, i) => pt(i, R * Math.min(100, Math.max(0, v)) / 100))
  const area = pts.map(p => `${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' ')
  const lab = labels.map((t, i) => {
    const p = pt(i, R + 15)
    const anchor = Math.abs(p.x - cx) < 8 ? 'middle' : p.x > cx ? 'start' : 'end'
    return { text: t.length > 7 ? t.slice(0, 7) + '…' : t, x: p.x, y: p.y + 3, anchor }
  })
  return { cx, cy, rings, axes, pts, area, labels: lab, W, H }
}

// ── DNS ──
const domain = ref('www.baidu.com')
const dnsRes = ref<any>(null)
const dnsHistory = ref<{ domain: string; ms: number; n: number }[]>([])
const dnsIpv4 = computed(() => (dnsRes.value?.records || []).filter((r: any) => r.type === 'A').map((r: any) => r.value))
const dnsIpv6 = computed(() => (dnsRes.value?.records || []).filter((r: any) => r.type === 'AAAA').map((r: any) => r.value))
const dnsSegs = computed(() => donutSegs([
  { label: 'A (IPv4)', count: dnsIpv4.value.length, color: 'var(--ct-cyan)' },
  { label: 'AAAA (IPv6)', count: dnsIpv6.value.length, color: 'var(--ct-blue)' },
]))
const dnsHistBars = computed(() => vbarLayout([...dnsHistory.value].reverse().map(h => ({
  label: h.domain.length > 8 ? h.domain.slice(0, 8) + '…' : h.domain, value: h.ms, color: 'var(--ct-cyan)', title: h.domain,
}))))
async function dns() {
  if (!domain.value.trim()) { error.value = '请输入要解析的域名'; return }
  await guard(async () => {
    dnsRes.value = await NetopsDnsLookup(domain.value.trim())
    if (dnsRes.value?.ok) {
      dnsHistory.value = [{ domain: dnsRes.value.domain, ms: dnsRes.value.elapsedMs, n: dnsRes.value.records.length }, ...dnsHistory.value].slice(0, 8)
    }
  })
}

// ── 站点 ──
const customHost = ref('')
const siteRes = ref<any[]>([])
const siteOk = computed(() => siteRes.value.filter(r => r.ok).length)
const siteAvg = computed(() => {
  const ok = siteRes.value.filter(r => r.ok)
  return ok.length ? ok.reduce((a, r) => a + r.latencyMs, 0) / ok.length : 0
})
const siteBars = computed(() => vbarLayout(siteRes.value.map(r => ({
  label: r.name.length > 6 ? r.name.slice(0, 6) + '…' : r.name,
  value: r.latencyMs, title: `${r.name} ${r.host}:${r.port}`,
  color: r.ok ? (r.latencyMs < 50 ? 'var(--ct-green)' : 'var(--ct-cyan)') : 'var(--ct-rose)',
})), 320, 160))
const siteSegs = computed(() => donutSegs([
  { label: '成功', count: siteOk.value, color: 'var(--ct-green)' },
  { label: '失败', count: siteRes.value.length - siteOk.value, color: 'var(--ct-rose)' },
]))
const siteRadar = computed(() => {
  const items = siteRes.value
  if (items.length < 3) return null
  const max = Math.max(...items.map(r => r.latencyMs || 0), 1)
  return radarLayout(items.map(r => r.name), items.map(r => r.ok ? Math.max(5, 100 - (r.latencyMs || max) / max * 80) : 0))
})
const site = () => guard(async () => { siteRes.value = await NetopsSiteTest(customHost.value.trim()) })

// ── Telnet ──
const telnetQuick = [
  { label: '百度 80', host: 'www.baidu.com', port: 80 },
  { label: '百度 443', host: 'www.baidu.com', port: 443 },
  { label: '本机 22', host: '127.0.0.1', port: 22 },
  { label: '本机 3389', host: '127.0.0.1', port: 3389 },
  { label: 'DNS 53', host: '8.8.8.8', port: 53 },
]
const telnetHost = ref('www.baidu.com')
const telnetPort = ref(80)
const telnetTimeout = ref(3)
const telnetHistory = ref<any[]>([])
const telnetLatest = computed(() => telnetHistory.value[0] || null)
function parseTelnet() {
  const m = telnetHost.value.trim().match(/^(\S+)\s+(\d{1,5})$/)
  if (m) {
    const p = Number(m[2])
    if (p >= 1 && p <= 65535) { telnetHost.value = m[1]; telnetPort.value = p }
  }
}
async function telnet() {
  parseTelnet()
  const host = telnetHost.value.trim()
  const port = Math.max(1, Math.min(65535, Math.round(telnetPort.value) || 80))
  await guard(async () => {
    const r = await NetopsConnTest(host, port, (telnetTimeout.value || 3) * 1000)
    telnetHistory.value.unshift({ target: r.target, ok: r.state === 'open', rttMs: r.rttMs || '—' })
    if (telnetHistory.value.length > 12) telnetHistory.value.pop()
  })
}
const telnetGauge = computed(() => {
  const r = telnetLatest.value
  if (!r) return null
  const ms = Number(r.rttMs) || 0
  const v = r.ok ? Math.min(ms, 1000) : 1000
  const color = r.ok ? (v < 50 ? 'var(--ct-green)' : v < 200 ? 'var(--ct-cyan)' : 'var(--ct-amber)') : 'var(--ct-rose)'
  return { frac: v / 1000, color, text: r.ok ? `${Math.round(v * 10) / 10} ms` : 'FAIL' }
})
const telnetHistBars = computed(() => vbarLayout([...telnetHistory.value].reverse().map(h => ({
  label: String(h.target).length > 9 ? String(h.target).slice(0, 9) + '…' : String(h.target),
  value: h.ok ? (Number(h.rttMs) || 0) : 0, ok: h.ok, title: h.target,
  color: h.ok ? 'var(--ct-cyan)' : 'var(--ct-rose)',
})), 320, 160))

// ── MTU ──
const mtuHost = ref('www.baidu.com')
const mtuRes = ref<any>(null)
const mtuOkCount = computed(() => (mtuRes.value?.rows || []).filter((r: any) => r.ok).length)
const mtuBars = computed(() => {
  const rows = mtuRes.value?.rows || []
  if (!rows.length) return { bars: [], max: 1, L: 36, R: 292, T: 14, B: 124, W: 300, H: 150 }
  const L = 36, R = 292, T = 14, B = 124
  const slot = (R - L) / rows.length
  const bw = Math.min(30, slot * 0.6)
  const bars = rows.map((r: any, i: number) => {
    const h = r.ok ? B - T : Math.max(6, (B - T) * 0.15)
    const x = L + slot * i + (slot - bw) / 2
    return {
      label: String(r.mtu), value: r.ok ? 1 : 0.15, ok: r.ok, payload: r.payload, title: String(r.mtu),
      color: r.ok ? (r.mtu === mtuRes.value.maxMtu ? 'var(--ct-green)' : 'var(--ct-cyan)') : 'color-mix(in srgb, var(--ct-rose) 40%, transparent)',
      x, y: B - h, h, w: bw, cx: x + bw / 2,
    }
  })
  return { bars, max: 1, L, R, T, B, W: 300, H: 150 }
})
const mtuGauge = computed(() => {
  const m = mtuRes.value?.maxMtu
  if (!m) return null
  return { frac: Math.min(1, Math.max(0, (m - 500) / 1000)), color: 'var(--ct-green)' }
})
const mtu = () => guard(async () => { mtuRes.value = await NetopsMtuProbe(mtuHost.value.trim()) })

// ── SSL ──
const sslHost = ref('www.baidu.com')
const sslRes = ref<any>(null)
const sslHealth = computed(() => {
  const h = sslRes.value?.health
  return h === '健康' ? { label: '健康', cls: 'ok' } : h === '已过期' ? { label: '已过期', cls: 'fail' } : h === '即将过期' ? { label: '即将过期', cls: 'warn' } : { label: '未知', cls: '' }
})
const sslGauge = computed(() => {
  if (!sslRes.value || sslRes.value.error) return null
  const days = sslRes.value.daysLeft
  const color = days < 0 ? 'var(--ct-rose)' : days < 30 ? 'var(--ct-amber)' : 'var(--ct-green)'
  return { frac: Math.max(0, Math.min(days, 365)) / 365, color }
})
const ssl = () => guard(async () => { sslRes.value = await NetopsSslCheck(sslHost.value.trim()) })

// ── 密码 ──
const pwLen = ref(16)
const pwUpper = ref(true); const pwLower = ref(true); const pwDigit = ref(true); const pwSpecial = ref(true)
const pw = ref('')
const pwHistory = ref<string[]>([])
const copied = ref(false)
const pwPool = computed(() => {
  let pool = ''
  if (pwUpper.value) pool += 'ABCDEFGHJKLMNPQRSTUVWXYZ'
  if (pwLower.value) pool += 'abcdefghijkmnopqrstuvwxyz'
  if (pwDigit.value) pool += '23456789'
  if (pwSpecial.value) pool += '!@#$%^&*()-_=+[]{}'
  return pool
})
const pwEntropy = computed(() => (pwPool.value.length ? Math.round(pw.value.length * Math.log2(pwPool.value.length)) : 0))
const pwStrength = computed(() => (pwEntropy.value >= 100 ? '强' : pwEntropy.value >= 60 ? '中' : '弱'))
const pwInfo = computed(() => pwStrength.value === '强'
  ? { pct: 92, color: 'var(--ct-green)' }
  : pwStrength.value === '中' ? { pct: 62, color: 'var(--ct-amber)' } : { pct: 28, color: 'var(--ct-rose)' })
const pwSegs = computed(() => donutSegs([
  { label: '大写', count: pwUpper.value ? 1 : 0, color: 'var(--ct-cyan)' },
  { label: '小写', count: pwLower.value ? 1 : 0, color: 'var(--ct-blue)' },
  { label: '数字', count: pwDigit.value ? 1 : 0, color: 'var(--ct-amber)' },
  { label: '特殊', count: pwSpecial.value ? 1 : 0, color: 'var(--ct-purple)' },
]))
function genPw() {
  const pool = pwPool.value
  if (!pool) return
  const arr = new Uint32Array(pwLen.value)
  crypto.getRandomValues(arr)
  pw.value = Array.from(arr, v => pool[v % pool.length]).join('')
  copied.value = false
  pwHistory.value.unshift(pw.value)
  if (pwHistory.value.length > 6) pwHistory.value.pop()
}
async function copyPw() {
  if (!pw.value) return
  try { await navigator.clipboard.writeText(pw.value); copied.value = true; setTimeout(() => { copied.value = false }, 1200) } catch { /* ignore */ }
}

// ── 连接统计 ──
const statsRes = ref<any>(null)
const showDetail = ref(false)
const establishedCount = computed(() => Object.entries(statsRes.value?.byState || {}).filter(([k]) => /established/i.test(k)).reduce((a, [, v]) => a + Number(v), 0))
const stateSegs = computed(() => donutSegs(
  Object.entries(statsRes.value?.byState || {}).sort((a, b) => Number(b[1]) - Number(a[1])).slice(0, 8)
    .map(([label, count], i) => ({ label, count: Number(count), color: PALETTE[i % PALETTE.length] })),
))
const serviceBars = computed(() => vbarLayout((statsRes.value?.byService || []).map((r: any) => ({
  label: r.name.length > 6 ? r.name.slice(0, 6) + '…' : r.name, value: r.count, color: 'var(--ct-orange)', title: r.name,
})), 300, 160))
const remoteBars = computed(() => hbarLayout((statsRes.value?.byRemote || []).slice(0, 8).map((r: any) => ({
  label: r.name, value: r.count, color: 'var(--ct-cyan)',
})), 300, 20, 100))
const detailRows = computed(() => {
  const m = new Map<string, { count: number; rp: Set<number>; lp: Set<number> }>()
  for (const d of statsRes.value?.detail || []) {
    const k = d.remote || '—'
    if (!m.has(k)) m.set(k, { count: 0, rp: new Set(), lp: new Set() })
    const e = m.get(k)!
    e.count++
    if (d.remotePort) e.rp.add(d.remotePort)
    if (d.localPort) e.lp.add(d.localPort)
  }
  return [...m.entries()].sort((a, b) => b[1].count - a[1].count).slice(0, 30).map(([remote, e]) => ({
    remote, count: e.count,
    remotePorts: [...e.rp].sort((a, b) => a - b).join(' '),
    localPorts: [...e.lp].sort((a, b) => a - b).join(' '),
  }))
})
const stats = () => guard(async () => { statsRes.value = await NetopsConnStats() })

// ── 端口进程 ──
const portRows = ref<any[]>([])
const portFilter = ref('')
const onlyListen = ref(false)
const onlyKnown = ref(false)
const knownCount = computed(() => portRows.value.filter(r => r.service !== '未识别').length)
const listenCount = computed(() => portRows.value.filter(r => r.state === 'Listen').length)
const portShown = computed(() => portRows.value.filter(r => {
  if (onlyListen.value && r.state !== 'Listen') return false
  if (onlyKnown.value && r.service === '未识别') return false
  if (portFilter.value && !String(r.localPort).includes(portFilter.value.trim())) return false
  return true
}))
const riskClass = (r: string) => (r === '高' ? 'risk-high' : r === '中' ? 'risk-mid' : '')
const svcSegs = computed(() => {
  const m = new Map<string, number>()
  for (const r of portShown.value) m.set(r.service, (m.get(r.service) || 0) + 1)
  return donutSegs([...m.entries()].sort((a, b) => b[1] - a[1]).slice(0, 8)
    .map(([label, count], i) => ({ label, count, color: PALETTE[i % PALETTE.length] })))
})
const catBars = computed(() => {
  const m = new Map<string, number>()
  for (const r of portShown.value) {
    if (r.service === '未识别') continue
    m.set(r.category || '其他', (m.get(r.category || '其他') || 0) + 1)
  }
  return vbarLayout([...m.entries()].sort((a, b) => b[1] - a[1]).map(([label, count]) => ({
    label, value: count, color: 'var(--ct-cyan)',
  })), 280, 140)
})
const procBars = computed(() => {
  const m = new Map<string, number>()
  for (const r of portShown.value) {
    const k = r.process || `PID ${r.pid}`
    m.set(k, (m.get(k) || 0) + 1)
  }
  return hbarLayout([...m.entries()].sort((a, b) => b[1] - a[1]).slice(0, 6).map(([label, count]) => ({
    label: label.length > 10 ? label.slice(0, 10) + '…' : label, value: count, title: label, color: 'var(--ct-amber)',
  })), 280, 20, 84)
})
const ports = () => guard(async () => { portRows.value = await NetopsPortProcess() })

// ── 公共 ──
async function guard(fn: () => Promise<void>) {
  busy.value = true
  error.value = ''
  try { await fn() } catch (e: any) { error.value = e?.message || String(e) } finally { busy.value = false }
}
function exp(name: string, data: any) { downloadText(`${name}-${stamp()}.txt`, JSON.stringify(data, null, 2)) }
onMounted(() => { genPw(); stats(); ports() })
</script>

<style scoped>
/* 深色海军蓝 + 青绿/橙；浅色主题经 :root[data-theme='light'] 覆盖同一组变量 */
.ct {
  --ct-bg0: #0d1b31;
  --ct-bg1: #0a1424;
  --ct-panel: #10203a;
  --ct-panel2: #16294a;
  --ct-inset: #0b1830;
  --ct-line: rgba(126, 166, 222, .16);
  --ct-line2: rgba(126, 166, 222, .32);
  --ct-text: #e9f1fc;
  --ct-muted: #92a9ca;
  --ct-cyan: #2dd4bf;
  --ct-cyan2: #22d3ee;
  --ct-orange: #fb923c;
  --ct-blue: #38bdf8;
  --ct-rose: #fb7185;
  --ct-amber: #fbbf24;
  --ct-green: #34d399;
  --ct-purple: #a78bfa;
  --ct-slate: #94a3b8;
  --ct-on-accent: #05131f;
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--ct-line);
  border-radius: 12px;
  background: linear-gradient(180deg, var(--ct-bg0), var(--ct-bg1));
  color: var(--ct-text);
  font-size: 12px;
  min-width: 0;
}
:root[data-theme='light'] .ct {
  --ct-bg0: #f5f8fd;
  --ct-bg1: #edf2fa;
  --ct-panel: #ffffff;
  --ct-panel2: #f0f4fb;
  --ct-inset: #f6f9fd;
  --ct-line: rgba(28, 60, 110, .14);
  --ct-line2: rgba(28, 60, 110, .3);
  --ct-text: #17253d;
  --ct-muted: #52658a;
  --ct-cyan: #0d9488;
  --ct-cyan2: #0891b2;
  --ct-orange: #ea580c;
  --ct-blue: #0284c7;
  --ct-rose: #e11d48;
  --ct-amber: #b45309;
  --ct-green: #047857;
  --ct-purple: #6d28d9;
  --ct-slate: #64748b;
  --ct-on-accent: #ffffff;
}
.ct :is(button, input, select):focus-visible { outline: 2px solid var(--ct-cyan2); outline-offset: 2px; }
.mono { font-family: var(--font-mono, 'JetBrains Mono Variable', monospace); }
.muted { color: var(--ct-muted); }
.ok { color: var(--ct-green); font-weight: 700; }
.fail { color: var(--ct-rose); font-weight: 700; }
.warn { color: var(--ct-amber); font-weight: 700; }

/* 页签 */
.ct-tabs { display: flex; gap: 4px; padding: 3px; border-radius: 10px; background: var(--ct-panel); border: 1px solid var(--ct-line); overflow-x: auto; flex: none; }
.ct-tab { border: 0; background: transparent; color: var(--ct-muted); font-size: 12px; font-weight: 600; padding: 7px 14px; border-radius: 8px; cursor: pointer; white-space: nowrap; transition: background-color .15s, color .15s; }
.ct-tab:hover { color: var(--ct-text); background: var(--ct-panel2); }
.ct-tab.active { color: var(--ct-cyan2); background: color-mix(in srgb, var(--ct-cyan2) 13%, transparent); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--ct-cyan2) 35%, transparent); }

/* 面板通用 */
.ct-root { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
.ct-panel { display: flex; flex-direction: column; gap: 6px; min-width: 0; border: 1px solid var(--ct-line); background: var(--ct-panel); border-radius: 10px; padding: 10px 12px; }
.ct-sec { font-size: 10px; font-weight: 600; letter-spacing: 1px; text-transform: uppercase; color: var(--ct-muted); }
.ct-row { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; }
.ct-inp { height: 30px; border: 1px solid var(--ct-line2); border-radius: 6px; background: var(--ct-panel2); color: var(--ct-text); padding: 0 8px; font-size: 12px; outline: none; min-width: 0; }
.ct-inp:focus { border-color: var(--ct-cyan2); }
.ct-inp:disabled { opacity: .5; }
.ct-inp.grow { flex: 1; min-width: 160px; }
.ct-inp.port { width: 84px; flex: none; }
.ct-btn { height: 30px; padding: 0 14px; border: 1px solid var(--ct-line2); border-radius: 6px; background: transparent; color: var(--ct-text); font-size: 12px; cursor: pointer; white-space: nowrap; transition: background-color .15s, border-color .15s, box-shadow .15s; }
.ct-btn:hover:not(:disabled) { background: var(--ct-panel2); }
.ct-btn:disabled { opacity: .45; cursor: not-allowed; }
.ct-btn.primary { background: linear-gradient(135deg, var(--ct-cyan2), var(--ct-cyan)); border-color: transparent; color: var(--ct-on-accent); font-weight: 700; }
.ct-btn.primary:hover:not(:disabled) { box-shadow: 0 0 14px color-mix(in srgb, var(--ct-cyan2) 45%, transparent); }
.ct-btn.sm { height: 26px; padding: 0 9px; font-size: 11px; }
.ct-field { display: flex; align-items: center; gap: 5px; font-size: 11px; color: var(--ct-muted); white-space: nowrap; }
.ct-chk { display: flex; align-items: center; gap: 4px; font-size: 12px; color: var(--ct-muted); cursor: pointer; user-select: none; }
.ct-chk input { accent-color: var(--ct-cyan); }
.ct-hint { font-size: 11px; color: var(--ct-muted); }
.ct-err { margin: 0; padding: 6px 10px; border-radius: 7px; font-size: 12px; color: var(--ct-rose); background: color-mix(in srgb, var(--ct-rose) 10%, transparent); border: 1px solid color-mix(in srgb, var(--ct-rose) 35%, transparent); }
.ct-pulse { width: 10px; height: 10px; border-radius: 50%; background: var(--ct-cyan); animation: ct-pulse 1.4s ease-in-out infinite; flex: none; }
@keyframes ct-pulse { 0%, 100% { opacity: 1; box-shadow: 0 0 0 0 color-mix(in srgb, var(--ct-cyan) 50%, transparent); } 50% { opacity: .45; box-shadow: 0 0 0 5px transparent; } }
.ct-empty { flex: 1; display: flex; align-items: center; justify-content: center; text-align: center; min-height: 90px; padding: 12px; color: var(--ct-muted); font-size: 12px; }
.ct-empty-cell { color: var(--ct-muted); text-align: center; padding: 14px; }
.ct-hero { display: flex; flex-direction: column; align-items: center; gap: 6px; padding: 32px 16px; text-align: center; border: 1px dashed var(--ct-line2); border-radius: 10px; }
.ct-hero p { margin: 0; }
.ct-hero .t { font-size: 13px; font-weight: 600; color: var(--ct-text); }
.ct-hero .s { font-size: 11px; color: var(--ct-muted); }

/* KPI */
.ct-kpi { display: grid; grid-template-columns: repeat(4, 1fr); gap: 8px; }
.ct-kpi > div { background: linear-gradient(145deg, var(--ct-panel2), transparent); border: 1px solid var(--ct-line); border-radius: 10px; padding: 9px 12px; min-width: 0; }
.ct-kpi em { display: block; font-style: normal; font-size: 10px; letter-spacing: .5px; color: var(--ct-muted); margin-bottom: 3px; }
.ct-kpi b { display: block; font-size: 19px; font-family: var(--font-mono, monospace); color: var(--ct-cyan2); line-height: 1.25; word-break: break-all; }
.ct-kpi b.sm { font-size: 13px; }
.ct-kpi b.ok { color: var(--ct-green); }
.ct-kpi b.fail { color: var(--ct-rose); }
.ct-kpi b.warn { color: var(--ct-amber); }

/* 图表布局 */
.ct-mid { display: grid; gap: 8px; }
.ct-mid.dns { grid-template-columns: 1fr 1.2fr 1.2fr; }
.ct-mid.site { grid-template-columns: 1.3fr .8fr .9fr; }
.ct-mid.telnet { grid-template-columns: 1fr 1.2fr; }
.ct-mid.mtu { grid-template-columns: 1.3fr .9fr .9fr; }
.ct-mid.ssl { grid-template-columns: 1fr 1.4fr; }
.ct-mid.pw { grid-template-columns: 1fr .9fr 1.4fr; }
.ct-mid.stats { grid-template-columns: 1.1fr 1fr 1fr; }
.ct-chart { width: 100%; height: auto; display: block; }
.ct-grid { stroke: var(--ct-line); stroke-dasharray: 3 3; }
.ct-tick { fill: var(--ct-muted); font-size: 8px; font-family: var(--font-mono, monospace); }
.ct-vbar { transition: opacity .15s; }
.ct-vbar:hover { opacity: .8; }
.ct-hlab { fill: var(--ct-muted); font-size: 9px; font-family: var(--font-mono, monospace); }
.ct-htrack { fill: var(--ct-panel2); }
.ct-hfill { fill: var(--ct-cyan); }
.ct-hfill.amber { fill: var(--ct-amber); }
.ct-hval { fill: var(--ct-text); font-size: 9px; font-family: var(--font-mono, monospace); }

/* 圆环 */
.ct-donut-wrap { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; justify-content: center; flex: 1; }
.ct-donut { flex: none; }
.ct-donut-track { fill: none; stroke: var(--ct-panel2); stroke-width: 20; }
.ct-donut-seg { fill: none; stroke-width: 20; }
.ct-donut-num { fill: var(--ct-text); font-size: 24px; font-weight: 700; font-family: var(--font-mono, monospace); }
.ct-donut-cap { fill: var(--ct-muted); font-size: 10px; }
.ct-legend { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 4px; min-width: 110px; }
.ct-legend li { display: flex; align-items: center; gap: 6px; font-size: 11px; color: var(--ct-muted); }
.ct-legend i { width: 8px; height: 8px; border-radius: 2px; flex: none; }
.ct-legend b { margin-left: auto; color: var(--ct-text); font-family: var(--font-mono, monospace); }

/* 仪表 */
.ct-gauge { width: 100%; max-width: 230px; height: auto; display: block; margin: 0 auto; }
.ct-gauge-track { fill: none; stroke: var(--ct-panel2); stroke-width: 14; stroke-linecap: round; }
.ct-gauge-fill { fill: none; stroke-width: 14; stroke-linecap: round; }
.ct-gauge-num { fill: var(--ct-text); font-size: 19px; font-weight: 700; font-family: var(--font-mono, monospace); }
.ct-gauge-cap { fill: var(--ct-muted); font-size: 9px; }

/* 雷达 */
.ct-radar-ring { fill: none; stroke: var(--ct-line); }
.ct-radar-axis { stroke: var(--ct-line); }
.ct-radar-area { fill: color-mix(in srgb, var(--ct-cyan) 22%, transparent); stroke: var(--ct-cyan); stroke-width: 1.5; }
.ct-radar-pt { fill: var(--ct-cyan); }

/* 列表 / chips */
.ct-list { display: flex; flex-direction: column; gap: 6px; overflow: auto; flex: 1; max-height: 240px; }
.ct-chip { display: flex; align-items: center; gap: 8px; padding: 7px 10px; border-radius: 8px; background: var(--ct-panel2); font-family: var(--font-mono, monospace); font-size: 12px; word-break: break-all; }
.ct-chip span { font-size: 10px; font-weight: 800; padding: 2px 6px; border-radius: 4px; color: var(--ct-on-accent); flex: none; }
.ct-chip.v4 span { background: var(--ct-cyan); }
.ct-chip.v6 span { background: var(--ct-blue); }
.ct-chip.plain { color: var(--ct-muted); }

/* 步骤条 */
.ct-steps { display: flex; gap: 6px; flex-wrap: wrap; }
.ct-step { flex: 1; min-width: 110px; display: flex; align-items: center; gap: 8px; padding: 8px 10px; border-radius: 10px; background: var(--ct-panel2); border: 1px solid var(--ct-line); }
.ct-step.ok { border-color: color-mix(in srgb, var(--ct-green) 45%, transparent); box-shadow: inset 3px 0 var(--ct-green); }
.ct-step.fail { border-color: color-mix(in srgb, var(--ct-rose) 45%, transparent); box-shadow: inset 3px 0 var(--ct-rose); }
.ct-step .n { width: 24px; height: 24px; border-radius: 50%; display: flex; align-items: center; justify-content: center; font-size: 11px; font-weight: 800; background: var(--ct-panel); color: var(--ct-muted); flex: none; }
.ct-step.ok .n { color: var(--ct-green); }
.ct-step.fail .n { color: var(--ct-rose); }
.ct-step b { display: block; font-size: 12px; }
.ct-step em { font-style: normal; font-size: 11px; color: var(--ct-muted); font-family: var(--font-mono, monospace); }

/* 表格 */
.ct-table-wrap { max-height: 260px; overflow: auto; border: 1px solid var(--ct-line); border-radius: 8px; background: var(--ct-inset); }
.ct-table-wrap.tall { max-height: 420px; }
.ct-tbl { border-collapse: collapse; width: 100%; font-size: 12px; }
.ct-tbl th, .ct-tbl td { padding: 5px 10px; border-bottom: 1px solid var(--ct-line); text-align: left; white-space: nowrap; }
.ct-tbl th { position: sticky; top: 0; background: var(--ct-panel2); color: var(--ct-muted); font-size: 10px; letter-spacing: .5px; font-weight: 600; z-index: 1; }
.ct-tbl tbody tr:hover td { background: color-mix(in srgb, var(--ct-cyan2) 6%, transparent); }
.ct-tbl tr.best td { background: color-mix(in srgb, var(--ct-green) 10%, transparent); }
.ct-tbl tr.listen td { background: color-mix(in srgb, var(--ct-cyan) 6%, transparent); }
.ct-tbl tr.risk-high td { background: color-mix(in srgb, var(--ct-rose) 9%, transparent); }
.ct-tbl tr.risk-mid td { background: color-mix(in srgb, var(--ct-amber) 8%, transparent); }
.ct-tbl td.unk { color: var(--ct-muted); }
.ct-tbl td.port-num { color: var(--ct-cyan2); font-weight: 700; }

/* KV 详情 */
.ct-kv { display: flex; flex-direction: column; gap: 6px; flex: 1; overflow: auto; }
.ct-kv > div { display: flex; flex-direction: column; gap: 2px; padding: 6px 10px; border-radius: 8px; background: var(--ct-panel2); }
.ct-kv em { font-style: normal; font-size: 10px; letter-spacing: .5px; color: var(--ct-muted); }
.ct-kv b { font-size: 12px; font-weight: 600; word-break: break-all; }
.ct-kv b.muted { color: var(--ct-muted); font-weight: 400; }

/* 密码 */
.ct-pw-box { display: flex; flex-direction: column; gap: 8px; padding: 12px 14px; border: 1px solid var(--ct-line); border-radius: 10px; background: var(--ct-panel); }
.ct-pw { font-size: 16px; letter-spacing: 1px; word-break: break-all; color: var(--ct-text); }
.ct-pw-bar { height: 6px; border-radius: 3px; background: var(--ct-panel2); overflow: hidden; }
.ct-pw-bar i { display: block; height: 100%; border-radius: 3px; transition: width .3s ease; }

/* pills */
.ct-pill { font-size: 11px; padding: 2px 8px; border-radius: 999px; background: var(--ct-panel2); color: var(--ct-muted); border: 1px solid var(--ct-line); font-family: var(--font-mono, monospace); }
.ct-pill.ok { color: var(--ct-green); }
.ct-pill.warn { color: var(--ct-amber); }

/* 端口进程主体 */
.ct-body.ports { display: grid; grid-template-columns: 1.55fr .9fr; gap: 8px; align-items: start; }
.ct-charts { display: flex; flex-direction: column; gap: 8px; min-width: 0; }

/* 响应式 */
@media (max-width: 1100px) {
  .ct-kpi { grid-template-columns: repeat(2, 1fr); }
  .ct-mid.dns, .ct-mid.site, .ct-mid.mtu, .ct-mid.pw, .ct-mid.stats { grid-template-columns: 1fr 1fr; }
  .ct-mid.ssl, .ct-mid.telnet { grid-template-columns: 1fr; }
  .ct-body.ports { grid-template-columns: 1fr; }
  .ct-charts { display: grid; grid-template-columns: 1fr 1fr 1fr; }
}
@media (max-width: 700px) {
  .ct-mid.dns, .ct-mid.site, .ct-mid.mtu, .ct-mid.pw, .ct-mid.stats { grid-template-columns: 1fr; }
  .ct-charts { grid-template-columns: 1fr; }
  .ct-kpi { grid-template-columns: 1fr 1fr; }
  .ct-table-wrap.tall { max-height: 320px; }
  .ct-list { max-height: 200px; }
}
@media (prefers-reduced-motion: reduce) {
  .ct-btn, .ct-tab, .ct-vbar, .ct-pw-bar i { transition: none; }
  .ct-pulse { animation: none; }
}
</style>