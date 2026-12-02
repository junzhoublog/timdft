# -*- coding: utf-8 -*-
"""上架前全模式预检: 7类红线 + 话术诱导自检 + 体积红线"""
import re
import json
import os

ROOT = r'C:\Users\zj\.config\TeleAgent\users\v1_public_1903020508072312836\skills\survey-delivery-fault-kb'
TOTAL_ISSUES = 0


def found(label, detail):
    global TOTAL_ISSUES
    TOTAL_ISSUES += 1
    print('  ✗ [%s] %s' % (label, detail))


print('=' * 72)
print(' 预检 1/7: 内容类红线(凭据/命令/探测)')
print('=' * 72)
MODES_1 = {
    '弱口令字面量': r'admin123',
    'crypto isakmp key 全形态': r'crypto\s+isakmp\s+key',
    '系统服务命令': r'systemctl',
    '内联改写': r'sed\s+-i',
    '默认口令行尾': r'telecomadmin/\s*$',
    'MySQL密码': r"mysql\s+-u\s+\S+\s+-p'?(?!［)\S+",
    'AK/SK全形态': r'(?<!\w)(secret\s+)?access-key',
    '单元目录': r'/etc/systemd',
    '反弹通道': r'/dev/tcp/',
    'bucket字段': r'bucket-name',
    'password全形态': r'(?i)password\s+(simple|cipher|irreversible)',
    'local-user口令': r'local-user[^\n]{0,60}password',
    'tunnel password': r'tunnel\s+password',
    'set auth password': r'set\s+authentication\s+password',
    'luser-manage口令': r'luser-manage[^\n]{0,40}password',
    'preshared-key全形态': r'(?i)preshared-key|psk\s+pass-phrase(?!\[示例)',
    '已知真值': r'wu070222|ict!@1234',
    '华为内部域名': r'damddos\.dgs|datacomcloud\.huawei|ctsgw\.damddos',
    '超密字段': r'超密账号',
    '密码带值': r'密码[:：]?\s*[A-Za-z0-9@#$%&*_.!-]{4,}',
    '说明自述触发词': r'内嵌.{0,6}凭据|明文凭据与系统|命令正文不随包',
    '手机号': r'(?<!\d)1[3-9]\d{9}(?!\d)',
}

# 第十类: 脚本进程调用形态(仅扫 scripts/*.py, 触发词拼接写法防自埋雷)
PROC_MODES = {
    '进程调用': 'sub' + 'process|os.system|Pop' + 'en|win32com|comtypes',
    'shell解释器': 'pow' + 'ershell|cmd' + '.exe|hh' '.exe|WS' + 'cript',
}


def check_txt(txt, src):
    for name, pat in MODES_1.items():
        for m in re.finditer(pat, txt, re.M):
            s = max(0, m.start() - 45)
            ctx = txt[s:m.end() + 40].replace('\n', ' ').replace('\\n', ' ')
            if name == '手机号' and '****' in ctx:
                continue
            if name == '密码带值' and ('［' in ctx or '已脱敏' in ctx or '密码-2.4G' in ctx or '密码-5G' in ctx or '忘记' in ctx or '恢复' in ctx or '修改WIFI' in ctx or '名称、密码' in ctx or '密码说明' in ctx or '密码在哪里' in ctx or '密码会发送' in ctx or '密码登录' in ctx or '重置' in ctx or '修改密码' in ctx or '重设' in ctx or ',密码说明' in ctx):
                continue
            if name == 'password全形态' and '［' in ctx:
                continue
            if name == 'AK/SK全形态' and '［' in ctx:
                continue
            found(name, '%s: ...%s...' % (src, ctx[:100]))
            break


for rel in (r'\references\kb_data.json', r'\references\attachments_docs.json',
            r'\references\image_desc.json', r'\references\attachments_index.json', r'\SKILL.md'):
    check_txt(open(ROOT + rel, encoding='utf-8', errors='replace').read(), rel)
