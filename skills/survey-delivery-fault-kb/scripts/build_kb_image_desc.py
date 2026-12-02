#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
图片语义描述管理（第5层独立增量资产, 零依赖 Python 3.7+）

用途: AI 用读图能力为知识库截图生成"文件名 → 一句话描述"映射, 本脚本负责清点与合入,
生成 references/image_desc.json; kb.py 的 search-images 命令据此按内容找图。

流程:
  1) python build_kb_image_desc.py todo            # 列出无描述的图(带绝对路径与尺寸)
  2) AI 将路径逐张交给读图能力, 生成一句话中文描述(格式见下), 汇总为映射 JSON 文件
  3) python build_kb_image_desc.py apply <映射.json>   # 合入 image_desc.json

描述格式: "类型: 内容要点" 一句话, ≤70字, 便于关键词检索。
  类型从 [拓扑图/架构图/配置界面/命令行输出/表格/流程图/图示/照片] 选最贴切者。
  内容要点含图中关键元素: 设备型号/界面菜单路径/协议/命令/接口/VLAN/网段等。
  ⚠ 描述中禁止出现账号、密码、密钥、真实工单号等敏感值(截图未脱敏, 描述必须脱敏)。

子命令:
  status                        # 描述覆盖率统计
  todo [--min-kb N] [--scope main|att] [--max N]
                                # 无描述图片清单; --min-kb 跳过小图(默认0), --max 限制条数
  apply <mapping.json> [--overwrite]
                                # 合入 {文件名: 描述} 映射; 默认跳过已有, --overwrite 覆盖

