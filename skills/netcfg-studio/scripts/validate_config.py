# -*- coding: utf-8 -*-
"""
NetCfg V2.0 多厂商配置预检脚本
交付前校验：危险命令 / 地址冲突 / 管理面风险 / 安全卫生 / 最佳实践 / 失效引用

用法:
  python validate_config.py config.txt                    # 自动识别厂商
  python validate_config.py config.txt --vendor huawei    # 指定厂商
  python validate_config.py --stdin --vendor h3c          # 从 stdin 读取
  echo "..." | python validate_config.py --stdin

退出码: 0=无严重问题, 1=有CRITICAL, 2=文件/参数错误
"""
import argparse, re, sys, ipaddress
from collections import Counter
from pathlib import Path

sys.stdout.reconfigure(encoding='utf-8')

# ── 厂商识别 ──────────────────────────────────────────────
VENDOR_SIGNATURES = [
    ('huawei',  [r'\bsystem-view\b', r'\bdisplay\s+', r'\bVlanif\d*\b', r'\bstelnet\b', r'\bsnmp-agent\b', r'\binfo-center\b', r'\bEth-Trunk\d*\b', r'\btraffic-filter\b', r'\blocal-user\b.*\bpassword\s+ir\b']),
    ('h3c',     [r'\bsystem-view\b', r'\bdisplay\s+', r'\bVlan-interface\d*\b', r'\bBridge-Aggregation\d*\b', r'\bsave\s+force\b', r'\blocal-user\b.*\bclass\b', r'\birf\b', r'\bauthentication-mode\s+scheme\b']),
    ('ruijie',  [r'\bconfigure\s+terminal\b', r'\bshow\s+running', r'\bAggregatePort\d*\b', r'\benable\s+service\b', r'\bwrite\b', r'\bswitchport\b', r'\bVSU\b', r'\bvsl-port\b']),
    ('zte',     [r'\bconfigure\s+terminal\b', r'\bgei-\d', r'\bsmartgroup\b', r'\bswitchvlan-configuration\b', r'\bZXWT\b', r'\bip\s+pool\b', r'\bip\s+dhcp\s+policy\b', r'\bsystem-user\b', r'\bipv4-access-list\b', r'\bsyslog-server\s+host\b', r'\bssh\s+server\s+enable\b']),
    ('maipu',   [r'\bconfigure\s+terminal\b', r'\blink-aggregation\b', r'\bip\s+ssh\s+server\b', r'\buser\s+\S+\s+password\b', r'\bdhcp-snooping\b', r'\bMyPower\b']),
    ('tplink',  [r'\bTP-LINK\b', r'\bTL-\w+', r'\bWeb\b.*管理', r'\bER\d{4}\b', r'\bSG\d{4}\b']),
    ('cisco',   [r'\bconfigure\s+terminal\b', r'\bshow\s+running', r'\bline\s+vty\b', r'\benable\s+secret\b', r'\bsnmp-server\b', r'\bip\s+access-list\b']),
]

VENDOR_STRONG_SIGNATURES = [
    ('huawei',  [r'\bstelnet\b', r'\btraffic-filter\b', r'\bVlanif\d*\b']),
    ('h3c',     [r'\bVlan-interface\d*\b', r'\bBridge-Aggregation\d*\b', r'\bauthentication-mode\s+scheme\b', r'\birf\b']),
    ('ruijie',  [r'\bAggregatePort\d*\b', r'\benable\s+service\b', r'\bVSU\b', r'\bvsl-port\b']),
    ('zte',     [r'\bsystem-user\b', r'\bipv4-access-list\b', r'\bgei-\d', r'\bsyslog-server\s+host\b', r'\bssh\s+server\s+enable\b']),
    ('maipu',   [r'\bip\s+ssh\s+server\b', r'\buser\s+\S+\s+password\s+\d', r'\bMyPower\b', r'\bssh\s+hostKey\s+length\b']),
    ('tplink',  [r'\bTP-LINK\b', r'\bTL-\w+', r'\bER\d{4}\b', r'\bSG\d{4}\b']),
    # Cisco-style keywords also exist on Ruijie and other CLIs. They are not
    # accepted as automatic proof; use --vendor for those configurations.
]


