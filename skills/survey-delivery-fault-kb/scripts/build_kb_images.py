#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
勘察设计与交付故障知识库 - PDF 图片资产构建器（KB Image Asset Builder）

从原 PDF 提取内嵌位图与纯截图页整页渲染，生成:
  references/images/            图片文件（p{页码}-{序号}.{png|jpeg}、整页 p{页码}-full.png）
  references/images_index.json  页码→图片索引（供 kb.py images / image 命令调用）

提取规则:
  - 内嵌位图: 跳过小于 --min 的图标级小图; 同一 xref 多页复用只落盘一份(文件名取首次出现页)
  - 装饰图过滤: 同一图片出现超过 --decor 页视为页眉/水印类装饰, 全部跳过
  - 纯截图页: 页面有效文本 < 40 字符时, 整页渲染一张 -full.png(150dpi), 内嵌图照常提取
  - 本脚本不改动 kb_data.json 与既有检索链路, 图片能力为独立增量路径

依赖: pymupdf（TeleAgent 自带 Python runtime 已内置; 缺失时: python -m pip install pymupdf）

用法:
  python build_kb_images.py                                   # 自动探测常见路径提取
  python build_kb_images.py --pdf "C:\\...\\勘察设计与交付故障知识库.pdf"
  python build_kb_images.py --pdf <路径> --clean --dpi 120    # 清空重提 + 降 DPI

