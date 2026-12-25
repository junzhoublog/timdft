# -*- coding: utf-8 -*-
"""
NetCfg V2.0 知识库检索脚本
从厂商命令大全提取的索引和全文中按需检索配置命令。

用法:
  python search_kb.py --vendor huawei --type switch --query "OSPF 配置"
  python search_kb.py --vendor zte --type olt --query "ONU 注册"
  python search_kb.py --query "DHCP snooping"          # 不限厂商
  python search_kb.py --list                            # 列出全部文档索引
  python search_kb.py --kb-dir /path/to/kb_extracted    # 指定知识库路径

知识库路径优先级: --kb-dir > 环境变量 NETCFG_KB_DIR > 自动探测
"""
import argparse, json, sys, re, os, math
from pathlib import Path

sys.stdout.reconfigure(encoding='utf-8')

SCRIPT_DIR = Path(__file__).resolve().parent
SKILL_DIR = SCRIPT_DIR.parent
MAX_RESULT_LEN = 2000


def find_kb_dir(explicit=None):
    """按优先级探测知识库目录"""
    # 1. 显式指定
    if explicit:
        p = Path(explicit)
        if (p / 'index.json').exists():
            return p
        print(f"指定路径无 index.json: {p}")
        sys.exit(1)
    # 2. 环境变量
    env = os.environ.get('NETCFG_KB_DIR')
    if env:
        p = Path(env)
        if (p / 'index.json').exists():
            return p
    # 3. 自动探测：从技能目录向上找"厂商命令大全/.temp/kb_extracted"
    cur = SKILL_DIR
    for _ in range(8):
        candidate = cur / '厂商命令大全' / '.temp' / 'kb_extracted'
        if (candidate / 'index.json').exists():
            return candidate
        # 也检查当前目录下的 .temp
        candidate2 = cur / '.temp' / 'kb_extracted'
        if (candidate2 / 'index.json').exists():
            return candidate2
        cur = cur.parent
    # 4. 常见固定路径兜底
    for base in [Path(r'D:\中国电信\政支工作\一些网络配置梳理'), Path.home()]:
        candidate = base / '厂商命令大全' / '.temp' / 'kb_extracted'
        if (candidate / 'index.json').exists():
            return candidate
    print("未找到知识库索引。请用 --kb-dir 指定路径，或设置环境变量 NETCFG_KB_DIR。")
    print("知识库由 extract_vendor_kb.py / fix_chm_extract.py 生成。")
    sys.exit(1)


def load_index(kb_dir):
    index_file = kb_dir / 'index.json'
    with open(index_file, 'r', encoding='utf-8') as f:
        return json.load(f)


def list_docs(index, vendor=None, device_type=None):
    print(f"{'厂商':<10} {'设备类型':<12} {'格式':<6} {'大小':<10} {'关键词':<40} 文件名")
    print("-" * 130)
    for e in index:
        if vendor and e['vendor'] != vendor:
            continue
        if device_type and e['device_type'] != device_type:
            continue
        kw = ', '.join(e.get('keywords', [])[:8])
        size = f"{e.get('text_size', 0) // 1024}KB"
        print(f"{e['vendor_cn']:<10} {e['device_type']:<12} {e['format']:<6} {size:<10} {kw:<40} {e['filename']}")


def split_fine(text, target=800):
    """按行边界切分为 ~target 字符的聚焦段落（比3000字粗切更精准）"""
    sections, buf, buf_len = [], [], 0
    for line in text.split('\n'):
        # 缓冲达标且遇到空行/标题行时优先断开，保持段落语义完整
        if buf_len >= target and buf and (not line.strip() or re.match(r'^\s*\d+[\.\、]', line)):
            sections.append('\n'.join(buf)); buf, buf_len = [], 0
        buf.append(line); buf_len += len(line) + 1
        # 硬上限：单段不超过 target*2，避免超长段稀释匹配
        if buf_len >= target * 2:
            sections.append('\n'.join(buf)); buf, buf_len = [], 0
    if buf:
        sections.append('\n'.join(buf))
    return sections


def search(index, query, kb_dir, vendor=None, device_type=None, max_results=5):
    query_lower = query.lower()
    terms = [t for t in re.split(r'[\s,，、]+', query_lower) if len(t) >= 2]
    if not terms:
        return []

    # 1. 收集候选段落（细切到 ~800 字）
    candidates = []  # (原文, 小写, 元信息, 首行小写)
    for e in index:
        if vendor and e['vendor'] != vendor:
            continue
        if device_type and e['device_type'] != device_type:
            continue
        text_file = e.get('text_file', '')
        if not text_file:
            continue
        tf = Path(text_file)
        if not tf.is_absolute():
            tf = kb_dir / tf
        if not tf.exists():
            continue
        try:
            full_text = tf.read_text(encoding='utf-8')
        except Exception:
            continue
        meta = {'vendor': e['vendor_cn'], 'device_type': e['device_type'], 'filename': e['filename']}
        for sec in split_fine(full_text, 800):
            if sec.strip():
                candidates.append((sec, sec.lower(), meta, sec.split('\n')[0].lower()))

    if not candidates:
        return []
    N = len(candidates)

    # 2. IDF 加权：稀有技术词（span/镜像）权重远高于常见词（session/source）
    df = {t: sum(1 for _, sl, _, _ in candidates if t in sl) for t in terms}
    idf = {t: math.log((N + 1) / (df[t] + 1)) + 1 for t in terms}

    # 3. 核心词强制命中：从"实际存在(df>0)"的词中选最稀有的，过滤仅含常见词的无关段落
    #    （若某词手册完全没有df=0，不能拿它当强制条件，否则会过滤掉全部结果）
    existing = [t for t in terms if df[t] > 0]
    core_term = max(existing, key=lambda t: idf[t]) if existing else None

    results = []
    for sec, sl, meta, first in candidates:
        if core_term and core_term not in sl:
            continue
        matched = [t for t in terms if t in sl]
        if not matched:
            continue
        score = sum(idf[t] for t in matched)
        # 标题行命中加分（配置段标题通常含功能名）
        if any(t in first for t in terms):
            score += 4
        # 完整查询短语命中加分
        if query_lower in sl:
            score += 6
        # 多词共现加分（技术词集中出现=高相关）
        if len(matched) >= 2:
            score += 2 * (len(matched) - 1)
        results.append({**meta, 'score': round(score, 2), 'text': sec})

    results.sort(key=lambda x: x['score'], reverse=True)
    return results[:max_results]