def strip_config_comments(config):
    lines = []
    for line in config.splitlines():
        stripped = line.strip()
        if not stripped or stripped.startswith(('#', '!', '//', '/*', '*')):
            continue
        lines.append(line)
    return '\n'.join(lines)


def detect_vendor(config):
    config = strip_config_comments(config)
    strong = {}
    for vendor, patterns in VENDOR_STRONG_SIGNATURES:
        score = sum(1 for p in patterns if re.search(p, config, re.I | re.M))
        if score > 0:
            strong[vendor] = score
    if strong:
        best = max(strong.values())
        winners = [vendor for vendor, score in strong.items() if score == best]
        return winners[0] if len(winners) == 1 else 'unknown'
    scores = {}
    for vendor, patterns in VENDOR_SIGNATURES:
        score = sum(1 for p in patterns if re.search(p, config, re.I | re.M))
        if score > 0:
            scores[vendor] = score
    if not scores:
        return 'unknown'
    # Weak/shared keywords can only suggest a vendor when every hit belongs to
    # that same vendor. Scores must never make one shared CLI style outrank another.
    return next(iter(scores)) if len(scores) == 1 else 'unknown'

# ── 1. 危险命令 ──────────────────────────────────────────
DANGEROUS = {
    'huawei': [
        (r'\breset\s+saved-configuration\b', '清空保存配置，设备重启后丢失全部配置'),
        (r'\breboot\b', '重启设备，业务中断'),
        (r'\bdelete\b', '删除文件，可能误删系统文件'),
        (r'\bformat\b', '格式化存储，不可逆'),
        (r'\bundo\s+startup\s+saved-configuration\b', '取消启动配置'),
        (r'\breset\s+recycle-bin\b', '清空回收站，不可恢复'),
        (r'\bundo\s+interface\s+\S+', '删除接口配置'),
        (r'^shutdown\b', '关闭接口，业务中断（批量时尤其危险）'),
        (r'^clear\s+configuration\s+this\b', '清除当前接口全部配置'),
    ],
    'h3c': [
        (r'\breset\s+saved-configuration\b', '清空保存配置'),
        (r'\breboot\b', '重启设备'),
        (r'\bdelete\b', '删除文件'),
        (r'\bformat\b', '格式化存储'),
        (r'\bundo\s+startup\s+saved-configuration\b', '取消启动配置'),
        (r'\breset\s+recycle-bin\b', '清空回收站'),
        (r'^shutdown\b', '关闭接口'),
    ],
    'ruijie': [
        (r'\breload\b', '重启设备'),
        (r'\berase\s+(startup|nvram|flash)', '擦除持久存储'),
        (r'\bdelete\b', '删除文件'),
        (r'\bformat\b', '格式化'),
        (r'\bno\s+router\s+(bgp|ospf|eigrp|rip)\b', '删除路由进程'),
        (r'\bno\s+interface\s+\S+', '删除接口配置'),
        (r'^shutdown\b', '关闭接口'),
    ],
    'zte': [
        (r'\breload\b', '重启设备'),
        (r'\berase\b', '擦除配置'),
        (r'\bdelete\b', '删除文件'),
        (r'\bformat\b', '格式化'),
        (r'\bno\s+router\s+(bgp|ospf)\b', '删除路由进程'),
        (r'^shutdown\b', '关闭接口'),
    ],
    'maipu': [
        (r'\breload\b', '重启设备'),
        (r'\berase\b', '擦除配置'),
        (r'\bdelete\b', '删除文件'),
        (r'\bformat\b', '格式化'),
        (r'\bno\s+router\s+(bgp|ospf)\b', '删除路由进程'),
        (r'^shutdown\b', '关闭接口'),
    ],
    'tplink': [
        (r'\breboot\b', '重启设备'),
        (r'\breset\b', '恢复出厂'),
        (r'\brestore\b', '恢复配置'),
    ],
    'cisco': [
        (r'\breload\b', '重启设备'),
        (r'\berase\s+(startup|nvram|flash)', '擦除持久存储'),
        (r'\bformat\b', '格式化'),
        (r'\bno\s+router\s+(bgp|ospf|eigrp)\b', '删除路由进程'),
        (r'\bno\s+interface\s+\S+', '删除接口配置'),
        (r'\baaa\s+new-model\b', '变更认证行为，可能锁死登录'),
        (r'\bcrypto\s+key\s+(zeroize|generate)\b', '变更SSH密钥'),
        (r'^shutdown\b', '关闭接口'),
    ],
}
DANGEROUS['unknown'] = DANGEROUS['cisco']