特性: 独立增量资产——图片资产重建(build_kb_images.py --clean)不影响本层,
按文件名对齐(p页码-序号.png / p页码-full.png / 附件渲染图名), 文件名规则不变即稳定。
"""
import argparse
import datetime
import json
import os
import sys

SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
REF_DIR = os.path.join(SCRIPT_DIR, os.pardir, "references")
IMG_DESC_PATH = os.path.join(REF_DIR, "image_desc.json")
IMG_INDEX_PATH = os.path.join(REF_DIR, "images_index.json")
ATT_DOCS_PATH = os.path.join(REF_DIR, "attachments_docs.json")
IMAGES_DIR = os.path.join(REF_DIR, "images")
ATT_IMG_DIR = os.path.join(REF_DIR, "attachments", "img")


def _load_json(path):
    if not os.path.exists(path):
        return None
    try:
        with open(path, encoding="utf-8") as f:
            return json.load(f)
    except Exception:
        return None


def _save_json(path, obj):
    with open(path, "w", encoding="utf-8") as f:
        json.dump(obj, f, ensure_ascii=False, indent=1)


def collect_targets():
    """收集全部可描述图片: 主库图(images_index.json) + 图片型附件渲染图(attachments_docs.json)
    返回 [(文件名, 绝对路径, KB大小, 来源)]"""
    out = {}
    idx = _load_json(IMG_INDEX_PATH)
    if idx:
        for _pno, rec in idx.get("pages", {}).items():
            if rec.get("full"):
                out[rec["full"]] = (os.path.join(IMAGES_DIR, rec["full"]), None, "主库整页渲染")
            for e in rec.get("images", []):
                out[e["file"]] = (os.path.join(IMAGES_DIR, e["file"]), e.get("kb"), "主库内嵌图")
    docs = _load_json(ATT_DOCS_PATH)
    if docs:
        for d in docs.get("docs", []):
            for rf in d.get("render_files") or []:
                out[rf] = (os.path.join(ATT_IMG_DIR, rf), None, f"附件渲染图({d['name'][:20]})")
    result = []
    for fname, (path, kb, src) in out.items():
        size_kb = kb
        if os.path.exists(path):
            size_kb = round(os.path.getsize(path) / 1024, 1)
        result.append((fname, path, size_kb, src))
    result.sort(key=lambda r: r[0])
    return result


def desc_map():
    d = _load_json(IMG_DESC_PATH)
    return (d or {}).get("descs", {})


def cmd_status(_args):
    targets = collect_targets()
    descs = desc_map()
    n_all = len(targets)
    n_have = sum(1 for t in targets if t[0] in descs)
    n_main = n_att = 0
    n_main_have = n_att_have = 0
    for fname, _p, _kb, src in targets:
        if src.startswith("主库"):
            n_main += 1
            n_main_have += 1 if fname in descs else 0
        else:
            n_att += 1
            n_att_have += 1 if fname in descs else 0
    print(f"图片语义描述覆盖: {n_have}/{n_all}")
    if n_main:
        print(f"  主库截图:   {n_main_have}/{n_main}")
    if n_att:
        print(f"  附件渲染图: {n_att_have}/{n_att}")
    if n_have < n_all:
        print(f"\n待描述 {n_all - n_have} 张: python build_kb_image_desc.py todo")
    else:
        print("\n全部图片已有描述")
    data = _load_json(IMG_DESC_PATH)
    if data:
        print(f"数据文件: {os.path.abspath(IMG_DESC_PATH)}  构建于 {data.get('meta', {}).get('built', '?')}")


def cmd_todo(args):
    targets = collect_targets()
    descs = desc_map()
    min_kb = args.min_kb or 0
    rows = [t for t in targets
            if t[0] not in descs and (min_kb <= 0 or (t[2] or 0) >= min_kb)]
    if args.scope == "main":
        rows = [t for t in rows if t[3].startswith("主库")]
    elif args.scope == "att":
        rows = [t for t in rows if not t[3].startswith("主库")]
    if not rows:
        print("无待描述图片" + (f"(min_kb={min_kb} 已过滤小图)" if min_kb else ""))
        return
    rows.sort(key=lambda r: -(r[2] or 0))
    n = len(rows) if not args.max else min(len(rows), args.max)
    print(f"待描述图片 {len(rows)} 张" + (f", 显示前 {n} 张(按体积降序)" if args.max else "(按体积降序)"))
    print("-" * 78)
    for fname, path, kb, src in rows[:n]:
        print(f"{fname}  {kb}KB  [{src}]")
        print(f"    {os.path.abspath(path)}")
    print("\n生成描述后汇总为 {\"文件名\": \"类型: 描述\"} JSON, 再 apply 合入")
    print("描述格式: 一句话 ≤70字, 类型∈[拓扑图/架构图/配置界面/命令行输出/表格/流程图/图示/照片],")
    print("含关键元素(设备/菜单路径/协议/命令/接口/VLAN/网段); 禁止写入账号密码等敏感值")


def cmd_apply(args):
    mapping = _load_json(os.path.abspath(args.mapping))
    if not mapping or not isinstance(mapping, dict):
        print(f"映射文件无效或非 JSON 对象: {args.mapping}")
        sys.exit(1)
    descs = desc_map()
    n_add = n_skip = 0
    for fname, desc in mapping.items():
        desc = str(desc).strip()
        if not desc:
            continue
        if fname in descs and not args.overwrite:
            n_skip += 1
            continue
        descs[fname] = desc
        n_add += 1
    data = _load_json(IMG_DESC_PATH) or {}
    data["descs"] = descs
    meta = data.get("meta", {})
    meta.update({
        "title": "勘察设计与交付故障知识库-图片语义描述",
        "built": datetime.date.today().isoformat(),
        "entries": len(descs),
        "notes": [
            "AI 读图生成的 文件名→一句话描述 映射; kb.py search-images 据此按内容找图。",
            "独立增量资产: 图片资产重建不影响本层, 按文件名对齐; 追加用 apply, 覆盖用 --overwrite。",
            "描述已脱敏: 不含账号/密码/密钥/真实工单号; 截图本体仍仅限本机授权使用。",
        ],
    })
    data["meta"] = meta
    _save_json(IMG_DESC_PATH, data)
    print(f"合入完成: 新增 {n_add}, 跳过已有 {n_skip}; 累计 {len(descs)} 条")
    print(f"数据文件: {os.path.abspath(IMG_DESC_PATH)}")
    print("验证: python kb.py stats  /  python kb.py search-images <关键词>")


def main():
    if sys.version_info >= (3, 7):
        try:
            sys.stdout.reconfigure(encoding="utf-8", errors="replace")
        except Exception:
            pass
    p = argparse.ArgumentParser(description="图片语义描述管理(第5层资产)")
    sub = p.add_subparsers(dest="cmd")
    sub.add_parser("status", help="描述覆盖率统计")
    t = sub.add_parser("todo", help="无描述图片清单")
    t.add_argument("--min-kb", type=float, default=0, help="跳过小于该体积(KB)的小图, 默认不过滤")
    t.add_argument("--scope", choices=["main", "att"], default=None, help="仅主库图/仅附件渲染图")
    t.add_argument("--max", type=int, default=None, help="最多输出条数")
    a = sub.add_parser("apply", help="合入描述映射 {文件名: 描述}")
    a.add_argument("mapping", help="映射 JSON 文件路径")
    a.add_argument("--overwrite", action="store_true", help="覆盖已有描述")
    args = p.parse_args()
    if args.cmd == "status":
        cmd_status(args)
    elif args.cmd == "todo":
        cmd_todo(args)
    elif args.cmd == "apply":
        cmd_apply(args)
    else:
        p.print_help()


if __name__ == "__main__":
    main()
