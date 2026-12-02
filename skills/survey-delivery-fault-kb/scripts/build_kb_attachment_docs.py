#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
勘察设计与交付故障知识库 - 附件文档内容构建器（KB Attachment Docs Builder）

解析 references/attachments/ 下已下载的附件原件（由语雀批量下载），提取文本内容
入库为可检索数据，并与主库子节建立归属映射:

  references/attachments_docs.json  附件全文数据（每个附件: 文本行/归属子节/引用页码）

解析能力:
  pdf  → pymupdf 逐页提文本（页码保留）; 0文本层的图片型PDF自动整页渲染(150dpi)到
         attachments/img/, 记录 render_files 供 kb.py 输出读图路径
  docx → zipfile+XML 纯标准库（word/document.xml 段落）
  pptx → zipfile+XML（ppt/slides/*.xml）
  xlsx → zipfile+XML（xl/sharedStrings.xml）
  txt/sh/svg → 文本直读（utf-8/gbk 自适应）; svg 提取 text 节点
  doc/chm → 二进制老格式, 不提取文本, 标记后原件仍可直接调用

脱敏与安全: 复用 build_kb.py 的三层脱敏(sanitize)与凭据残留扫描(fail-loud),
与主库同一规则源; 外部精确规则同样经 $TELEAGENT_CONFIG_DIR/sanitization/ 加载。
附件原件目录 references/attachments/ 仅限本机授权使用, 分享技能包前必须删除。

依赖: pymupdf（TeleAgent 自带 runtime 已内置）
用法:
  python build_kb_attachment_docs.py                # 解析并生成 attachments_docs.json
  python build_kb_attachment_docs.py --scan-only    # 仅做凭据残留扫描不落盘
"""
import argparse
import json
import os
import re
import sys
import zipfile
from datetime import date
from xml.etree import ElementTree

SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
REF_DIR = os.path.abspath(os.path.join(SCRIPT_DIR, os.pardir, "references"))
ATT_DIR = os.path.join(REF_DIR, "attachments")
KB_DATA = os.path.join(REF_DIR, "kb_data.json")
OUT_PATH = os.path.join(REF_DIR, "attachments_docs.json")

sys.path.insert(0, SCRIPT_DIR)
import build_kb  # 复用同目录主库构建器的脱敏三层机制与凭据扫描


def _stdout_utf8():
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
        sys.stderr.reconfigure(encoding="utf-8", errors="replace")
    except Exception:
        pass


def extract_pdf(path):
    import pymupdf
    lines = []
    doc = pymupdf.open(path)
    for pno in range(doc.page_count):
        for raw in (doc[pno].get_text() or "").split("\n"):
            t = raw.strip()
            if t:
                lines.append({"p": pno + 1, "t": t})
    doc.close()
    return lines


def _xml_text(path, inner, tag_iter):
    """zip 容器 XML 文本提取通用器"""
    lines = []
    with zipfile.ZipFile(path) as z:
        names = [n for n in z.namelist() if inner(n)]
        for n in names:
            try:
                root = ElementTree.fromstring(z.read(n))
            except Exception:
                continue
            texts = tag_iter(root)
            if texts:
                joined = "\n".join(texts)
                for t in joined.split("\n"):
                    t = t.strip()
                    if t:
                        lines.append({"p": 0, "t": t})
    return lines


def extract_docx(path):
    W = "{http://schemas.openxmlformats.org/wordprocessingml/2006/main}"
    inner = lambda n: n == "word/document.xml"
    def walker(root):
        out = []
        for para in root.iter(W + "p"):
            buf = "".join(t.text or "" for t in para.iter(W + "t"))
            if buf.strip():
                out.append(buf)
        return out
    return _xml_text(path, inner, walker)


def extract_pptx(path):
    A = "{http://schemas.openxmlformats.org/drawingml/2006/main}"
    inner = lambda n: re.match(r"ppt/slides/slide\d+\.xml$", n)
    def walker(root):
        out = []
        for para in root.iter(A + "p"):
            buf = "".join(t.text or "" for t in para.iter(A + "t"))
            if buf.strip():
                out.append(buf)
        return out
    return _xml_text(path, inner, walker)


def extract_xlsx(path):
    inner = lambda n: n == "xl/sharedStrings.xml"
    def walker(root):
        out = []
        for t in root.iter():
            if t.tag.endswith("}t") and t.text:
                out.append(t.text)
        return out
    return _xml_text(path, inner, walker)


def extract_svg(path):
    lines = []
    try:
        root = ElementTree.parse(path).getroot()
        for el in root.iter():
            if el.tag.endswith("}text") or el.tag.endswith("}tspan"):
                if (el.text or "").strip():
                    lines.append({"p": 0, "t": el.text.strip()})
    except Exception:
        pass
    return lines


def extract_plain(path):
    raw = None
    for enc in ("utf-8", "gb18030"):
        try:
            raw = open(path, encoding=enc).read()
            break
        except (UnicodeDecodeError, LookupError):
            continue
    if raw is None:
        raw = open(path, encoding="utf-8", errors="replace").read()
    lines = []
    for t in raw.split("\n"):
        t = t.rstrip()
        if t.strip():
            lines.append({"p": 0, "t": t.strip()})
    return lines


EXTRACTORS = {
    ".pdf": extract_pdf, ".docx": extract_docx, ".pptx": extract_pptx,
    ".xlsx": extract_xlsx, ".svg": extract_svg,
    ".txt": extract_plain, ".sh": extract_plain,
}
BINARY_NOTE = {
    ".doc": "老版二进制格式(.doc), 未提取文本; 原件在 references/attachments/ 可直接调用",
    ".chm": "编译型帮助文件(.chm), 未提取文本; 原件在 references/attachments/ 可直接调用",
}
IMG_DIR = os.path.join(ATT_DIR, "img")


def render_image_pages(path, base_name):
    """0 文本 PDF 的含图页整页渲染(150dpi); 返回渲染文件名列表"""
    import pymupdf
    out = []
    doc = pymupdf.open(path)
    for pno in range(doc.page_count):
        page = doc[pno]
        if not page.get_images():
            continue
        fname = f"{base_name}_p{pno + 1}.png"
        page.get_pixmap(dpi=150).save(os.path.join(IMG_DIR, fname))
        out.append(fname)
    doc.close()
    return out


def build_sub_map(kb_data):
    """附件名(fold) → [{sub_id, sub_title, kb_pages}] 归属映射"""
    m = {}
    for ch in kb_data["chapters"]:
        for sub in ch["subsections"]:
            for a in sub["attachments"]:
                m.setdefault(build_kb.fold(a) if hasattr(build_kb, "fold") else
                             json_key(a), []).append(
                    {"sub_id": sub["id"], "sub_title": sub["title"], "kb_pages": sub["pages"]})
    return m


def json_key(s):
    import unicodedata
    return unicodedata.normalize("NFKC", s).lower().replace(" ", "").replace("\u3000", "")


def main():
    _stdout_utf8()
    p = argparse.ArgumentParser(description="解析附件原件生成附件内容数据")
    p.add_argument("--scan-only", action="store_true", help="仅凭据残留扫描不落盘")
    args = p.parse_args()

    # 加载外部精确脱敏规则(与主库重建同一机制)
    build_kb._EXT_RULES = build_kb.load_external_rules()

    if not os.path.isdir(ATT_DIR):
        sys.exit(f"[ERROR] 附件目录不存在: {ATT_DIR}（先完成附件下载）")
    files = sorted(f for f in os.listdir(ATT_DIR)
                   if os.path.isfile(os.path.join(ATT_DIR, f)))
    print(f"附件目录: {ATT_DIR}  ({len(files)} 个文件)")

    kb_data = json.load(open(KB_DATA, encoding="utf-8"))
    sub_map = build_sub_map(kb_data)

    docs, skips = [], []
    n_line = 0
    type_stat = {}
    for fname in files:
        fpath = os.path.join(ATT_DIR, fname)
        ext = os.path.splitext(fname)[1].lower()
        size_kb = round(os.path.getsize(fpath) / 1024.0, 1)
        doc = {"name": fname, "type": ext.lstrip("."), "size_kb": size_kb,
               "sub_ids": [], "sub_titles": [], "kb_pages": []}
        for rec in sub_map.get(json_key(fname), []):
            if rec["sub_id"] not in doc["sub_ids"]:
                doc["sub_ids"].append(rec["sub_id"])
                doc["sub_titles"].append(rec["sub_title"])
                doc["kb_pages"].extend(rec["kb_pages"])
        try:
            if ext in EXTRACTORS:
                raw_lines = EXTRACTORS[ext](fpath)
                lines = []
                for l in raw_lines:
                    t = build_kb.sanitize(l["t"])
                    t = re.sub(r"[ \t]+$", "", t)
                    if t:
                        lines.append({"p": l["p"], "t": t})
                doc["lines"] = lines
                n_line += len(lines)
                type_stat[ext] = type_stat.get(ext, 0) + len(lines)
                if ext == ".pdf" and not lines:
                    # 图片型 PDF: 无文本层, 整页渲染含图页供读图调用
                    base = re.sub(r"[\\/:*?\"<>|]", "_", os.path.splitext(fname)[0])
                    os.makedirs(IMG_DIR, exist_ok=True)
                    renders = render_image_pages(fpath, base)
                    if renders:
                        doc["render_files"] = renders
                        doc["note"] = f"图片型PDF, 无文本层, 已整页渲染 {len(renders)} 页到 attachments/img/"
                        skips.append(f"{fname} (图片型→渲染{len(renders)}页)")
                    else:
                        skips.append(f"{fname} (0文本0图)")
                elif not lines:
                    skips.append(f"{fname} (提取0行)")
            elif ext in BINARY_NOTE:
                doc["lines"] = None
                doc["note"] = BINARY_NOTE[ext]
                skips.append(f"{fname} ({ext})")
            else:
                doc["lines"] = None
                doc["note"] = f"未知格式 {ext}, 未提取文本"
                skips.append(f"{fname} ({ext})")
        except Exception as e:
            doc["lines"] = None
            doc["note"] = f"解析失败: {type(e).__name__}: {str(e)[:60]}"
            skips.append(f"{fname} [解析异常]")
        docs.append(doc)

    # ---------- 凭据残留扫描(fail-loud, 与主库一致) ----------
    leaks = []
    for d in docs:
        if not d.get("lines"):
            continue
        blob = "\n".join(l["t"] for l in d["lines"])
        leaks.extend(build_kb.scan_credentials(blob, f"[附件 {d['name']}]"))
    if leaks:
        print("\n[ERROR] 附件内容凭据残留扫描发现疑似泄露, 数据不可用:", file=sys.stderr)
        for loc, label, txt in leaks[:40]:
            print(f"  - {loc} [{label}] {txt}", file=sys.stderr)
        print("\n处理方法: 将无法模式化的凭据写入外部私有规则文件"
              "$TELEAGENT_CONFIG_DIR/sanitization/survey-delivery-fault-kb-rules.json 后重新运行。",
              file=sys.stderr)
        sys.exit(1)

    n_text = sum(1 for d in docs if d.get("lines"))
    data = {
        "meta": {
            "title": "勘察设计与交付故障知识库-附件内容数据",
            "built": str(date.today()),
            "attachments_total": len(docs),
            "text_extracted": n_text,
            "lines_total": n_line,
            "unextracted": len(skips),
            "type_lines": {k: v for k, v in sorted(type_stat.items())},
            "notes": [
                "附件原件位于 references/attachments/(语雀下载, 需登录态), 内容行已过主库同源三层脱敏。",
                "lines 的 p 为附件内部页码(pdf); 0 表示无页码单元(段落/单元格/行)。",
                "sub_ids/kb_pages 为该附件在主库中的归属子节与知识库引用页码, 可双向跳转。",
                "图片型PDF(无文本层)已整页渲染到 attachments/img/, render_files 为渲染文件名, kb.py docs 命中时输出读图路径。",
                "doc/chm 老格式未提取文本, 原件可直接调用; 附件原件目录禁止随包外发。",
                "重建: 先重新下载附件, 再 python scripts/build_kb_attachment_docs.py。",
            ],
        },
        "docs": docs,
    }
    if args.scan_only:
        print(f"扫描模式: 凭据残留 0 疑似, 文本附件 {n_text}/{len(docs)}, 行 {n_line}")
        return
    with open(OUT_PATH, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, separators=(",", ":"))
    print(f"\n解析完成: 文本入库 {n_text}/{len(docs)} 个, 共 {n_line} 行")
    for k, v in sorted(type_stat.items()):
        print(f"  {k}: {v} 行")
    if skips:
        print(f"未提取文本 {len(skips)} 个: " + "; ".join(skips[:6]) + ("..." if len(skips) > 6 else ""))
    print(f"凭据残留扫描: 通过(0 疑似) ✅")
    print(f"输出: {OUT_PATH}  ({os.path.getsize(OUT_PATH)/1048576:.1f} MB)")


if __name__ == "__main__":
    main()