# ── 2. IP 提取与冲突 ─────────────────────────────────────
IP_RE = re.compile(
    r'^\s*ip\s+address\s+(?P<ip>\d{1,3}(?:\.\d{1,3}){3})\s+'
    r'(?P<mask>\d{1,3}(?:\.\d{1,3}){3}|\d{1,3})\b', re.I | re.M)

def extract_ips(config):
    results = []
    errors = []
    current_if = None
    for line in config.splitlines():
        if line.strip().startswith(('#', '!', '//', '/*', '*')):
            continue
        m_if = re.match(r'^\s*interface\s+(\S+)', line, re.I)
        if m_if:
            current_if = m_if.group(1)
            continue
        m = IP_RE.match(line)
        if m:
            ip, mask = m.group('ip'), m.group('mask')
            try:
                net = ipaddress.ip_interface(f'{ip}/{mask}').network
                results.append({'interface': current_if or '?', 'ip': ip, 'network': net})
            except ValueError as e:
                errors.append(f'无效 IP/掩码 {ip}/{mask}（接口 {current_if or "?"}）: {e}')
    return results, errors

def check_ip_issues(entries):
    findings = []
    ips = [e['ip'] for e in entries]
    for ip, cnt in Counter(ips).items():
        if cnt > 1:
            ifs = [e['interface'] for e in entries if e['ip'] == ip]
            findings.append(('CRITICAL', f'重复IP {ip}，出现在: {", ".join(ifs)}'))
    nets = [e['network'] for e in entries]
    net_counts = Counter(str(n) for n in nets)
    for net_str, cnt in net_counts.items():
        if cnt > 1:
            ifs = [e['interface'] for e in entries if str(e['network']) == net_str]
            findings.append(('CRITICAL', f'同网段 {net_str} 配置在多个接口: {", ".join(ifs)}'))
    for i, a in enumerate(nets):
        for b in nets[i+1:]:
            if a.overlaps(b) and a != b:
                findings.append(('WARNING', f'网段重叠: {a} 与 {b}'))
    return findings