def search_cmd(index, query, kb_dir, vendor=None, device_type=None, max_results=5):
    """精确命令查找（--cmd 模式）：整串命令作为字面量匹配，不做分词/IDF。
    适合已知确切命令名（如 ip-source-guard）时直接定位命令参考段。"""
    q = query.lower().strip()
    if not q:
        return []
    results = []
    for e in index:
        if vendor and e['vendor'] != vendor:
            continue
        if device_type and e['device_type'] != device_type:
            continue
        text_file = e.get('text_file', '')
        if not text_file:
            continue
        tf = Path(text_file)
        if not tf.is_absolute():
            tf = kb_dir / tf
        if not tf.exists():
            continue
        try:
            full_text = tf.read_text(encoding='utf-8')
        except Exception:
            continue
        meta = {'vendor': e['vendor_cn'], 'device_type': e['device_type'], 'filename': e['filename']}
        for sec in split_fine(full_text, 800):
            sl = sec.lower()
            if q not in sl:
                continue
            first = sec.split('\n')[0].lower()
            score = sl.count(q)  # 命中次数基础分
            # 定义特征强加权：命令出现在标题/段首 = 大概率是该命令的参考定义段
            if q in first:
                score += 12
            # 紧跟命令格式/【命令】标记 = 定义段
            if re.search(r'(【命令】|命令格式|【配置模式】)', sec):
                score += 6
            # 命令独占一行（语法定义行）加权
            if re.search(r'^\s*' + re.escape(q) + r'[\s<\[{]', sec, re.M):
                score += 4
            results.append({**meta, 'score': round(score, 2), 'text': sec})
    results.sort(key=lambda x: x['score'], reverse=True)
    return results[:max_results]


def _truncate_line(text, limit):
    """按行边界截断，避免把命令拦腰切断"""
    if len(text) <= limit:
        return text, False
    cut = text.rfind('\n', 0, limit)
    if cut < limit * 0.5:
        cut = limit
    return text[:cut] + '\n...[本段截断，可用 --max-chars 调大或 --max 减少条数]', True


def format_results(results, query, max_chars=MAX_RESULT_LEN):
    if not results:
        print(f"未找到与「{query}」匹配的内容。")
        print("建议：①换更精确的命令/功能词（如 ip-source-guard 而非 防护）")
        print("      ②去掉厂商/类型限制扩大范围  ③已知命令名用 --cmd 精确查")
        print("      ④仍无结果则该内容可能在图片/扫描件中，或需互联网查询（标注待验证）。")
        return
    total_len = 0
    count = 0
    for i, r in enumerate(results, 1):
        remaining = max_chars - total_len
        if remaining <= 100:
            break
        text, _ = _truncate_line(r['text'], remaining)
        total_len += len(text)
        count = i
        print(f"\n{'='*60}")
        print(f"[{i}] {r['vendor']} / {r['device_type']} / {r['filename']}")
        print(f"匹配度: {r['score']}")
        print(f"{'='*60}")
        print(text)
    print(f"\n共返回 {count} 条结果，{total_len} 字符。")


def main():
    parser = argparse.ArgumentParser(description='NetCfg V2.0 知识库检索')
    parser.add_argument('--vendor', help='厂商: huawei/h3c/ruijie/zte/maipu/tplink/telecom')
    parser.add_argument('--type', help='设备类型: switch/router/firewall/wlan/olt/bras-sr/reference/transport')
    parser.add_argument('--query', help='检索关键词')
    parser.add_argument('--list', action='store_true', help='列出文档索引')
    parser.add_argument('--max', type=int, default=5, help='最大返回条数')
    parser.add_argument('--max-chars', type=int, default=MAX_RESULT_LEN, help='返回总字符上限（默认2000，可调大避免截断）')
    parser.add_argument('--cmd', action='store_true', help='精确命令查找模式：整串命令字面量匹配，适合已知确切命令名')
    parser.add_argument('--kb-dir', help='知识库目录路径（含 index.json）')
    args = parser.parse_args()

    kb_dir = find_kb_dir(args.kb_dir)
    index = load_index(kb_dir)

    if args.list:
        list_docs(index, args.vendor, args.type)
        return
    if not args.query:
        parser.print_help()
        return

    if args.cmd:
        results = search_cmd(index, args.query, kb_dir, args.vendor, args.type, args.max)
    else:
        results = search(index, args.query, kb_dir, args.vendor, args.type, args.max)
    format_results(results, args.query, args.max_chars)


if __name__ == '__main__':
    main()