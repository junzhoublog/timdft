// Shared parsers for the embedded netops.ps1 CLI output. Each parser turns the
// raw text into the structured shape the dedicated views render (mirroring the
// reference toolkit's per-tool pages).
export type PSResult = { action: string; kv: Record<string, string>; raw: string; error?: string }

export const rawLines = (r: PSResult | null): string[] =>
  (r?.raw || '').split('\n').map(l => l.trim()).filter(Boolean)

export const num = (v: any): number => {
  const n = Number(v)
  return Number.isFinite(n) ? n : 0
}

export const field = (line: string, key: string): string => {
  const m = line.match(new RegExp('(?:^|\\s)' + key + '=([^\\s]+)'))
  return m ? m[1] : ''
}

const pairs = (s: string): Record<string, string> => {
  const out: Record<string, string> = {}
  const re = /([A-Za-z_][A-Za-z0-9_]*)=(\S+)/g
  let m
  while ((m = re.exec(s)) !== null) out[m[1]] = m[2]
  return out
}

// ---------- 单独环路检测 ----------
export type LoopItem = { name: string; score: number; max: number; state: string; detail: string }
export function parseLoop(r: PSResult | null) {
  const kv = r?.kv || {}
  const talkers = (kv['pcap_top_talkers'] || '').split(/\s+/).filter(Boolean)
    .map(t => { const [mac, n] = t.split('×'); return { mac, frames: num(n) } })
    .sort((a, b) => b.frames - a.frames)
  const adapters = rawLines(r).filter(l => /nonunicast_pps=/.test(l))
    .map(l => ({ name: l.split(/\s+/)[0], pps: num(field(l, 'nonunicast_pps')), pct: num(field(l, 'nonunicast_pct')) }))
  const maxPps = num(kv['max_nonunicast_pps'])
  const maxPct = num(kv['max_nonunicast_pct'])
  const bcPps = num(kv['bcast_mcast_pps'])
  const maxSame = num(kv['max_same_frame'])
  const dupMac = kv['arp_mac_duplicates'] || 'none'
  const changed = num(kv['arp_changed_entries'])
  const verdict = kv['verdict'] || ''
  const bad = /高度疑似/.test(verdict)
  const warn = /疑似/.test(verdict)
  const grade = (v: number, note: number, high: number) => (v >= high ? '异常' : v >= note ? '注意' : '正常')
  const deduct = (v: number, note: number, high: number, max: number) =>
    v >= high ? 0 : v >= note ? Math.round(max * 0.5) : max
  const items: LoopItem[] = [
    { name: '非单播速率', score: deduct(maxPps, 1000, 5000, 25), max: 25, state: grade(maxPps, 1000, 5000), detail: `${maxPps} pps（~1000 注意 / ~5000 环路 / ~10000 强风暴）` },
    { name: '非单播占比', score: deduct(maxPct, 20, 40, 20), max: 20, state: grade(maxPct, 20, 40), detail: `${maxPct}%（收广播+组播 / 总收包）` },
    { name: '广播组播速率', score: deduct(bcPps, 200, 800, 20), max: 20, state: grade(bcPps, 200, 800), detail: `${bcPps} pps（抓包口径）` },
    { name: '重复帧', score: deduct(maxSame, 15, 30, 15), max: 15, state: grade(maxSame, 15, 30), detail: `max_same_frame=${maxSame}，duplicate_frames=${kv['duplicate_frames'] || 0}` },
    { name: 'ARP 重复 MAC', score: dupMac === 'none' || dupMac === '' ? 10 : 4, max: 10, state: dupMac === 'none' || dupMac === '' ? '正常' : '注意', detail: dupMac === 'none' ? '未发现同 MAC 多 IP' : dupMac },
    { name: '网关 MAC 抖动', score: changed > 0 ? 4 : 10, max: 10, state: changed > 0 ? '注意' : '正常', detail: `arp_changed_entries=${changed}` },
  ]
  const total = items.reduce((a, b) => a + b.score, 0)
  const max = items.reduce((a, b) => a + b.max, 0)
  const risk = bad ? '高' : warn ? '中' : total >= max * 0.85 ? '低' : '中'
  return {
    verdict, bad, warn, total, max, risk, items, talkers, adapters,
    iface: kv['iface'] || '', broadcast: num(kv['broadcast']), multicast: num(kv['multicast']),
    arp: num(kv['arp']), stp: num(kv['stp']), lldp: num(kv['lldp']), cdp: num(kv['cdp']),
    suggestion: bad ? '优先排查环路/私接小路由：查接入交换机 STP 与端口广播计数，逐段拔插定位。'
      : warn ? '查接入交换机 STP/端口广播计数，逐段拔插定位；确认是否有私接小路由。'
        : '未见明显广播风暴（不代表无环路；仅本机可见流量的启发式）。',
  }
}