# ── 3. 管理面风险 ─────────────────────────────────────────
def check_mgmt(config, vendor):
    findings = []
    if vendor in ('huawei',):
        for m in re.finditer(r'user-interface\s+vty\s+(\d+)\s+(\d+)(.*?)(?=\nuser-interface|\n#|\Z)', config, re.I | re.S):
            block = m.group(0)
            if re.search(r'protocol\s+inbound\s+(telnet|all)', block, re.I):
                findings.append(('CRITICAL', f'VTY {m.group(1)}-{m.group(2)} 允许Telnet明文登录'))
            if not re.search(r'authentication-mode\s+aaa', block, re.I):
                findings.append(('WARNING', f'VTY {m.group(1)}-{m.group(2)} 未配置AAA认证'))
            if not re.search(r'idle-timeout', block, re.I):
                findings.append(('INFO', f'VTY {m.group(1)}-{m.group(2)} 未设置超时'))
        if re.search(r'(?m)^\s*telnet\s+server\s+enable\b', config, re.I):
            findings.append(('WARNING', 'Telnet服务已开启，建议关闭仅用SSH'))
    elif vendor in ('h3c',):
        for m in re.finditer(r'user-interface\s+vty\s+(\d+)\s+(\d+)(.*?)(?=\nuser-interface|\n#|\Z)', config, re.I | re.S):
            block = m.group(0)
            if re.search(r'protocol\s+inbound\s+(telnet|all)', block, re.I):
                findings.append(('CRITICAL', f'VTY {m.group(1)}-{m.group(2)} 允许Telnet'))
            if not re.search(r'authentication-mode\s+scheme', block, re.I):
                findings.append(('WARNING', f'VTY {m.group(1)}-{m.group(2)} 未配置scheme认证'))
        if re.search(r'(?m)^\s*telnet\s+server\s+enable\b', config, re.I):
            findings.append(('WARNING', 'Telnet服务已开启'))
    elif vendor in ('ruijie', 'cisco', 'zte', 'maipu'):
        for m in re.finditer(r'line\s+vty\s+(\d+)\s+(\d+)(.*?)(?=\nline|\n!|\Z)', config, re.I | re.S):
            block = m.group(0)
            if re.search(r'transport\s+input\s+.*telnet', block, re.I):
                findings.append(('CRITICAL', f'VTY {m.group(1)}-{m.group(2)} 允许Telnet'))
            if not re.search(r'access-class\s+\S+\s+in', block, re.I) and vendor in ('ruijie', 'cisco'):
                findings.append(('WARNING', f'VTY {m.group(1)}-{m.group(2)} 无ACL来源限制'))
            if not re.search(r'exec-timeout\s+\d+', block, re.I) and vendor in ('ruijie', 'cisco'):
                findings.append(('INFO', f'VTY {m.group(1)}-{m.group(2)} 未设置超时'))
        if re.search(r'(?m)^\s*enable\s+service\s+telnet-server\b', config, re.I):
            findings.append(('WARNING', 'Telnet服务已开启'))
    return findings

# ── 4. 安全卫生 ──────────────────────────────────────────
def check_security(config, vendor):
    findings = []
    if vendor in ('huawei', 'h3c'):
        if re.search(r'snmp-agent\s+community\s+(read|write)\s+(public|private)\b', config, re.I):
            findings.append(('CRITICAL', 'SNMP使用默认团体字public/private'))
        elif re.search(r'snmp-agent\s+community\s+(read|write)\s+\S+', config, re.I):
            findings.append(('WARNING', 'SNMPv2c团体字明文，建议SNMPv3 authPriv'))
        if re.search(r'password\s+simple\b', config, re.I):
            findings.append(('WARNING', '密码使用simple明文存储，建议cipher/irreversible-cipher'))
        if re.search(r'\bstelnet\s+server\s+enable\b', config, re.I) and not re.search(r'\bssh\s+server-source\b', config, re.I):
            findings.append(('INFO', 'SSH未限定源接口，建议配置ssh server-source'))
    elif vendor in ('ruijie', 'cisco', 'zte', 'maipu'):
        if re.search(r'snmp-server\s+community\s+(public|private)\b', config, re.I):
            findings.append(('CRITICAL', 'SNMP使用默认团体字public/private'))
        elif re.search(r'snmp-server\s+community\s+\S+', config, re.I):
            findings.append(('WARNING', 'SNMPv2c团体字，建议SNMPv3'))
        if re.search(r'\benable\s+password\b', config, re.I) and not re.search(r'\benable\s+secret\b', config, re.I):
            findings.append(('WARNING', '使用enable password明文，建议enable secret'))
        if re.search(r'\bip\s+ssh\s+version\s+1\b', config, re.I):
            findings.append(('CRITICAL', 'SSHv1已启用，存在已知漏洞'))
        if re.search(r'username\s+\S+\s+password\s+\d?\s*\S+', config, re.I) and not re.search(r'username\s+\S+\s+secret\b', config, re.I):
            findings.append(('INFO', '本地用户密码未用secret加密（Cisco风格）'))
    return findings

