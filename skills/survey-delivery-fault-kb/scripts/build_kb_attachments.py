#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
勘察设计与交付故障知识库 - 附件链接资产构建器（KB Attachment Link Builder）

原 PDF（语雀导出）未内嵌附件文件本体，但 📎 附件引用保留了语雀附件下载链接注释
（https://www.yuque.com/attachments/...）。本脚本将链接注释 URI 与 📎 文件名做
几何对齐（链接矩形 ∩ 文本行矩形），生成:

  references/attachments_index.json  附件名 → 语雀下载 URL 映射索引

对齐规则:
  - 逐页取链接注释 rect+uri 与含 📎 的文本行 bbox 相交配对
  - 一行恰一个附件名时配对（多附件名行宁缺毋滥跳过）; 多链接取与名称水平重叠最大者
  - 同名附件多处引用合并, 记录全部出现页码
  - kb.py attachments / show 命令在有索引时直接附出 URL, 原无索引行为不变

依赖: pymupdf（TeleAgent 自带 Python runtime 已内置; 缺失时 pip install pymupdf）

用法:
  python build_kb_attachments.py                                # 自动探测原 PDF
  python build_kb_attachments.py --pdf "C:\\...\\勘察设计与交付故障知识库.pdf"

安全提示: 附件 URL 指向内部语雀知识库资源, 需相应访问权限; 索引含内部资料地址,
仅限本机授权检索使用, 分享技能包前酌情删除本索引。
"""
import argparse
import json
import os
import re
import sys
from datetime import date

SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
DEFAULT_INDEX = os.path.join(SCRIPT_DIR, os.pardir, "references", "attachments_index.json")

PDF_CANDIDATES = [
    r"C:\xitongchangyongruanjian\勘察设计与交付故障知识库.pdf",
    os.path.join(os.path.expanduser("~"), "Desktop", "勘察设计与交付故障知识库.pdf"),
    os.path.join(os.path.expanduser("~"), "Downloads", "勘察设计与交付故障知识库.pdf"),
]

# 与 build_kb.py 保持一致的附件扩展名集
EXT = r"\.(?:pdf|docx?|pptx?|xlsx?|txt|svg|png|chm|sh|iso|zip|vsdx?)"


def _stdout_utf8():
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
        sys.stderr.reconfigure(encoding="utf-8", errors="replace")
    except Exception:
        pass


def find_pdf(explicit):
    if explicit:
        if os.path.exists(explicit):
            return explicit
        sys.exit(f"[ERROR] 指定的 PDF 不存在: {explicit}")
    cands = []
    env = os.getenv("SURVEY_KB_PDF")
    if env:
        cands.append(env)
    cands.extend(PDF_CANDIDATES)
    for c in cands:
        if os.path.exists(c):
            return c
    sys.exit("[ERROR] 未找到原 PDF, 请用 --pdf 指定路径, 或设置环境变量 SURVEY_KB_PDF")


def norm_name(s):
    """附件名规范化(与 kb.py 的 fold 一致的轻量版, 供 kb.py 匹配时大小写/全角不敏感)"""
    import unicodedata
    return unicodedata.normalize("NFKC", s).lower().replace(" ", "").replace("\u3000", "")


def page_attachment_lines(page):
    """返回该页含 📎 的行: [(行bbox, 行文本, [附件名...])]"""
    out = []
    d = page.get_text("dict")
    for blk in d.get("blocks", []):
        for ln in blk.get("lines", []):
            text = "".join(sp.get("text", "") for sp in ln.get("spans", []))
            if "📎" not in text:
                continue
            names = []
            for seg in text.split("📎")[1:]:
                m = re.match(r"^(.*?" + EXT + r")", seg.strip())
                if m:
                    names.append(m.group(1).strip())
            out.append((ln["bbox"], text, names))
    return out


def main():
    _stdout_utf8()
    p = argparse.ArgumentParser(description="提取 📎 附件下载链接生成附件索引")
    p.add_argument("--pdf", default=None, help="原 PDF 路径(缺省自动探测)")
    p.add_argument("--index", default=DEFAULT_INDEX, help="索引 JSON 输出路径")
    args = p.parse_args()

    try:
        import pymupdf
    except ImportError:
        sys.exit("[ERROR] 需要 pymupdf: python -m pip install pymupdf")

    pdf_path = find_pdf(args.pdf)
    index_path = os.path.abspath(args.index)
    doc = pymupdf.open(pdf_path)
    print(f"PDF: {pdf_path}  ({doc.page_count} 页)")

    n_uri_total = 0
    items = {}          # 规范名 -> {"name":原名, "url":..., "pages":[...]}
    paired, skipped_multi = 0, 0

    for pno in range(doc.page_count):
        page = doc[pno]
        links = [lk for lk in page.get_links() if lk.get("uri")]
        n_uri_total += len(links)
        if not links:
            continue
        att_lines = page_attachment_lines(page)
        if not att_lines:
            continue
        for lbbox, text, names in att_lines:
            if len(names) != 1:
                # 一行多附件名: 链接与名称对应关系不可靠, 跳过
                if names:
                    skipped_multi += 1
                continue
            name = names[0]
            # 与该行相交的链接
            hit = []
            for lk in links:
                r = lk["from"]
                if r.y0 < lbbox[3] and r.y1 > lbbox[1] and r.x0 < lbbox[2] and r.x1 > lbbox[0]:
                    overlap = min(r.x1, lbbox[2]) - max(r.x0, lbbox[0])
                    hit.append((overlap, lk["uri"]))
            if not hit:
                continue
            hit.sort(key=lambda x: -x[0])
            url = hit[0][1]
            key = norm_name(name)
            if key in items:
                if pno + 1 not in items[key]["pages"]:
                    items[key]["pages"].append(pno + 1)
                # 首次出现的 URL 优先保留
            else:
                items[key] = {"name": name, "url": url, "pages": [pno + 1]}
                paired += 1

    out_items = sorted(items.values(), key=lambda x: x["pages"][0])
    index = {
        "meta": {
            "title": "勘察设计与交付故障知识库-附件链接索引",
            "built": str(date.today()),
            "pdf": os.path.basename(pdf_path),
            "pdf_pages": doc.page_count,
            "uri_links_total": n_uri_total,
            "attachments_matched": len(out_items),
            "multi_name_lines_skipped": skipped_multi,
            "notes": [
                "📎 附件原 PDF 未内嵌文件本体, 链接为语雀附件下载地址, 需相应知识库访问权限/登录态。",
                "同名附件多处引用合并为一条, pages 记录全部出现页码。",
                "重建: python scripts/build_kb_attachments.py --pdf <原PDF>。",
                "索引含内部资料地址, 仅限本机授权使用; 分享技能包前酌情删除本索引。",
            ],
        },
        "items": out_items,
    }
    os.makedirs(os.path.dirname(index_path), exist_ok=True)
    with open(index_path, "w", encoding="utf-8") as f:
        json.dump(index, f, ensure_ascii=False, indent=1)

    print(f"页面链接注释(uri): {n_uri_total} 个")
    print(f"📎 附件对齐成功: {len(out_items)} 个附件名(跳过多名称行 {skipped_multi})")
    for it in out_items[:10]:
        print(f"  p{it['pages'][0]:3d} {it['name'][:46]}")
    if len(out_items) > 10:
        print(f"  ... 另 {len(out_items) - 10} 个")
    print(f"\n索引: {index_path}")
    print("调用: kb.py attachments <关键词> 命中时直接附出下载链接")


if __name__ == "__main__":
    main()