// ---------- IP 冲突检测 ----------
export type ConflictRow = { ip: string; alive: string; state: string; macs: string[]; vendor: string }
export function parseConflict(r: PSResult | null) {
  const kv = r?.kv || {}
  const rows: ConflictRow[] = rawLines(r).filter(l => /alive=/.test(l) && /macs=\[/.test(l)).map(l => {
    const ip = (l.match(/^([\d.]+)/) || [])[1] || ''
    const macs = ((l.match(/macs=\[([^\]]*)\]/) || [])[1] || '').split(/\s+/).filter(Boolean)
    const vendor = (l.match(/vendor=(.*)$/) || [])[1] || ''
    return { ip, alive: field(l, 'alive'), state: field(l, 'state'), macs, vendor }
  })
  const conflicts = rows.filter(x => x.macs.length > 1 || /冲突/.test(x.state))
  const gwVerdict = kv['gateway_verdict'] || ''
  const gwBad = /疑似/.test(gwVerdict)
  const count = num(kv['conflict_count']) || conflicts.length
  return {
    rows, conflicts, count,
    targets: num(kv['targets']), inspected: num(kv['inspected']),
    gatewayIp: kv['ip'] || '', gatewayMac: kv['resolved_mac'] || '', gatewayMacs: num(kv['macs_count']),
    gwVerdict, gwBad,
    verdict: count > 0 ? `发现 ${count} 个 IP 冲突` : gwBad ? '疑似网关冒充/ARP 欺骗' : '未发现 IP 冲突',
    bad: count > 0 || gwBad,
  }
}

// ---------- DHCP 检测 ----------
export type DhcpOffer = { from: string; serverId: string; type: string; offeredIp: string; mask: string; gateway: string; dns: string; lease: number }
export function parseDhcp(r: PSResult | null) {
  const offers: DhcpOffer[] = rawLines(r).filter(l => /^offer from=/.test(l)).map(l => ({
    from: field(l, 'from'), serverId: field(l, 'server_id'), type: field(l, 'type'),
    offeredIp: field(l, 'offered_ip'), mask: field(l, 'mask'), gateway: field(l, 'gateway'),
    dns: field(l, 'dns'), lease: num(field(l, 'lease_secs')),
  }))
  const servers = [...new Set(offers.map(o => o.serverId || o.from))]
  const raw = r?.raw || ''
  const blocked = /无法绑定 UDP 68/.test(raw)
  const verdict = offers.length === 0 ? (blocked ? '无法接收 Offer（UDP 68 被占用且无 Npcap）' : '无 Offer')
    : servers.length > 1 ? `告警 · 多 DHCP（${servers.length} 台）` : '正常 · 单 DHCP'
  return {
    offers, servers, verdict,
    bad: servers.length > 1, warn: offers.length === 0,
    leaseHours: offers.map(o => ({ server: o.serverId || o.from, hours: +(o.lease / 3600).toFixed(2) })),
    hints: rawLines(r).filter(l => /^\[dhcp\]/.test(l)),
  }
}

// ---------- 终端端口（LLDP/CDP） ----------
export type Neighbor = { proto: string; chassis: string; port: string; sysname: string; portdesc: string; sysdesc: string; mgmt: string; raw: string }
export function parsePort(r: PSResult | null) {
  const kv = r?.kv || {}
  const neighbors: Neighbor[] = rawLines(r).filter(l => /^\[port\] (lldp|cdp) /.test(l)).map(l => {
    const proto = l.includes('] lldp ') ? 'LLDP' : 'CDP'
    const p = pairs(l.replace(/^\[port\] (lldp|cdp) /, ''))
    return {
      proto, chassis: p['chassis'] || p['device'] || '', port: p['port'] || p['portid'] || '',
      sysname: p['sysname'] || '', portdesc: p['portdesc'] || '', sysdesc: (p['sysdesc'] || '').replace(/_/g, ' '),
      mgmt: p['mgmt'] || '', raw: l,
    }
  })
  const raw = r?.raw || ''
  const npcapMissing = /Npcap/.test(raw) && /未安装|打开失败|未找到/.test(raw)
  const wireless = /当前默认网卡为无线/.test(raw)
  return {
    neighbors, kv, npcapMissing, wireless,
    iface: kv['iface'] || '', localIp: kv['local_ip'] || '', mac: kv['mac'] || '', gateway: kv['gateway'] || '',
    adapter: kv['adapter'] || '', linkSpeed: kv['link_speed'] || '', status: kv['status'] || '',
    gatewayMac: kv['gateway_mac'] || '',
    located: neighbors.length > 0,
    verdict: neighbors.length > 0 ? `已定位 · ${neighbors.length} 个邻居` : npcapMissing ? '未安装抓包驱动，无法监听 LLDP/CDP' : '未捕获到 LLDP/CDP 帧',
    commands: rawLines(r).filter(l => /display lldp|display mac-address|show lldp|show mac/.test(l)),
  }
}