# ── 5. 最佳实践缺失 ──────────────────────────────────────
HYGIENE = {
    'huawei': [
        (r'ntp-service\s+unicast-server', 'NTP时间同步'),
        (r'info-center\s+loghost', 'Syslog日志主机'),
        (r'info-center\s+timestamp', '日志时间戳'),
        (r'clock\s+timezone', '时区设置'),
    ],
    'h3c': [
        (r'ntp-service\s+unicast-server', 'NTP时间同步'),
        (r'info-center\s+loghost', 'Syslog日志主机'),
        (r'info-center\s+timestamp', '日志时间戳'),
        (r'clock\s+timezone', '时区设置'),
    ],
    'ruijie': [
        (r'ntp\s+server', 'NTP时间同步'),
        (r'logging\s+server', 'Syslog日志主机'),
        (r'service\s+timestamps', '日志时间戳'),
        (r'clock\s+timezone', '时区设置'),
    ],
    'zte': [
        (r'ntp\s+server', 'NTP时间同步'),
        (r'syslog-server\s+host', 'Syslog日志主机'),
        (r'clock\s+timezone', '时区设置'),
    ],
    'maipu': [
        (r'ntp\s+server', 'NTP时间同步'),
        (r'logging\s+\S+', 'Syslog日志'),
        (r'clock\s+timezone', '时区设置'),
    ],
    'cisco': [
        (r'ntp\s+server', 'NTP时间同步'),
        (r'logging\s+\S+', 'Syslog日志'),
        (r'service\s+timestamps', '日志时间戳'),
        (r'banner\s+(login|motd)', '登录Banner'),
    ],
}
HYGIENE['tplink'] = HYGIENE['cisco']
HYGIENE['unknown'] = HYGIENE['cisco']

def check_hygiene(config, vendor):
    checks = HYGIENE.get(vendor, HYGIENE['unknown'])
    return [('INFO', f'缺少{desc}') for pat, desc in checks if not re.search(pat, config, re.I)]

# ── 6. 失效引用 ──────────────────────────────────────────
def check_stale_refs(config, vendor):
    findings = []
    if vendor in ('huawei',):
        defined_acls = set(re.findall(r'^\s*acl\s+(?:number\s+)?(\d+)', config, re.I | re.M))
        defined_acls |= set(re.findall(r'^\s*acl\s+(?:name\s+)?(\S+)', config, re.I | re.M))
        referenced = set(re.findall(r'(?:traffic-filter\s+(?:(?:inbound|outbound)\s+)?acl|packet-filter|http\s+acl|http\s+server\s+acl|http\s+secure-server\s+acl|snmp-agent\s+.*acl)\s+(\S+)', config, re.I))
        for ref in referenced:
            if ref not in defined_acls and not ref.isdigit():
                findings.append(('WARNING', f'引用ACL "{ref}" 未在配置中定义'))
            elif ref.isdigit() and ref not in defined_acls:
                findings.append(('WARNING', f'引用ACL {ref} 未在配置中定义'))
    elif vendor in ('ruijie', 'cisco'):
        defined = set(re.findall(r'ip\s+access-list\s+(?:standard|extended)\s+(\S+)', config, re.I))
        defined |= set(re.findall(r'^\s*access-list\s+(\d+)', config, re.I | re.M))
        referenced = set(re.findall(r'access-class\s+(\S+)\s+in', config, re.I))
        referenced |= set(re.findall(r'ip\s+access-group\s+(\S+)', config, re.I))
        for ref in referenced:
            if ref not in defined:
                findings.append(('WARNING', f'引用ACL "{ref}" 未在配置中定义'))
    return findings

# ── 多设备分段 ─────────────────────────────────────────────
def split_devices(config):
    """把多设备混合脚本按设备分段：hostname/sysname 或 '设备N' 注释为边界。
    返回 [(设备名, 该设备配置)]；单设备返回整段。"""
    lines = config.splitlines()
    sections, cur, cur_name, idx = [], [], None, 0
    def flush():
        if any(l.strip() and not l.strip().startswith(('#', '!')) for l in cur):
            sections.append((cur_name or f'device-{len(sections)+1}', '\n'.join(cur)))
    for line in lines:
        m = re.match(r'\s*(hostname|sysname)\s+(\S+)', line, re.I)
        marker = re.search(r'设备\s*\d', line)
        # hostname/sysname 且当前段已有实质命令 → 新设备
        if m and any(re.match(r'\s*(hostname|sysname|interface|vlan|ip\s|router\s)', l, re.I) for l in cur):
            flush(); cur = []; cur_name = m.group(2); cur.append(line); continue
        if marker and cur and any(re.match(r'\s*(hostname|sysname|interface|vlan|ip\s)', l, re.I) for l in cur):
            flush(); cur = []
        cur.append(line)
        if m and cur_name is None:
            cur_name = m.group(2)
    flush()
    return sections if len(sections) > 1 else [(cur_name or 'device-1', config)]