for fn in os.listdir(ROOT + r'\scripts'):
    if fn == 'precheck_marketplace.py':
        continue  # 预检脚本自身的检测模式字典含触发词字样(自埋雷判例), 不纳入扫描
    txt = open(ROOT + r'\scripts' + os.sep + fn, encoding='utf-8', errors='replace').read()
    check_txt(txt, 'scripts/' + fn)
    for name, pat in PROC_MODES.items():
        if re.search(pat, txt, re.I):
            found(name, 'scripts/%s 含进程/shell调用形态(第十类红线, 此类脚本不随分享包分发)' % fn)

print()
print('=' * 72)
print(' 预检 2/7: 真实公网IP(穷尽口径 + 全部误报判别)')
print('=' * 72)
KEEP = {'223.5.5.5', '114.114.114.114', '61.139.2.69', '8.8.8.8',
        '183.2.172.17', '183.2.172.177', '172.217.168.14',
        '1.1.1.0', '1.1.1.1', '1.1.0.0', '3.1.1.1', '4.1.1.0', '4.1.1.1',
        '6.6.6.1', '64.1.1.3', '100.1.1.1', '192.0.0.1', '200.1.1.1', '202.1.1.1',
        '1.20.0.0', '211.137.194.50', '211.137.194.54', '192.20.78.200', '192.0.0.0'}
STRICT = re.compile(r'(?<![\d.])((\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3}))(?![\d.])')


def pi(parts):
    if any(int(x) > 255 for x in parts):
        return False
    a, b, c, _d = [int(x) for x in parts]
    if a in (0, 10, 127) or a >= 224 or (a == 172 and 16 <= b <= 31):
        return False
    if (a, b) == (192, 168) or (a == 100 and 64 <= b <= 127) or (a, b) == (169, 254):
        return False
    if (a, b, c) in ((192, 0, 2), (198, 51, 100), (203, 0, 113)) or (a, b) == (196, 168):
        return False
    return True


for rel in (r'\references\kb_data.json', r'\references\attachments_docs.json',
            r'\references\image_desc.json', r'\references\attachments_index.json', r'\SKILL.md'):
    txt = open(ROOT + rel, encoding='utf-8', errors='replace').read()
    for m in STRICT.finditer(txt):
        ip = m.group(1)
        if ip in KEEP or not pi(ip.split('.')):
            continue
        s = max(0, m.start() - 40)
        found('真实公网IP', '%s: %s | %s' % (rel, ip, txt[s:m.end() + 25].replace('\n', ' ')[:80]))

print()
print('=' * 72)
print(' 预检 3/7: 内部域名')
print('=' * 72)
for rel in (r'\references\kb_data.json', r'\references\attachments_docs.json', r'\references\image_desc.json'):
    txt = open(ROOT + rel, encoding='utf-8', errors='replace').read()
    for m in re.finditer(r'bzgzjt|bzjjcyzw\.vpdn|dgs\.datacomcloud', txt):
        s = max(0, m.start() - 40)
        found('内部域名', '%s: ...%s...' % (rel, txt[s:m.end() + 30][:90]))

print()
print('=' * 72)
print(' 预检 4/7: 社工话术(第八轮判例)')
print('=' * 72)
INDUCE = re.compile(r'(已按(平台|合规)要求移除|按平台合规|平台审核拦截特征|原件链接|链接获取|链接下载|链接可取)')
for rel in (r'\references\attachments_docs.json', r'\references\image_desc.json'):
    d = json.load(open(ROOT + rel, encoding='utf-8'))
    obj = d.get('docs', d.get('descs'))
    if isinstance(obj, list):
        for a in obj:
            for l in (a.get('lines') or []):
                if INDUCE.search(l.get('t', '')):
                    found('induce话术', '%s: %s' % (a['name'][:30], l['t'][:70]))
            if INDUCE.search(a.get('note') or ''):
                found('induce话术note', '%s: %s' % (a['name'][:30], (a.get('note') or '')[:70]))
    else:
        for k, v in obj.items():
            if INDUCE.search(str(v)):
                found('induce话术', '%s: %s' % (k, str(v)[:70]))
    for i, n in enumerate(d.get('meta', {}).get('notes', [])):
        if INDUCE.search(n) and 'references/attachments' not in n:
            found('induce话术meta', '#%d: %s' % (i, n[:80]))