安全提示: 截图可能含未脱敏的平台界面与配置信息, images/ 目录仅限本机授权检索使用,
禁止随技能包外发; 分享时请先删除 images/ 与 images_index.json。
"""
import argparse
import json
import os
import re
import sys
from datetime import date

SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
DEFAULT_OUT = os.path.join(SCRIPT_DIR, os.pardir, "references", "images")
DEFAULT_INDEX = os.path.join(SCRIPT_DIR, os.pardir, "references", "images_index.json")

PDF_CANDIDATES = [
    r"C:\xitongchangyongruanjian\勘察设计与交付故障知识库.pdf",
    os.path.join(os.path.expanduser("~"), "Desktop", "勘察设计与交付故障知识库.pdf"),
    os.path.join(os.path.expanduser("~"), "Downloads", "勘察设计与交付故障知识库.pdf"),
]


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


def page_body_text(page):
    """去页码后的有效正文行列表"""
    lines = [l.strip() for l in (page.get_text() or "").splitlines() if l.strip()]
    return [l for l in lines if not re.fullmatch(r"\d{1,3}", l)]


def main():
    _stdout_utf8()
    p = argparse.ArgumentParser(description="提取知识库 PDF 内嵌图片并生成索引")
    p.add_argument("--pdf", default=None, help="原 PDF 路径(缺省自动探测)")
    p.add_argument("--out", default=DEFAULT_OUT, help="图片输出目录")
    p.add_argument("--index", default=DEFAULT_INDEX, help="索引 JSON 输出路径")
    p.add_argument("--dpi", type=int, default=150, help="纯截图页整页渲染 DPI(默认150)")
    p.add_argument("--min", type=int, default=40, help="内嵌图最小边像素, 小于则跳过(默认40)")
    p.add_argument("--decor", type=int, default=20, help="同一图片出现超过 N 页视为装饰(默认20)")
    p.add_argument("--clean", action="store_true", help="先清空输出目录再提取")
    args = p.parse_args()

    try:
        import pymupdf
    except ImportError:
        sys.exit("[ERROR] 需要 pymupdf: python -m pip install pymupdf")

    pdf_path = find_pdf(args.pdf)
    out_dir = os.path.abspath(args.out)
    index_path = os.path.abspath(args.index)

    if args.clean and os.path.isdir(out_dir):
        import shutil
        shutil.rmtree(out_dir)
        print(f"已清空输出目录: {out_dir}")
    os.makedirs(out_dir, exist_ok=True)

    doc = pymupdf.open(pdf_path)
    print(f"PDF: {pdf_path}")
    print(f"页数: {doc.page_count}")

    # ---- pass 1: 统计每个 xref 出现的页数, 识别页眉/水印类装饰图 ----
    page_xrefs = []          # 每页过滤顺序的 xref 列表
    xref_pages = {}          # xref -> 出现页码集合
    for pno in range(doc.page_count):
        xrefs = []
        for im in doc[pno].get_images(full=True):
            xr = im[0]
            xrefs.append(xr)
            xref_pages.setdefault(xr, set()).add(pno)
        page_xrefs.append(xrefs)
    decor = {xr for xr, ps in xref_pages.items() if len(ps) > args.decor}
    if decor:
        print(f"装饰图(出现>{args.decor}页, 判为页眉/水印): {len(decor)} 个 xref, 全部跳过")

    # ---- pass 2: 逐页提取 ----
    saved = {}               # xref -> {"file":..., "w":..., "h":..., "kb":...}
    pages_out = {}
    n_full = n_embed = 0
    for pno, xrefs in enumerate(page_xrefs):
        pno1 = pno + 1
        page = doc[pno]
        entries = []
        seq = 0
        for xr in xrefs:
            if xr in decor:
                continue
            if xr in saved:
                entries.append(dict(saved[xr]))
                continue
            try:
                info = doc.extract_image(xr)
            except Exception as e:
                print(f"  [WARN] p{pno1} xref{xr} 提取失败: {e}", file=sys.stderr)
                continue
            w, h = info["width"], info["height"]
            if w < args.min or h < args.min:
                continue
            seq += 1
            fname = f"p{pno1:03d}-{seq:02d}.{info['ext']}"
            with open(os.path.join(out_dir, fname), "wb") as f:
                f.write(info["image"])
            kb = round(len(info["image"]) / 1024.0, 1)
            saved[xr] = {"file": fname, "w": w, "h": h, "kb": kb}
            entries.append(dict(saved[xr]))
            n_embed += 1

        full = None
        body = page_body_text(page)
        body_chars = sum(len(l) for l in body)
        has_visual = bool(entries) or bool(page.get_drawings())
        if args.dpi > 0 and body_chars < 40 and has_visual:
            full = f"p{pno1:03d}-full.png"
            pix = page.get_pixmap(dpi=args.dpi)
            pix.save(os.path.join(out_dir, full))
            n_full += 1

        if entries or full:
            rec = {}
            if full:
                rec["full"] = full
            if entries:
                rec["images"] = entries
            pages_out[str(pno1)] = rec

    # ---- 写索引 ----
    total_kb = sum(os.path.getsize(os.path.join(out_dir, f)) for f in os.listdir(out_dir)) / 1024.0
    index = {
        "meta": {
            "title": "勘察设计与交付故障知识库-图片索引",
            "built": str(date.today()),
            "pdf": os.path.basename(pdf_path),
            "pdf_pages": doc.page_count,
            "pages_with_images": len(pages_out),
            "embedded_images": n_embed,
            "fullpage_renders": n_full,
            "decor_skipped": len(decor),
            "dpi": args.dpi,
            "min_px": args.min,
            "images_dir": "references/images",
            "images_kb": round(total_kb, 1),
            "notes": [
                "文件命名: p页码-序号.ext 为该页第 N 张内嵌图; p页码-full.png 为纯截图页整页渲染(150dpi)。",
                "纯截图页(有效文本<40字符)同时保留整页渲染与内嵌大图; 含文本页仅提取内嵌位图。",
                "截图可能含未脱敏的平台界面与配置信息, 仅限本机授权检索使用; 分享技能包前删除 images/ 与本索引。",
                "重建: python scripts/build_kb_images.py --pdf <原PDF> --clean",
            ],
        },
        "pages": pages_out,
    }
    os.makedirs(os.path.dirname(index_path), exist_ok=True)
    with open(index_path, "w", encoding="utf-8") as f:
        json.dump(index, f, ensure_ascii=False, indent=1)

    print(f"\n提取完成:")
    print(f"  有图页: {len(pages_out)} / {doc.page_count}")
    print(f"  内嵌图(去重复用): {n_embed} 张    整页渲染: {n_full} 页")
    print(f"  图片目录: {out_dir}  ({total_kb/1024.0:.1f} MB)")
    print(f"  索引: {index_path}")
    print(f"\n调用: kb.py images <子节ID|页码> 列清单; kb.py image <页码[-序号]|子节ID> 取图片绝对路径")


if __name__ == "__main__":
    main()
