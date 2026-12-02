# -*- coding: utf-8 -*-
"""
kb_data.json / attachments_docs.json 凭据脱敏与残留扫描（fail-loud）

用法:
  python scripts/sanitize_kb.py            # 扫描+脱敏（默认执行修复）
  python scripts/sanitize_kb.py --check    # 只扫描不修复（残留>0 时退出码 1）

规则覆盖形态（实战漏网过的，勿删）:
  - 演示账号密码对（无冒号直接跟: 演示账号hezefei/Ab…）
  - 初始密码单值（初始密码: Bz…）
  - 子账号登录（号码+邮箱+密码连排）
  - 厂商默认账密对（admin/CTSGW…、Admin@huawei.com、AHdianxin@2020）
  - 设备配置行（password simple/cipher 后跟明文或密文串）
  - 设备 LOID / 云平台 IP / 手机号

本脚本为增量更新流程的一部分：每次从语雀抓取内容入库前后都应执行。
上架/对外分发前必须 --check 通过（退出码 0）。
"""
import argparse
import json
import re
import sys
from pathlib import Path

SCRIPT_DIR = Path(__file__).resolve().parent
KB_PATH = SCRIPT_DIR.parent / "references" / "kb_data.json"
ATT_PATH = SCRIPT_DIR.parent / "references" / "attachments_docs.json"

# (pattern, replacement) — 顺序执行；repl 为 str 或函数
FIX_RULES = [
    # 手机号（保留前3后4打码）
    (re.compile(r'1[3-9]\d{9}'), lambda m: m.group()[:3] + '****' + m.group()[-4:]),
    # 云脉演示账号密码对（"演示账号hezefei/Ab…" 无冒号形态）
    (re.compile(r'hezefei/\S+'), 'hezefei/［已脱敏，见云脉平台开通资料］'),
    # 初始密码单值（"初始密码: Bz…" 或 "密码: xxx@" 形态）
    (re.compile(r'(?:初始密码|登录密码|演示密码)\s*[：:]\s*[\w][\w!@#\$%\.]{3,}'), lambda m: m.group().split('：')[0].split(':')[0] + ':［已脱敏，见平台开通资料］'),
    # 子账号登录连排（号码 邮箱 密码）
    (re.compile(r'\d{10,}\s*[\w.]+@qq\.com\s*\S+'), '［已脱敏，见平台开通资料］'),
    (re.compile(r'Scyj@\w+'), '［已脱敏，见平台开通资料］'),
    # 厂商默认账密对
    (re.compile(r'admin/CTSGW[\w@]*'), '［已脱敏，见原厂开局手册］'),
    (re.compile(r'Admin@huawei\.com'), '［已脱敏，见华为官方设备文档］'),
    (re.compile(r'AHdianxin@\d+'), '［已脱敏，见内部原始资料］'),
    # 设备配置行：password simple/cipher 后跟明文/密文串
    (re.compile(r'password\s+simple\s+\S+'), 'password simple ［已脱敏］'),
    (re.compile(r'password\s+cipher\s+\S+'), 'password cipher ［已脱敏］'),
    # 设备 LOID
    (re.compile(r'loid\s*(\d{10,})'), lambda m: f'loid［已脱敏，{m.group(1)[:4]}…］'),
    # 云平台 IP
    (re.compile(r'云平台ip\s*(\d+\.\d+\.\d+\.\d+)'), '云平台ip［已脱敏，见平台开通资料］'),
]

# 真实残留检测模式（排除含"已脱敏"的行后匹配）
LEAK_PATTERNS = [
    r'hezefei/\w', r'Bz159357', r'Admin@huawei', r'AHdianxin@\d', r'Scyj@\w',
    r'\b100013747183\b', r'admin/CTSGW', r'password\s+simple\s+[^\s［]',
    r'password\s+cipher\s+[^\s［]', r'\$1a\$#', r'loid\s*\d{10}',
    r'1[3-9]\d{9}(?!\*)',
]


def _lines_of(data, which):
    if which == 'kb':
        return [(sub['id'], l) for ch in data['chapters'] for sub in ch.get('subsections', []) for l in sub.get('lines', [])]
    return [(d['name'], l) for d in data.get('docs', []) for l in (d.get('lines') or [])]


def run_fix(path, which, do_fix):
    if not path.exists():
        return 0, 0
    data = json.loads(path.read_text(encoding='utf-8'))
    fixed = 0
    leaks = 0
    for owner, line in _lines_of(data, which):
        t = line['t']
        if '已脱敏' in t:
            continue  # 已脱敏行不再二次处理/计数
        for pat, repl in FIX_RULES:
            new = pat.sub(repl, t)
            if new != t:
                t = new
        if t != line['t']:
            if do_fix:
                line['t'] = t
            fixed += 1
        for p in LEAK_PATTERNS:
            if re.search(p, t, re.IGNORECASE):
                leaks += 1
                print(f'  LEAK [{owner}] {t[:70]}')
                break
    if fixed and do_fix:
        path.write_text(json.dumps(data, ensure_ascii=False, indent=2), encoding='utf-8')
    return fixed, leaks


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--check', action='store_true', help='只扫描不修复')
    args = ap.parse_args()
    do_fix = not args.check
    total_fixed = total_leaks = 0
    for path, which in [(KB_PATH, 'kb'), (ATT_PATH, 'att')]:
        f, k = run_fix(path, which, do_fix)
        total_fixed += f
        total_leaks += k
        mode = 'FIXED' if do_fix else 'CHECK'
        print(f'{which}: {f} lines {mode}, {k} leaks remain')
    if total_leaks:
        print(f'\n凭据残留 {total_leaks} 处——上架/分发前必须清零！')
        sys.exit(1)
    print(f'\n凭据残留 0 处，扫描通过。')


if __name__ == '__main__':
    main()