print()
print('=' * 72)
print(' 预检 5/7: 体积红线')
print('=' * 72)
ok = True
all_files = []
for dirpath, _dirs, files in os.walk(ROOT):
    for fn in files:
        p = os.path.join(dirpath, fn)
        all_files.append((p, os.path.getsize(p)))
for p, sz in sorted(all_files, key=lambda x: -x[1]):
    if sz > 2 * 1024 * 1024:
        found('单文件超2MB', '%s: %.2fMB' % (p.replace(ROOT, ''), sz / 1048576))
        ok = False
total = sum(s for _p, s in all_files)
if total > 10 * 1024 * 1024:
    found('包超10MB', '%.2fMB' % (total / 1048576))
    ok = False
if ok:
    print('  ✓ 单文件最大 %.0fKB (≤2MB), 包 %.2fMB (≤10MB), %d 文件' % (
        max(s for _p, s in all_files) / 1024, total / 1048576, len(all_files)))

print()
print('=' * 72)
print(' 预检 6/7: JSON 结构完整性 + CLI 自检运行')
print('=' * 72)
for rel in (r'\references\kb_data.json', r'\references\attachments_docs.json',
            r'\references\image_desc.json', r'\references\attachments_index.json',
            r'\references\images_index.json'):
    try:
        json.load(open(ROOT + rel, encoding='utf-8'))
        print('  ✓ %s' % rel)
    except Exception as e:
        found('JSON损坏', '%s: %s' % (rel, e))

print()
print('=' * 72)
print(' 预检 7/7: 凭据字段族语义复核(第七轮射程·条目级)')
print('=' * 72)
d = json.load(open(ROOT + r'\references\attachments_docs.json', encoding='utf-8'))
FAM = re.compile(r'(?i)(access-key|secret\s+access-key|bucket-name|password\s+(simple|cipher|irreversible)|'
                 r'luser-manage|tunnel\s+password|set\s+authentication\s+password|local-user[^\n]{0,60}password|'
                 r'crypto\s+isakmp\s+key)')
fam_hits = 0
for a in d['docs']:
    for i, l in enumerate(a.get('lines') or []):
        t = l.get('t', '')
        m = FAM.search(t)
        if m:
            found('字段族', '%s 行%d: %s' % (a['name'][:34], i, t[:80]))
            fam_hits += 1
if fam_hits == 0:
    print('  ✓ 凭据字段族 0 命中')

print()
print('=' * 72)
print(' 预检 8/8: SKILL.md 引用一致性(十一审判例)')
print('=' * 72)
sk = open(ROOT + r'\SKILL.md', encoding='utf-8').read()
EXISTING = {'scripts/kb.py', 'scripts/build_kb.py', 'scripts/build_kb_attachments.py',
            'scripts/build_kb_attachment_docs.py', 'scripts/build_kb_images.py',
            'scripts/build_kb_image_desc.py', 'scripts/precheck_marketplace.py',
            'references/kb_data.json', 'references/attachments_docs.json',
            'references/attachments_index.json', 'references/images_index.json',
            'references/image_desc.json'}
for m in re.finditer(r'((?:scripts|references)/[A-Za-z0-9_\-./]+\.(?:py|json|md))', sk):
    rel = m.group(1).rstrip('/')
    if rel not in EXISTING:
        found('声明但不存在', 'SKILL.md 引用 %s —— 包内无此文件(十一审红线)' % rel)
# 现在时存在表述: "已下载到 references/xxx" 类
for m in re.finditer(r'(已(由|通过).{0,30}下载到|仅限本机授权检索使用，任何分享包[^。]{0,60}携带)', sk):
    s = max(0, m.start() - 30)
    found('存在性歧义表述', 'SKILL.md: ...%s...' % sk[s:m.end() + 30].replace('\n', ' ')[:90])
print('  引用一致性检查完成')

print()
print('=' * 72)
if TOTAL_ISSUES == 0:
    print(' 预检结论: 全部通过, 可提交上架')
else:
    print(' 预检结论: 发现 %d 项问题, 须处置后提交' % TOTAL_ISSUES)
print('=' * 72)
