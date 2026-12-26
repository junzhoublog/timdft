#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
勘察设计与交付故障知识库 CLI（零依赖，Python 3.7+）

用法:
  python kb.py toc                          # 章节目录树
  python kb.py list [章ID]                  # 列出章/章内子节 (如 list 06)
  python kb.py search <关键词> [关键词...]  # 全文检索, 多关键词默认 AND
  python kb.py show <ID>                    # 显示子节全文 (如 show 09-03) 或整章 (如 show 09)
  python kb.py attachments [关键词]         # 附件文件名检索
  python kb.py links [关键词]               # 外部链接检索
  python kb.py images [ID|页码]              # 图片清单（需先构建图片索引）
  python kb.py image <页码[-序号]|ID>...    # 取图片绝对路径供读图工具调用
  python kb.py docs [关键词]...             # 附件内容检索（需先解析附件文档）
  python kb.py docs --full <附件名关键词>    # 显示单个附件全文
  python kb.py query <关键词>...             # 联合检索: 主库速记+附件手册全文+图片语义一次查全(分组展示)
  python kb.py search-images <关键词>...     # 图片语义检索, 按描述内容找图(需 image_desc.json)
  python kb.py stats                        # 知识库统计

search 选项:  --or 任一关键词命中 / -n N 结果上限(默认15) / --ch ID 限定章
快捷别名:    t/toc, ls/list, s/find/search, cat/view/show, a/att/attachments, ln/links,
             imgs/images, img/image, adoc/docs, q/query, si/search-images
图片调用:    索引随包分发, 图片本体不随包(凭原始资料离线构建后命令路径输出即生效); 
              image 输出本地图片绝对路径, AI 可将路径交给读图能力查看截拓图/配置截图
图片语义:    references/image_desc.json (AI 读图生成的 文件名→一句话描述, 第5层独立增量资产);
              search-images 按描述内容找图, 覆盖主库截图与图片型附件渲染图; 描述生成流程见
              描述数据由作者离线流程维护
附件内容:    附件原件已归档到工作空间「勘察设计与交付故障知识库-附件原件归档」目录; 重建时先移回
              附件内容数据由作者离线流程构建入库
              (主库同源三层脱敏+凭据扫描); .doc/.chm 老格式提取工具见离线完整版 scripts 目录