# ── 主流程 ────────────────────────────────────────────────
def validate(config, vendor=None):
    analysis_config = strip_config_comments(config)
    if not vendor or vendor == 'auto':
        vendor = detect_vendor(analysis_config)
    if vendor == 'unknown':
        return vendor, []
    findings = []
    # 1. 危险命令
    for pat, reason in DANGEROUS.get(vendor, DANGEROUS['unknown']):
        for i, line in enumerate(config.splitlines(), 1):
            command = line.strip()
            if not command or command.startswith(('#', '!', '//', '/*', '*')):
                continue
            if re.search(pat, command, re.I):
                findings.append(('CRITICAL', f'[行{i}] {command} — {reason}'))
    # 2. IP冲突：按设备分段检查，避免跨设备误报（多设备脚本各设备独立判重）
    devices = split_devices(config)
    for dev_name, dev_cfg in devices:
        entries, errors = extract_ips(dev_cfg)
        for message in errors:
            prefix = f'[{dev_name}] ' if len(devices) > 1 else ''
            findings.append(('CRITICAL', prefix + message))
        for sev, msg in check_ip_issues(entries):
            prefix = f'[{dev_name}] ' if len(devices) > 1 else ''
            findings.append((sev, prefix + msg))
    # 3. 管理面
    findings.extend(check_mgmt(analysis_config, vendor))
    # 4. 安全
    findings.extend(check_security(analysis_config, vendor))
    # 5. 最佳实践（仅完整配置时检查，片段跳过）
    if len(config.splitlines()) > 30:
        findings.extend(check_hygiene(analysis_config, vendor))
    # 6. 失效引用
    findings.extend(check_stale_refs(analysis_config, vendor))
    return vendor, findings


def main():
    parser = argparse.ArgumentParser(description='NetCfg V2.0 多厂商配置预检')
    parser.add_argument('file', nargs='?', help='配置文件路径')
    parser.add_argument('--vendor', default='auto', choices=['huawei', 'h3c', 'ruijie', 'zte', 'maipu', 'tplink', 'cisco', 'auto'], help='厂商；电信专属请选其实际底层厂商')
    parser.add_argument('--stdin', action='store_true', help='从stdin读取')
    args = parser.parse_args()

    if args.stdin:
        config = sys.stdin.read()
    elif args.file:
        p = Path(args.file)
        if not p.exists():
            print(f'文件不存在: {p}'); sys.exit(2)
        config = p.read_text(encoding='utf-8', errors='replace')
    else:
        parser.print_help(); sys.exit(2)

    if not config.strip():
        print('配置为空'); sys.exit(2)

    vendor, findings = validate(config, args.vendor)
    if vendor == 'unknown':
        print('厂商识别: unknown')
        print('无法可靠识别厂商；请用 --vendor 明确指定。电信专属配置请选择实际底层厂商。')
        sys.exit(2)
    crit = [f for f in findings if f[0] == 'CRITICAL']
    warn = [f for f in findings if f[0] == 'WARNING']
    info = [f for f in findings if f[0] == 'INFO']

    print(f'厂商识别: {vendor}')
    print(f'检查结果: {len(crit)} 严重 / {len(warn)} 警告 / {len(info)} 提示')
    print('=' * 60)
    for sev, msg in findings:
        tag = {'CRITICAL': '!!', 'WARNING': '! ', 'INFO': 'i '}[sev]
        print(f'  [{tag}] {msg}')
    if not findings:
        print('  未发现问题。')
    print('=' * 60)
    if crit:
        print('结论: 存在严重问题，建议修复后再上生产。')
        sys.exit(1)
    elif warn:
        print('结论: 有警告项，建议评估后决定是否放行。')
    else:
        print('结论: 预检通过（仍建议实验环境验证）。')


if __name__ == '__main__':
    main()