// ---------- 会话测试 ----------
export function parseSession(r: PSResult | null) {
  const kv = r?.kv || {}
  const ls = rawLines(r)
  const remotes = ls.filter(l => /^remote\s/.test(l)).map(l => {
    const m = l.match(/^remote\s+(.*?)\s+established=(\d+)/)
    return m ? { remote: m[1], established: num(m[2]) } : { remote: l, established: 0 }
  })
  const processes = ls.filter(l => /^process\s/.test(l)).map(l => {
    const m = l.match(/^process\s+(.*?)\s+\(pid\s+(\d+)\)\s+established=(\d+)/)
    return m ? { name: m[1], pid: m[2], established: num(m[3]) } : { name: l, pid: '', established: 0 }
  })
  const refused = /已拒绝/.test(r?.raw || '')
  return {
    kv, remotes, processes, refused,
    maxConn: num(kv['max_app_connections']), peak: num(kv['peak_concurrent']),
    attempts: num(kv['attempts']), fail: num(kv['fail']),
    stopReason: kv['stop_reason'] || '', target: kv['target'] || '', distinct: num(kv['distinct_targets']),
    verdict: refused ? '已拒绝：需 -ConfirmLoad 显式授权' : kv['max_app_connections'] ? `最大应用连接数 ${kv['max_app_connections']}` : '',
  }
}

// ---------- WiFi 分析 ----------
export type WifiAp = { ssid: string; bssid: string; signal: number; ch: number; band: string; radio: string; auth: string }
export function parseWifi(r: PSResult | null) {
  const kv = r?.kv || {}
  const aps: WifiAp[] = rawLines(r).filter(l => /^ssid=/.test(l) && /bssid=/.test(l)).map(l => ({
    ssid: field(l, 'ssid'), bssid: field(l, 'bssid'), signal: num(field(l, 'signal').replace('%', '')),
    ch: num(field(l, 'ch')), band: field(l, 'band'), radio: field(l, 'radio'), auth: field(l, 'auth'),
  })).sort((a, b) => b.signal - a.signal)
  const interference = rawLines(r).filter(l => /^interference channel=/.test(l))
    .map(l => ({ ch: num(field(l, 'channel')), aps: num(field(l, 'overlapping_aps')) }))
    .sort((a, b) => a.ch - b.ch)
  const is24 = (c: number) => c > 0 && c <= 14
  const load = (c: number) => interference.find(i => i.ch === c)?.aps || aps.filter(a => a.ch === c).length
  const rec24 = [1, 6, 11].sort((a, b) => load(a) - load(b))
  const rec5 = [36, 40, 44, 48, 149, 153, 157, 161, 165].sort((a, b) => load(a) - load(b)).slice(0, 4)
  const ssidOnly = (r?.raw || '').match(/ssid_only[^:]*:\s*(.*)/)
  return {
    kv, aps, interference, rec24, rec5,
    count: num(kv['bssid_count']) || aps.length,
    current: { ssid: kv['ssid'] || '', bssid: kv['bssid'] || '', signal: kv['signal'] || '', channel: kv['channel'] || '', band: kv['band'] || '', radio: kv['radio'] || '', state: kv['state'] || '' },
    has5g: aps.some(a => !is24(a.ch)),
    ssidOnly: ssidOnly ? ssidOnly[1].split('|').map(s => s.trim()).filter(Boolean) : [],
    top: aps.slice(0, 16),
  }
}

// ---------- 摄像头扫描 ----------
export type Camera = { ip: string; name: string; brand: string; ports: string; online: boolean; method: string; hardware: string; xaddr: string; httpServer: string; rtspServer: string; httpAuth: string; rtspAuth: string }
export function parseCamera(r: PSResult | null) {
  const ls = rawLines(r)
  const map = new Map<string, Camera>()
  for (const l of ls) {
    if (/discovered ip=/.test(l)) {
      const ip = field(l, 'ip')
      map.set(ip, {
        ip, name: field(l, 'name'), brand: 'ONVIF', ports: '', online: true, method: 'ONVIF 组播',
        hardware: field(l, 'hardware'), xaddr: field(l, 'xaddr'), httpServer: '', rtspServer: '', httpAuth: '', rtspAuth: '',
      })
    } else if (/candidate ip=/.test(l)) {
      const ip = field(l, 'ip')
      const ports = ((l.match(/open_ports=\[([^\]]*)\]/) || [])[1] || '')
      const brand = field(l, 'brand_guess')
      const prev = map.get(ip)
      map.set(ip, {
        ip, name: prev?.name || '', brand: brand && brand !== '-' ? brand : (prev?.brand || '未知'),
        ports, online: true, method: '端口+指纹', hardware: prev?.hardware || '', xaddr: prev?.xaddr || '',
        httpServer: (l.match(/http_server='([^']*)'/) || [])[1] || '',
        rtspServer: (l.match(/rtsp_server='([^']*)'/) || [])[1] || '',
        httpAuth: (l.match(/http_auth='([^']*)'/) || [])[1] || '',
        rtspAuth: (l.match(/rtsp_auth='([^']*)'/) || [])[1] || '',
      })
    }
  }
  const devices = [...map.values()]
  const brands = new Map<string, number>()
  for (const d of devices) brands.set(d.brand || '未知', (brands.get(d.brand || '未知') || 0) + 1)
  return {
    devices,
    brandDist: [...brands.entries()].map(([name, count]) => ({ name, count })).sort((a, b) => b.count - a.count),
    found: devices.length,
    none: /未发现目标设备|未发现 ONVIF 设备/.test(r?.raw || ''),
  }
}