"""
import argparse
import json
import os
import re
import sys
import unicodedata

SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))

# 自愈清理: 字节码缓存目录属平台上架非法后缀文件, 发现即删(缓存可再生, 无副作用)
try:
    _SELF_CACHE = os.path.join(SCRIPT_DIR, '__pycache__')
    if os.path.isdir(_SELF_CACHE):
        import shutil as _shutil
        _shutil.rmtree(_SELF_CACHE, ignore_errors=True)
except Exception:
    pass
DATA_PATH = os.path.join(SCRIPT_DIR, os.pardir, "references", "kb_data.json")
INDEX_PATH = os.path.join(SCRIPT_DIR, os.pardir, "references", "images_index.json")
IMAGES_DIR = os.path.join(SCRIPT_DIR, os.pardir, "references", "images")
ATT_INDEX_PATH = os.path.join(SCRIPT_DIR, os.pardir, "references", "attachments_index.json")
ATT_DOCS_PATH = os.path.join(SCRIPT_DIR, os.pardir, "references", "attachments_docs.json")
IMG_DESC_PATH = os.path.join(SCRIPT_DIR, os.pardir, "references", "image_desc.json")


def _stdout_utf8():
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
        sys.stderr.reconfigure(encoding="utf-8", errors="replace")
    except Exception:
        pass


def fold(s):
    """匹配用规范化: NFKC + 小写 + 去空白(全角标点被 NFKC 半角化, 检索不受标点形态影响)"""
    return unicodedata.normalize("NFKC", s).lower().replace(" ", "").replace("\u3000", "")


SYNONYMS_PATH = os.path.join(SCRIPT_DIR, os.pardir, "references", "synonyms.json")


def _load_synonyms():
    """加载同义词表 (失败返回空 dict, 不影响检索)"""
    try:
        with open(SYNONYMS_PATH, encoding="utf-8") as f:
            return json.load(f)
    except Exception:
        return {}


def _build_groups(raw_terms, synonyms):
    """构建同义词组: 每个原词 + 其同义词组成员构成一个组
    返回 [['词1','同义1','同义2'], ['词2',...], ...]
    无同义词时每组只有一个词
    """
    terms = [fold(t) for t in raw_terms]
    if not synonyms:
        return [[t] for t in terms]
    groups = []
    used = set()
    for term in terms:
        if term in used:
            continue
        group = [term]
        used.add(term)
        for syn_group in synonyms.values():
            folded_group = [fold(s) for s in syn_group]
            if term in folded_group:
                for s in folded_group:
                    if s not in used:
                        group.append(s)
                        used.add(s)
                break
        groups.append(group)
    return groups


def _split_terms(raw_terms):
    """把每个参数按空白拆成多个词 (修复 Windows 终端引号传整句的 bug; 用标准库方法拆分)"""
    result = []
    for t in raw_terms:
        result.extend(t.split())
    return result


def load():
    with open(DATA_PATH, encoding="utf-8") as f:
        return json.load(f)


def load_index():
    """图片索引(独立增量资产); 未构建/损坏时返回 None, 不影响文本检索链路"""
    if not os.path.exists(INDEX_PATH):
        return None
    try:
        with open(INDEX_PATH, encoding="utf-8") as f:
            return json.load(f)
    except Exception:
        return None


def load_att_index():
    """附件链接索引(独立增量资产); 未构建/损坏时返回 None"""
    if not os.path.exists(ATT_INDEX_PATH):
        return None
    try:
        with open(ATT_INDEX_PATH, encoding="utf-8") as f:
            return json.load(f)
    except Exception:
        return None


def _att_urls():
    """附件名(fold) → 语雀下载URL 映射; 索引缺失返回 {}"""
    idx = load_att_index()
    if not idx:
        return {}
    return {fold(it["name"]): it["url"] for it in idx.get("items", [])}


def _origin_dirs():
    """本机附件原件归档目录候选(可选能力): 环境变量 KB_ORIGIN_DIR 优先;
    另尝试工作空间下的「勘察设计与交付故障知识库-附件原件归档」(存在才用)"""
    out = []
    env = os.environ.get("KB_ORIGIN_DIR")
    if env:
        out.append(env)
    home = os.path.expanduser("~")
    out.append(os.path.join(home, ".local", "share", "TeleAgent", "TeleAgent的工作空间",
                            "勘察设计与交付故障知识库-附件原件归档"))
    return out


def _origin_path(name):
    """在候选归档目录里按原文件名找附件原件; 找到返回绝对路径, 否则 None"""
    for d in _origin_dirs():
        p = os.path.join(d, name)
        if os.path.isfile(p):
            return os.path.abspath(p)
    return None


def load_att_docs():
    """附件内容数据(独立增量资产); 未构建/损坏时返回 None
    支持两种形态: 整体文件 attachments_docs.json, 或分片 attachments_docs_part*.json
    (分片形态用于满足分享平台单文件体积上限; part1 携带 meta+首批 docs, 其余分片
     仅含 docs, 加载时按序号拼接还原完整数据, 对上层调用方完全透明)"""
    try:
        ref_dir = os.path.join(SCRIPT_DIR, os.pardir, "references")
        if os.path.exists(ATT_DOCS_PATH):
            with open(ATT_DOCS_PATH, encoding="utf-8") as f:
                return json.load(f)
        parts = sorted(
            fn for fn in os.listdir(ref_dir)
            if fn.startswith("attachments_docs_part") and fn.endswith(".json")
        )
        if not parts:
            return None
        merged = None
        for fn in parts:
            with open(os.path.join(ref_dir, fn), encoding="utf-8") as f:
                frag = json.load(f)
            if merged is None:
                merged = {"meta": frag.get("meta", {}), "docs": list(frag.get("docs", []))}
            else:
                merged["docs"].extend(frag.get("docs", []))
        return merged
    except Exception:
        return None


def load_img_desc():
    """图片语义描述(第5层独立增量资产); 未构建/损坏时返回 None, 不影响其他命令"""
    if not os.path.exists(IMG_DESC_PATH):
        return None
    try:
        with open(IMG_DESC_PATH, encoding="utf-8") as f:
            return json.load(f)
    except Exception:
        return None


def _desc_img_path(fname):
    """描述命中图 → 实际绝对路径(主库 images/ 或附件渲染图 attachments/img/); 缺失返回 None"""
    p = os.path.join(IMAGES_DIR, fname)
    if os.path.exists(p):
        return os.path.abspath(p)
    p = os.path.join(SCRIPT_DIR, os.pardir, "references", "attachments", "img", fname)
    if os.path.exists(p):
        return os.path.abspath(p)
    return None


def _img_abs(fname):
    return os.path.abspath(os.path.join(IMAGES_DIR, fname))


def _range_page_recs(index, p_start, p_end):
    """页码范围内 (页码, full文件名, 内嵌图列表) 生成器"""
    for pno in range(p_start, p_end + 1):
        rec = index["pages"].get(str(pno))
        if rec:
            yield pno, rec.get("full"), rec.get("images", [])


def _index_missing_hint():
    print("图片索引未构建, 文本检索不受影响; 构建后可调用图片:")
    print("  (图片本体未随包分发, 检索用文本/索引/描述层)")


def _find_sub_by_id(data, target):
    for ch, sub in sub_entries(data):
        if sub["id"] == target:
            return ch, sub
    for ch in data["chapters"]:
        if ch["id"] == target:
            return ch, None
    return None, None


def sub_entries(data):
    """展平所有子节条目"""
    for ch in data["chapters"]:
        for sub in ch["subsections"]:
            yield ch, sub


def cmd_toc(data, _args):
    m = data["meta"]
    print(f"《{m['title']}》  {m['chapters']} 章 / {m['subsections']} 子节 / {m['lines']} 行 / "
          f"{m['unique_attachments']} 个附件引用")
    print()
    for ch in data["chapters"]:
        print(f"[{ch['id']}] {ch['title']}  (原PDF p{ch['pages'][0]}-p{ch['pages'][1]})")
        for sub in ch["subsections"]:
            att = f"  <附件x{len(sub['attachments'])}>" if sub["attachments"] else ""
            print(f"    [{sub['id']}] {sub['title']}{att}")
    print()
    print("提示: search <关键词> 检索全文; show <ID> 查看全文")


def cmd_list(data, args):
    cid = args.chapter
    if not cid:
        cmd_toc(data, args)
        return
    for ch in data["chapters"]:
        if ch["id"] == cid:
            print(f"[{ch['id']}] {ch['title']}  (原PDF p{ch['pages'][0]}-p{ch['pages'][1]})")
            for sub in ch["subsections"]:
                print(f"  [{sub['id']}] {sub['title']}  p{sub['pages'][0]}-p{sub['pages'][1]}  "
                      f"{len(sub['lines'])}行  附件{len(sub['attachments'])}  链接{len(sub['links'])}")
            return
    print(f"未找到章 {cid}, 用 toc 查看全部章节")


def _match_sub(sub, groups, mode_or, chapter_text=None):
    """返回 (是否命中, 每组命中行号列表, 得分)
    groups: [[词1,同义1,...], [词2,...], ...]
    AND 模式: 所有组都须命中 (组内任一词命中即可)
    OR 模式: 任一组命中即可
    章级 AND 兑底: 子节级未命中时, 检查整章是否每组都命中
    """
    lines_f = [fold(l["t"]) for l in sub["lines"]]
    title_f = fold(sub["title"]) + fold(sub["chapter"])
    group_hits = []  # 每组的 (行号列表, 标题命中)
    for group in groups:
        line_idx = set()
        title_hit = False
        for term in group:
            for i, t in enumerate(lines_f):
                if term in t:
                    line_idx.add(i)
            if term in title_f:
                title_hit = True
        group_hits.append((sorted(line_idx), title_hit))
    chapter_level = False
    if mode_or:
        ok = any(h[0] or h[1] for h in group_hits)
    else:
        ok = all(h[0] or h[1] for h in group_hits)
        if not ok and chapter_text is not None:
            ok = all(any(term in chapter_text for term in group) for group in groups)
            chapter_level = ok
    if not ok:
        return False, None, 0
    score = sum(len(h[0]) for h in group_hits)
    score += sum(20 for h in group_hits if h[1])
    if chapter_level and not all(h[0] or h[1] for h in group_hits):
        score = score // 2
    return True, group_hits, score


def cmd_search(data, args):
    raw = _split_terms(args.terms)
    groups = _build_groups(raw, _load_synonyms())
    mode_or = bool(getattr(args, "or", False))
    if not groups:
        print("用法: kb.py search <关键词> [关键词...]")
        return
    results = []
    for ch, sub in sub_entries(data):
        if args.ch and not sub["id"].startswith(args.ch):
            continue
        chapter_text = fold(ch["title"]) + "".join(fold(l["t"]) for s in ch["subsections"] for l in s["lines"])
        ok, hits, score = _match_sub(sub, groups, mode_or, chapter_text)
        if ok:
            results.append((score, ch, sub, hits))
    results.sort(key=lambda r: -r[0])
    if not results:
        print(f"未命中: {' OR '.join(args.terms) if mode_or else ' + '.join(args.terms)}")
        print("建议: 换同义词/缩短关键词, 或用 toc 浏览章节; 附件名检索用 attachments <关键词>")
        return
    n_limit = args.n or 15
    shown = results[:n_limit]
    for score, ch, sub, hits in shown:
        all_hit_lines = sorted({i for h in hits for i in h[0]})
        print(f"[{sub['id']}] {ch['title']} › {sub['title']}  "
              f"(p{sub['pages'][0]}-p{sub['pages'][1]}, 命中{len(all_hit_lines)}行, 得分{score})")
        for i in all_hit_lines[:3]:
            print(f"    p{sub['lines'][i]['p']:3d} | {sub['lines'][i]['t'][:76]}")
        if len(all_hit_lines) > 3:
            print(f"    ... 另有 {len(all_hit_lines) - 3} 行命中")
        if sub["attachments"]:
            print(f"    📎附件: {', '.join(sub['attachments'][:2])}"
                  + (f" 等{len(sub['attachments'])}个" if len(sub['attachments']) > 2 else ""))
        print(f"    查看全文: kb.py show {sub['id']}")
        print()
    if len(results) > n_limit:
        print(f"共 {len(results)} 个条目命中, 已显示前 {n_limit} 个; 调大 -n 查看更多")


def cmd_show(data, args):
    target = args.id
    # 章级
    for ch in data["chapters"]:
        if ch["id"] == target:
            subs = ch["subsections"]
            if len(subs) == 1:
                return cmd_show_sub(data, subs[0])
            print(f"[{ch['id']}] {ch['title']}  (原PDF p{ch['pages'][0]}-p{ch['pages'][1]})")
            for sub in subs:
                print(f"  [{sub['id']}] {sub['title']}  p{sub['pages'][0]}-p{sub['pages'][1]}")
            print(f"\n章内共 {len(subs)} 子节, 用 show <{'/'.join(sub['id'] for sub in subs)}> 查看具体内容")
            return
    # 子节级
    for ch, sub in sub_entries(data):
        if sub["id"] == target:
            return cmd_show_sub(data, sub)
    print(f"未找到条目 {target}, 用 toc/list 查看可用 ID")


def _link_url(lk):
    return lk["u"] if isinstance(lk, dict) else lk


def _link_ctx(lk):
    return lk.get("x", "") if isinstance(lk, dict) else ""


def _link_title(lk):
    return lk.get("t", "") if isinstance(lk, dict) else ""


def cmd_show_sub(data, sub):
    print(f"=" * 78)
    print(f"[{sub['id']}] {sub['chapter']} › {sub['title']}")
    print(f"原文页码: p{sub['pages'][0]}-p{sub['pages'][1]}")
    print(f"=" * 78)
    for l in sub["lines"]:
        print(f"p{l['p']:3d} | {l['t']}")
    if sub["attachments"]:
        print(f"\n{'-' * 78}\n📎 附件引用 ({len(sub['attachments'])}个, 原PDF未内嵌文件本体):")
        urls = _att_urls()
        for a in sub["attachments"]:
            print(f"    - {a}")
            u = urls.get(fold(a))
            if u:
                print(f"      ↳ 原件链接: {u}")
    if sub["links"]:
        print(f"\n\U0001F517 外部链接 ({len(sub['links'])}个):")
        for lk in sub["links"]:
            print(f"    - {_link_url(lk)}")
    index = load_index()
    if index:
        n_img = sum(len(imgs) + (1 if full else 0)
                    for _p, full, imgs in _range_page_recs(index, sub["pages"][0], sub["pages"][1]))
        if n_img:
            print(f"\n📷 本节图片 {n_img} 张: kb.py images {sub['id']} 列清单 / kb.py image {sub['id']} 取路径")
    att_docs = load_att_docs()
    if att_docs:
        parsed = []
        for a in sub["attachments"]:
            for d in att_docs["docs"]:
                if fold(d["name"]) != fold(a):
                    continue
                if d.get("lines"):
                    parsed.append((d["name"], f"{len(d['lines'])}行"))
                elif d.get("render_files"):
                    parsed.append((d["name"], f"图片型, {len(d['render_files'])}页渲染图"))
        if parsed:
            print(f"\n📄 本节附件全文 {len(parsed)} 篇 (kb.py docs --full <附件名> 直读):")
            for name, size_note in parsed:
                print(f"    - {name}  ({size_note})")


def cmd_attachments(data, args):
    raw = _split_terms(args.terms)
    groups = _build_groups(raw, _load_synonyms())
    flat = [t for g in groups for t in g]
    urls = _att_urls()
    seen = {}
    for ch, sub in sub_entries(data):
        for a in sub["attachments"]:
            fa = fold(a)
            if flat and not any(t in fa for t in flat):
                continue
            if a not in seen:
                seen[a] = sub
    if not seen:
        print("无匹配附件" if flat else "附件库为空")
        return
    print(f"附件引用 {len(seen)} 个:")
    n_link = 0
    for a, sub in sorted(seen.items()):
        print(f"  [{sub['id']}] {sub['title'][:30]:32s} | {a}")
        u = urls.get(fold(a))
        if u:
            n_link += 1
            print(f"      ↳ 原件链接: {u}")
    if urls:
        print(f"\n({len(seen)} 个中 {n_link} 个已对齐语雀原件下载链接; 浏览器登录语雀后可直接下载)")


def cmd_links(data, args):
    raw = _split_terms(args.terms)
    groups = _build_groups(raw, _load_synonyms())
    flat = [t for g in groups for t in g]
    seen = []
    for ch, sub in sub_entries(data):
        for lk in sub["links"]:
            hay = fold(_link_url(lk) + " " + _link_ctx(lk) + " " + sub["title"] + " " + _link_title(lk))
            if flat and not any(t in hay for t in flat):
                continue
            if (_link_url(lk), sub["id"]) in [(x[0], x[1]) for x in seen]:
                continue
            seen.append((_link_url(lk), sub["id"], sub["title"], _link_ctx(lk), _link_title(lk)))
    if not seen:
        print("无匹配链接" if flat else "链接库为空")
        return
    print(f"外部链接 {len(seen)} 条:")
    for url, sid, stitle, ctx, atitle in seen:
        disp = atitle or stitle
        print(f"  [{sid}] {disp[:30]:32s} | {ctx[:48]}")
        print(f"      {url[:100]}")


def _resolve_image_target(data, index, target):
    """解析目标 → [(标签, 文件名)] ; 未识别返回 None
    解析优先级: 章/子节ID → 页码-序号 → 纯页码
    (避免子节ID 03-03 被误认为 p3 第3张、章ID 06 被误认为页码6)"""
    ch, sub = _find_sub_by_id(data, target)
    if ch is not None:
        pages = sub["pages"] if sub else ch["pages"]
        out = []
        for p, full, imgs in _range_page_recs(index, pages[0], pages[1]):
            if full:
                out.append((f"p{p} 整页", full))
            for i, e in enumerate(imgs):
                out.append((f"p{p} 第{i+1}张", e["file"]))
        return out
    m = re.fullmatch(r"(\d{1,3})-(\d{1,2}|full)", target)
    if m:
        pno, k = int(m.group(1)), m.group(2)
        rec = index["pages"].get(str(pno), {})
        if k == "full":
            return [(f"p{pno} 整页", rec["full"])] if rec.get("full") else []
        imgs = rec.get("images", [])
        ki = int(k)
        if 1 <= ki <= len(imgs):
            return [(f"p{pno} 第{ki}张", imgs[ki - 1]["file"])]
        return []
    if target.isdigit():
        pno = int(target)
        rec = index["pages"].get(str(pno), {})
        out = []
        if rec.get("full"):
            out.append((f"p{pno} 整页", rec["full"]))
        out.extend((f"p{pno} 第{i+1}张", e["file"]) for i, e in enumerate(rec.get("images", [])))
        return out
    return None


def cmd_images(data, args):
    index = load_index()
    if not index:
        return _index_missing_hint()
    m = index["meta"]
    if not args.target:
        print(f"图片索引: {m['pages_with_images']}/{m['pdf_pages']} 页有图  "
              f"内嵌 {m['embedded_images']} 张  整页渲染 {m['fullpage_renders']} 页  "
              f"体积 {m['images_kb']/1024:.1f} MB")
        print(f"PDF: {m['pdf']}  构建于 {m['built']}")
        print("\n用法: images <子节ID|页码> 列清单; image <页码[-序号]|ID> 取图片绝对路径")
        return
    target = args.target
    ch, sub = _find_sub_by_id(data, target)
    if ch is not None:
        pages = sub["pages"] if sub else ch["pages"]
        label = f"[{sub['id']}] {sub['title'][:30]}" if sub else f"[{ch['id']}] {ch['title'][:30]}"
        recs = list(_range_page_recs(index, pages[0], pages[1]))
        total = sum(len(imgs) + (1 if full else 0) for _p, full, imgs in recs)
        if not recs:
            print(f"{label} p{pages[0]}-p{pages[1]} 范围内无图片")
            return
        print(f"{label}  p{pages[0]}-p{pages[1]}  范围内图片 {total} 张:")
        for p, full, imgs in recs:
            parts = []
            if full:
                parts.append(f"整页:{full}")
            for i, e in enumerate(imgs, 1):
                parts.append(f"{i}:{e['file']}({e['w']}x{e['h']})")
            print(f"  p{p:3d}  " + "  ".join(parts))
        print(f"\n取路径: kb.py image {target} / kb.py image <页码> / kb.py image <页码>-<序号>")
        if load_img_desc():
            print("按内容找图: kb.py search-images <关键词>")
        return
    if target.isdigit():
        pno = int(target)
        rec = index["pages"].get(str(pno))
        if not rec:
            print(f"p{pno} 无图片")
            return
        print(f"p{pno} 图片 {len(rec.get('images', [])) + (1 if rec.get('full') else 0)} 张:")
        if rec.get("full"):
            print(f"  整页渲染  {rec['full']}")
        for i, e in enumerate(rec.get("images", []), 1):
            print(f"  第{i}张  {e['file']}  {e['w']}x{e['h']}  {e['kb']}KB")
        print(f"\n取路径: kb.py image {pno} (全部) / kb.py image {pno}-full (整页) / kb.py image {pno}-2 (第2张)")
        return
    print(f"未识别目标 {target}: 用子节ID(如 09-03)、章ID、页码, 或页码-序号(如 31-2)")


def cmd_image(data, args):
    index = load_index()
    if not index:
        return _index_missing_hint()
    resolved, missing = [], []
    for t in args.targets:
        got = _resolve_image_target(data, index, t)
        if got is None:
            missing.append(f"{t} (未识别: 用页码/页码-序号/子节ID)")
            continue
        if not got:
            missing.append(f"{t} (无图片)")
            continue
        resolved.extend(got)
    seen = set()
    n = 0
    for label, fname in resolved:
        if fname in seen:
            continue
        seen.add(fname)
        path = _img_abs(fname)
        if os.path.exists(path):
            print(f"{path}")
            n += 1
        else:
            missing.append(f"{fname} (文件缺失, 图片本体未随包分发)")
    if n:
        print(f"\n共 {n} 张, 将上述路径交给读图能力即可查看截图内容")
    if missing:
        print("[提示] " + "; ".join(missing))


def cmd_docs(data, args):
    docs_data = load_att_docs()
    if not docs_data:
        print("附件内容数据未构建; 先下载附件原件到 references/attachments/ 再运行:")
        print("  (附件内容数据已随包, 无需构建)")
        return
    m = docs_data["meta"]
    if args.full:
        term = fold(args.full)
        hits = [d for d in docs_data["docs"] if term in fold(d["name"])]
        if not hits:
            print(f"附件名无匹配: {args.full}")
            return
        if len(hits) > 1:
            print(f"匹配到 {len(hits)} 个附件, 请用更长的名称关键词:")
            for d in hits:
                print(f"  - {d['name']}")
            return
        d = hits[0]
        print("=" * 78)
        print(f"📎 {d['name']}  ({d['type']}, {d['size_kb']}KB)")
        if d["sub_ids"]:
            kp = d.get("kb_pages") or []
            kp_txt = (f"p{kp[0]}-p{kp[-1]}") if kp else "无（语雀来源，非 PDF 页码）"
            print(f"归属: {', '.join(d['sub_ids'])}  知识库页码: {kp_txt}")
        print("=" * 78)
        origin = _origin_path(d["name"])
        if d.get("render_files"):
            print(f"[{d.get('note') or '图片型附件'}] 渲染图路径:")
            n_ok = 0
            for rf in d["render_files"]:
                path = os.path.abspath(os.path.join(SCRIPT_DIR, os.pardir, "references",
                                                    "attachments", "img", rf))
                if os.path.exists(path):
                    print(path)
                    n_ok += 1
                else:
                    print(f"{path}  (文件未随包/待重建)")
            if n_ok:
                print("将上述路径交给读图能力即可查看内容")
            else:
                print("渲染图文件均未随包(轻量包); 凭附件名经语雀原件链接获取原件, 或重建图片资产后使用")
            if origin:
                print("本机原件: " + origin)
            return
        if not d.get("lines"):
            note = (d.get("note") or "（该附件无可提取文本）").replace(
                "原件在 references/attachments/ 可直接调用", "原件已移出技能包（见下）")
            print(note)
            if origin:
                print("本机原件: " + origin)
            else:
                url = _att_urls().get(fold(d["name"]))
                if url:
                    print("原件已移出技能包(本机归档), 语雀原件链接: " + url + "  (下载需登录态)")
                else:
                    print("原件已移出技能包(本机归档); 语雀链接用 attachments <关键词> 检索")
            return
        for l in d["lines"]:
            print(f"ap{l['p']:3d} | {l['t']}")
        if origin:
            print(f"\n本机原件: {origin}")
        return
    if not args.terms:
        print(f"附件内容: {m['text_extracted']}/{m['attachments_total']} 个附件文本入库, "
              f"{m['lines_total']} 行 (构建于 {m['built']})")
        for d in docs_data["docs"]:
            n = len(d["lines"]) if d.get("lines") else 0
            mark = " 🖼图片型" if d.get("render_files") else ""
            sub = ", ".join(d["sub_ids"][:3]) + ("…" if len(d["sub_ids"]) > 3 else "")
            print(f"  {n:5d}行  [{sub or '—'}] {d['name'][:44]}{mark}")
        print("\n检索: kb.py docs <关键词>...  全文: kb.py docs --full <附件名关键词>")
        return
    raw = _split_terms(args.terms)
    groups = _build_groups(raw, _load_synonyms())
    mode_or = bool(getattr(args, "or", False))
    results = []
    for d in docs_data["docs"]:
        if not d.get("lines") and not d.get("render_files"):
            continue
        lines = d.get("lines") or []
        lines_f = [fold(l["t"]) for l in lines]
        name_f = fold(d["name"])
        hits = []
        for group in groups:
            idxs_set = set()
            name_hit = False
            for term in group:
                for i, t in enumerate(lines_f):
                    if term in t:
                        idxs_set.add(i)
                if term in name_f:
                    name_hit = True
            hits.append((sorted(idxs_set), name_hit))
        if mode_or:
            ok = any(h[0] or h[1] for h in hits)
        else:
            ok = all(h[0] or h[1] for h in hits)
        if not ok:
            continue
        score = sum(len(h[0]) for h in hits) + sum(5 for h in hits if h[1])
        results.append((score, d, sorted({i for h in hits for i in h[0]})))
    results.sort(key=lambda r: -r[0])
    if not results:
        print(f"附件内容未命中: {' + '.join(args.terms)}")
        print("建议: 换同义词/缩短关键词; 附件名检索用 attachments <关键词>")
        return
    n_limit = args.n or 15
    for score, d, idxs in results[:n_limit]:
        sub = ", ".join(d["sub_ids"][:3]) or "—"
        print(f"📎 {d['name'][:52]}")
        print(f"   ({d['type']}, {len(d.get('lines') or [])}行, 归属 {sub}, 得分{score})")
        if d.get("render_files"):
            print(f"   🖼 图片型附件({d.get('note') or '无文本层'}), 渲染图:")
            for rf in d["render_files"][:3]:
                print("   " + os.path.abspath(os.path.join(SCRIPT_DIR, os.pardir, "references",
                                                           "attachments", "img", rf)))
            if len(d["render_files"]) > 3:
                print(f"   ... 另有 {len(d['render_files']) - 3} 页, 全部路径: kb.py docs --full '{d['name'][:24]}'")
            print()
            continue
        for i in idxs[:3]:
            print(f"   ap{d['lines'][i]['p']:3d} | {d['lines'][i]['t'][:72]}")
        if len(idxs) > 3:
            print(f"   ... 另有 {len(idxs) - 3} 行命中")
        print(f"   全文: kb.py docs --full '{d['name'][:24]}'")
        print()
    if len(results) > n_limit:
        print(f"共 {len(results)} 个附件命中, 已显示前 {n_limit} 个; 调大 -n 查看更多")


def cmd_query(data, args):
    """联合检索: 主库速记 + 附件手册全文一次查全, 分组展示不混排"""
    raw = _split_terms(args.terms)
    groups = _build_groups(raw, _load_synonyms())
    mode_or = bool(getattr(args, "or", False))
    if not groups:
        print("用法: kb.py query <关键词> [关键词...]  (主库+附件+图片语义联合检索)")
        return
    n_limit = args.n or 5
    main_hits = []
    for ch, sub in sub_entries(data):
        if args.ch and not sub["id"].startswith(args.ch):
            continue
        chapter_text = fold(ch["title"]) + "".join(fold(l["t"]) for s in ch["subsections"] for l in s["lines"])
        ok, hits, score = _match_sub(sub, groups, mode_or, chapter_text)
        if ok:
            main_hits.append((score, ch, sub, hits))
    main_hits.sort(key=lambda r: -r[0])
    att_hits = []
    docs_data = load_att_docs()
    if docs_data:
        for d in docs_data["docs"]:
            if not d.get("lines") and not d.get("render_files"):
                continue
            lines_f = [fold(l["t"]) for l in (d.get("lines") or [])]
            name_f = fold(d["name"])
            hs = []
            for group in groups:
                line_idx = set()
                title_hit = False
                for term in group:
                    for i, t in enumerate(lines_f):
                        if term in t:
                            line_idx.add(i)
                    if term in name_f:
                        title_hit = True
                hs.append((sorted(line_idx), title_hit))
            ok = any(h[0] or h[1] for h in hs) if mode_or else all(h[0] or h[1] for h in hs)
            if ok:
                score = sum(len(h[0]) for h in hs) + sum(5 for h in hs if h[1])
                att_hits.append((score, d, sorted({i for h in hs for i in h[0]})))
        att_hits.sort(key=lambda r: -r[0])
    img_hits = []
    desc_data = load_img_desc()
    if desc_data:
        for fname, desc in desc_data.get("descs", {}).items():
            fdesc = fold(str(desc))
            flat_terms = [t for g in groups for t in g]
            checks = [t in fdesc for t in flat_terms]
            ok = any(checks) if mode_or else all(any(t in fdesc for t in g) for g in groups)
            if ok:
                img_hits.append((sum(checks), fname, desc))
        img_hits.sort(key=lambda r: -r[0])
    kw = ' OR '.join(args.terms) if mode_or else ' + '.join(args.terms)
    print(f"联合检索: {kw}  (主库 {len(main_hits)} 节 / 附件 {len(att_hits)} 篇 / 图片语义 {len(img_hits)} 张)")
    print("=" * 78)
    print(f"▸ 主库速记 ({len(main_hits)} 节, 人工提炼要点):")
    if not main_hits:
        print("    0 命中")
    else:
        for score, ch, sub, hits in main_hits[:n_limit]:
            all_hit = sorted({i for h in hits for i in h[0]})
            print(f"  [{sub['id']}] {sub['title'][:30]}  p{sub['pages'][0]}-p{sub['pages'][1]}  命中{len(all_hit)}行")
            for i in all_hit[:2]:
                print(f"      p{sub['lines'][i]['p']:3d} | {sub['lines'][i]['t'][:66]}")
            print(f"      全文: kb.py show {sub['id']}")
        if len(main_hits) > n_limit:
            print(f"  ... 另有 {len(main_hits) - n_limit} 节, kb.py search {' '.join(args.terms)} 查看全部")
    print()
    print(f"▸ 附件手册全文 ({len(att_hits)} 篇):")
    if not att_hits:
        print("    0 命中")
    else:
        for score, d, idxs in att_hits[:n_limit]:
            print(f"  📎 {d['name'][:48]}  ({d['type']})")
            if d.get("render_files"):
                print(f"      图片型附件, {len(d['render_files'])}页渲染图; 全文: kb.py docs --full '{d['name'][:24]}'")
                continue
            for i in idxs[:2]:
                print(f"      ap{d['lines'][i]['p']:3d} | {d['lines'][i]['t'][:66]}")
            print(f"      全文: kb.py docs --full '{d['name'][:24]}'")
        if len(att_hits) > n_limit:
            print(f"  ... 另有 {len(att_hits) - n_limit} 篇, kb.py docs {' '.join(args.terms)} 查看全部")
    print()
    print(f"▸ 图片语义 ({len(img_hits)} 张, 按描述内容找图):")
    if not img_hits:
        print("    0 命中" + ("" if desc_data else " (描述层未构建)"))
    else:
        for _sc, fname, desc in img_hits[:n_limit]:
            print(f"  🖼 {fname}")
            print(f"      {str(desc)[:70]}")
            path = _desc_img_path(fname)
            if path:
                print(f"      {path}")
        if len(img_hits) > n_limit:
            print(f"  ... 另有 {len(img_hits) - n_limit} 张, kb.py search-images {' '.join(args.terms)} 查看全部")
    if not main_hits and not att_hits and not img_hits:
        print("\n建议: 换同义词/缩短关键词; 附件名检索用 attachments <关键词>; 找图用 search-images")


def cmd_search_images(data, args):
    """图片语义检索: 在 AI 生成的图片描述(image_desc.json)中按内容找图"""
    desc_data = load_img_desc()
    if not desc_data:
        print("图片语义描述未构建(image_desc.json 缺失), 其他检索不受影响; 构建流程:")
        print("  1) AI 用读图能力为图片生成一句话描述  2) 描述数据由作者离线流程合入")
        return
    raw = _split_terms(args.terms)
    groups = _build_groups(raw, _load_synonyms())
    mode_or = bool(getattr(args, "or", False))
    hits = []
    for fname, desc in desc_data.get("descs", {}).items():
        fdesc = fold(str(desc))
        if mode_or:
            ok = any(any(t in fdesc for t in g) for g in groups)
        else:
            ok = all(any(t in fdesc for t in g) for g in groups)
        if ok:
            cnt = sum(1 for g in groups for t in g if t in fdesc)
            hits.append((cnt, fname, desc))
    hits.sort(key=lambda r: -r[0])
    if not hits:
        print(f"图片描述未命中: {' '.join(args.terms)}")
        print("建议: 换词(拓扑/界面/截图/配置/命令行); 按位置找图用 images <ID> / image <页码>")
        return
    n_limit = args.n or 10
    print(f"图片语义命中 {len(hits)} 张:")
    missing = []
    for _sc, fname, desc in hits[:n_limit]:
        print(f"  {fname}")
        print(f"    {str(desc)[:74]}")
        path = _desc_img_path(fname)
        if path:
            print(f"    {path}")
        else:
            missing.append(fname)
    if missing:
        print(f"[提示] {len(missing)} 张文件缺失: {', '.join(missing[:3])}" + (" 等" if len(missing) > 3 else ""))
    if len(hits) > n_limit:
        print(f"共 {len(hits)} 张, 已显示前 {n_limit} 张; 调大 -n 查看更多")
    print("\n将路径交给读图能力即可查看; 描述未全量覆盖时建议同时用 images <ID> 按位置补查")


def cmd_stats(data, _args):
    m = data["meta"]
    print(f"知识库: 《{m['title']}》")
    print(f"来源: {m['source']}")
    print(f"构建日期: {m['built']}")
    print(f"章节数: {m['chapters']}   子节: {m['subsections']}   文本行: {m['lines']}")
    print(f"附件文件名引用(唯一): {m['unique_attachments']}")
    n_link = len({_link_url(l) for _c, s in sub_entries(data) for l in s["links"]})
    print(f"外部链接(唯一): {n_link}")
    index = load_index()
    if index:
        m2 = index["meta"]
        print(f"图片资产: {m2['pages_with_images']}/{m2['pdf_pages']} 页有图  "
              f"内嵌 {m2['embedded_images']} 张  整页渲染 {m2['fullpage_renders']} 页  "
              f"{m2['images_kb']/1024:.1f} MB")
    att_idx = load_att_index()
    if att_idx:
        m3 = att_idx["meta"]
        print(f"附件链接: {m3['attachments_matched']}/{m3['uri_links_total']} 对齐语雀原件链接")
    att_docs = load_att_docs()
    if att_docs:
        m4 = att_docs["meta"]
        print(f"附件内容: {m4['text_extracted']}/{m4['attachments_total']} 个附件文本入库  "
              f"{m4['lines_total']} 行")
    img_desc = load_img_desc()
    if img_desc:
        m5 = img_desc.get("meta", {})
        print(f"图片语义: {len(img_desc.get('descs', {}))} 张描述入库  (构建于 {m5.get('built', '?')})")
    print()
    print("说明:")
    for n in m["notes"]:
        print(f"  - {n}")


def main():
    _stdout_utf8()
    if not os.path.exists(DATA_PATH):
        print(f"数据文件缺失: {os.path.abspath(DATA_PATH)}", file=sys.stderr)
        sys.exit(1)
    data = load()
    p = argparse.ArgumentParser(description="勘察设计与交付故障知识库 CLI", add_help=True)
    sub = p.add_subparsers(dest="cmd")

    def sp(names, help_):
        s = sub.add_parser(names[0], aliases=list(names[1:]), help=help_)
        return s

    sp(["toc", "t"], "章节目录树")
    s_ls = sp(["list", "ls"], "列出章/子节")
    s_ls.add_argument("chapter", nargs="?", default=None)
    s_search = sp(["search", "s", "find"], "全文检索")
    s_search.add_argument("terms", nargs="+")
    s_search.add_argument("--or", action="store_true", help="多关键词任一命中(默认AND)")
    s_search.add_argument("-n", type=int, default=15, help="结果上限")
    s_search.add_argument("--ch", default=None, help="限定章ID")
    s_show = sp(["show", "cat", "view"], "显示子节/章全文")
    s_show.add_argument("id")
    s_att = sp(["attachments", "a", "att"], "附件名检索")
    s_att.add_argument("terms", nargs="*", default=[])
    s_ln = sp(["links", "ln"], "外部链接检索")
    s_ln.add_argument("terms", nargs="*", default=[])
    s_imgs = sp(["images", "imgs"], "图片清单(需图片索引)")
    s_imgs.add_argument("target", nargs="?", default=None, help="子节ID/章ID/页码, 缺省打印统计")
    s_img = sp(["image", "img"], "取图片绝对路径")
    s_img.add_argument("targets", nargs="+", help="页码 / 页码-序号 / 页码-full / 子节ID")
    s_docs = sp(["docs", "adoc"], "附件内容检索/全文")
    s_docs.add_argument("terms", nargs="*", default=[], help="检索关键词, 缺省列清单")
    s_docs.add_argument("--or", dest="or", action="store_true", help="多关键词任一命中(默认AND)")
    s_docs.add_argument("-n", type=int, default=15, help="结果上限")
    s_docs.add_argument("--full", default=None, help="按附件名关键词显示单个附件全文")
    s_q = sp(["query", "q"], "联合检索(主库速记+附件手册全文+图片语义)")
    s_q.add_argument("terms", nargs="+")
    s_q.add_argument("--or", action="store_true", help="多关键词任一命中(默认AND)")
    s_q.add_argument("-n", type=int, default=5, help="每组结果上限")
    s_q.add_argument("--ch", default=None, help="限定章ID(仅主库组)")
    s_si = sp(["search-images", "si"], "图片语义检索(按描述内容找图)")
    s_si.add_argument("terms", nargs="+")
    s_si.add_argument("--or", action="store_true", help="多关键词任一命中(默认AND)")
    s_si.add_argument("-n", type=int, default=10, help="结果上限")
    sp(["stats"], "统计信息")

    args = p.parse_args()
    if args.cmd is None:
        p.print_help()
        return
    table = {
        "toc": cmd_toc, "t": cmd_toc, "list": cmd_list, "ls": cmd_list,
        "search": cmd_search, "s": cmd_search, "find": cmd_search,
        "show": cmd_show, "cat": cmd_show, "view": cmd_show,
        "attachments": cmd_attachments, "a": cmd_attachments, "att": cmd_attachments,
        "links": cmd_links, "ln": cmd_links,
        "images": cmd_images, "imgs": cmd_images,
        "image": cmd_image, "img": cmd_image,
        "docs": cmd_docs, "adoc": cmd_docs,
        "query": cmd_query, "q": cmd_query,
        "search-images": cmd_search_images, "si": cmd_search_images,
        "stats": cmd_stats,
    }
    table[args.cmd](data, args)


if __name__ == "__main__":
    main()
