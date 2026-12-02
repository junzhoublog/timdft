#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
勘察设计与交付故障知识库 - 数据重建脚本（自包含）

从原始 PDF 重建 references/kb_data.json，内置：
- 中文 PDF 字符修复（康熙部首/部首补充区映射、\\x00 空字符定向修复）
- 代码块行号与 Plain Text 标记清理
- 账号密码脱敏（三层机制，见下）
- 章节锚点切分（17 章/54 子节）+ 附件/链接提取

脱敏机制（本脚本随技能包分发，自身不得包含任何明文凭据）：
1. 内置通用正则规则 REGEX_RULES：按结构特征脱敏（不存任何具体凭据值）
2. 外部精确规则：$TELEAGENT_CONFIG_DIR/sanitization/survey-delivery-fault-kb-rules.json
   （明文映射文件，仅存本机、不入技能包；缺失时仅靠通用规则并发出警告）
3. 构建后凭据残留扫描：发现疑似明文凭据立即报错退出，防止静默泄露

用法:
  python build_kb.py --pdf <原PDF路径>                 # 从 PDF 重建（需 pdfplumber）
  python build_kb.py --pages-json <pages.json路径>     # 复用已有提取产物重建

输出默认写入本技能目录 references/kb_data.json，可用 --out 覆盖。
新发现凭据泄露时，优先补充通用正则；无法模式化的写入上述外部私有规则文件。
"""
import argparse
import json
import os
import re
import sys
import unicodedata
import warnings
from datetime import date

SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
DEFAULT_OUT = os.path.join(SCRIPT_DIR, os.pardir, "references", "kb_data.json")

# ---------- 中文 PDF 字符修复 ----------
# CJK Radicals Supplement (U+2E80-2EFF) 不被 NFKC 转换，需手动映射
RADICAL_MAP = {
    "\u2e9f": "母", "\u2ea0": "民", "\u2ec4": "西", "\u2ec5": "见",
    "\u2ec6": "角", "\u2ed3": "长", "\u2ed4": "门", "\u2ed8": "青",
    "\u2eda": "页", "\u2edb": "风", "\u2edc": "飞", "\u2ee2": "马",
    "\u2ee4": "鬼", "\u2ee8": "麦", "\u2ee9": "黄",
}

# PDF 字体映射缺陷：个别数字被提取为 \x00，按上下文定向修复
NULL_FIX = [
    ("物联网&\x00G定制网", "物联网&5G定制网"),
    ("IPV\x00网络配置案例", "IPV6网络配置案例"),
]

# ---------- 账号密码脱敏（三层机制） ----------
# 层1：内置通用正则规则（随包分发，仅含结构特征，不含任何具体凭据值）
REGEX_RULES = [
    # 盗版 ed2k 下载链（含跨行尾段哈希）
    (r"ed2k://\S+", ""),
    (r"^[0-9A-F]{16,24}\|/$", ""),
    # 远程脚本下载执行链（irm/iwr/curl | iex/sh）
    (r"\b(?:irm|iwr)\s+\S+\s*\|\s*iex\b", ""),
    (r"\bcurl\s+\S+\s*\|\s*(?:ba)?sh\b", ""),
    # 盗版激活引导行
    (r"(破解工具[:：]).*$", r"\1［盗版软件下载与激活内容已按安全合规要求移除］"),
    # 凭据字段：冒号后为明文值 → 替换为脱敏标记（已带［标记的不再二次处理；“登录账号”后的打码手机号保留）
    (r"(初始密码[:：])\s*(?!［)\S+", r"\1 ［已脱敏］"),
    (r"(?<!登录)(账号[:：])(?!［)\S+", r"\1［已脱敏］"),
    (r"(密码[:：])(?!［)\S+", r"\1［已脱敏］"),
    (r"(账号和密码为)\s*(?!［)\S+", r"\1［已脱敏，见原厂开局手册］"),
    # ssh 登录行内的新旧初始口令 token
    (r"(修改初始密码)\s+\S+(\s+\S+)?$", r"\1［初始密码已脱敏］"),
    # 设备配置命令中的口令/密文（H3C simple / 华为 cipher，已带标记不再二次处理）
    (r"(password\s+(?:cipher|simple))\s+(?!［)\S+", r"\1 ［已脱敏］"),
    # 子账号登录串（账号+邮箱+密码）
    (r"子账号登录\s+.*$", r"子账号登录［账号/邮箱/密码已脱敏］"),
    # 客户端企业码
    (r"(客户端企业码)\S*", r"\1［已脱敏］"),
    # 设备 LOID（16 位设备唯一标识）打码保留首尾 4 位
    (r"(设备loid)(\d{4})\d{8}(\d{4})", r"\1\2********\3"),
    # 独行“账号/密码”组合（含特殊符号，排除 URL/注释/代码）
    (r"^(?!https?://)(?![#/\-—:>]).{1,30}/\S*[!@#]\S*$", "［演示账号/密码已脱敏］"),
    # 连续 ≥3 个含特殊符号 token 的凭据串行
    (r"^(?=.*(?:\S*[!@#%]\S*\s+){2,}\S*[!@#%]\S*).{8,80}$", "［演示账密已脱敏］"),
]

# 层2：外部精确规则（明文映射，仅存本机，不入技能包）
EXTERNAL_RULES_REL = "sanitization/survey-delivery-fault-kb-rules.json"


def load_external_rules():
    """从 $TELEAGENT_CONFIG_DIR/sanitization/ 加载私有明文替换规则；
    该文件随技能包分发会泄露凭据，故强制要求位于技能目录之外。"""
    cfg = os.getenv("TELEAGENT_CONFIG_DIR")
    if not cfg:
        print("[WARN] TELEAGENT_CONFIG_DIR 未设置，跳过外部精确脱敏规则", file=sys.stderr)
        return []
    path = os.path.join(cfg, EXTERNAL_RULES_REL.replace("/", os.sep))
    if not os.path.exists(path):
        print(f"[WARN] 外部精确脱敏规则缺失: {path}（仅应用内置通用规则，"
              f"构建后凭据残留扫描若报错需补建该文件）", file=sys.stderr)
        return []
    with open(path, encoding="utf-8") as f:
        data = json.load(f)
    rules = [(r[0], r[1]) for r in data.get("replacements", [])]
    print(f"已加载外部精确脱敏规则: {path}（{len(rules)} 条）")
    return rules


# 层3：凭据残留扫描（fail-loud，发现疑似明文即报错退出）
CREDENTIAL_SCAN_PATTERNS = [
    (r"(?<![\d*])1[3-9]\d{9}(?!\d)", "未打码手机号"),
    (r"ed2k://\|", "盗版下载链接"),
    (r"\b(?:irm|iwr)\s+\S+\s*\|\s*iex\b", "远程脚本执行链"),
    (r"(?:初始)?密码[:：]\s*(?!［)[^\s［]+", "冒号后明文口令"),
    (r"(?<!登录)账号[:：]\s*(?!［|1[3-9]\d{4}\*{4})\S+", "冒号后明文账号"),
    (r"(账号和密码为)\s+(?!［)\S+", "默认账密明文"),
    (r"password\s+(?:cipher|simple)\s+(?!［)\S+", "设备口令/密文明文"),
    (r"子账号登录\s+.*@", "子账号凭据串"),
    (r"设备loid\d{16}", "未打码设备LOID"),
    (r"^(?![#])(?=.*[%@#!&$])[A-Za-z0-9_%@#!&$^]{6,20}$", "疑似孤立凭据 token"),
]


def scan_credentials(text, source=""):
    """扫描文本中的疑似凭据残留，返回 (行号, 标签, 行文本) 列表"""
    findings = []
    for i, line in enumerate(text.split("\n"), 1):
        for pat, label in CREDENTIAL_SCAN_PATTERNS:
            if re.search(pat, line):
                findings.append((i, label, line[:70]))
                break
    return [(f"{source}:{ln}" if source else str(ln), label, txt) for ln, label, txt in findings]


# 通用兑底：独立 11 位手机号打码为前3后4
PHONE_RE = re.compile(r"(?<![\d*])(1[3-9]\d{9})(?!\d)")

# 外部精确规则（main() 启动时加载，sanitize 使用）
_EXT_RULES = []


def sanitize(s: str) -> str:
    # 先精确（外部明文规则，最快最准，仅存本机不入包）
    for bad, good in _EXT_RULES:
        s = s.replace(bad, good)
    # 再通用（内置结构特征正则，随包分发不含任何具体凭据值）
    for pat, rep in REGEX_RULES:
        s = re.sub(pat, rep, s)
    # 最后手机号打码
    s = PHONE_RE.sub(lambda m: m.group(1)[:3] + "****" + m.group(1)[-4:], s)
    return s


def norm(s: str) -> str:
    """仅逐字符转换部首（康熙部首区 NFKC + 部首补充区手动映射），保留原全角标点；
    另修复 PDF 字体映射缺陷（\x00）、执行账密脱敏、去除 •• 标记"""
    out = []
    for ch in s:
        if ch in RADICAL_MAP:
            out.append(RADICAL_MAP[ch])
        elif 0x2F00 <= ord(ch) <= 0x2FDF:
            out.append(unicodedata.normalize("NFKC", ch))
        else:
            out.append(ch)
    s = "".join(out)
    for bad, good in NULL_FIX:
        s = s.replace(bad, good)
    s = sanitize(s)
    s = s.replace("\x00", "")
    s = s.replace("••", "")
    s = s.replace("\u3000", " ")
    s = re.sub(r"[ \t]+$", "", s)
    return s


# ---------- PDF 提取 ----------
def extract_pages(pdf_path):
    try:
        import pdfplumber
    except ImportError:
        sys.exit("需要 pdfplumber：python -m pip install pdfplumber")
    import io

    class NullOut(io.StringIO):
        def write(self, x):
            return len(x)

    _old = sys.stderr
    sys.stderr = NullOut()
    warnings.filterwarnings("ignore")
    try:
        pdf = pdfplumber.open(pdf_path)
        pages = []
        for i, p in enumerate(pdf.pages):
            pages.append({"page": i + 1, "text": p.extract_text() or ""})
    finally:
        sys.stderr = _old
    return pages


# ---------- 章节定义 ----------
CHAPTERS = [
    ("01", "战新业务", []),
    ("02", "云（云电脑、云主机、云专线、云专网）", [
        "云电脑", "本地一城一池云专线"]),
    ("03", "安全（安全大脑、安全猫、sass化产品、安全服", [
        "安全大脑安装", "审计版", "翻墙版", "云堤", "云脉", "魔盾", "应急响应之溯源"]),
    ("04", "物联网&5G定制网", [
        "物联网", "5g定制网", "5G双域快网"]),
    ("05", "绿色照明", []),
    ("06", "视频监控（视联网、传统监控）", [
        "一、视频监控勘查设计", "收编", "平台级联", "魔镜账号", "二、视频监控配置",
        "三、视频监控故障处理", "报障渠道", "附一", "附二", "一些弱电监控问题"]),
    ("07", "视联网各种平台", []),
    ("08", "数字乡村/智慧社区", ["智慧社区门禁"]),
    ("09", "无线网络（家庭有线mesh、AC+AP、FTTR-B）", [
        "一、无线网络勘查设计", "二、无线网络配置", "三、无线网络故障处理"]),
    ("10", "标准ICT高阶网关", [
        "1.在线文档", "2.手册", "3.华为的梳理"]),
    ("11", "家庭有线mesh组网", []),
    ("12", "FTTR-B", [
        "一、直播场景", "二、FTTR-B安装方式", "三、故障案例"]),
    ("13", "有线网络", [
        "一、网络勘察设计", "二、常见网络配置", "三、网络故障处理", "VPN"]),
    ("14", "常见局域网有线网络故障", [
        "网络断网", "二层环路故障如何去排查", "私接小路由器如何去排除",
        "地址冲突和arp攻击", "三层环路(卡顿)"]),
    ("15", "IPV6网络配置案例", [
        "1.pc ipv6相关命令", "2.ipv6光猫3种配置方式", "3.ipv6路由器配置方法"]),
    ("16", "SDWAN", []),
    ("17", "两线业务", []),
]

TITLE_FIX = {
    "安全（安全大脑、安全猫、sass化产品、安全服": "安全（安全大脑、安全猫、SaaS化产品、安全服务）",
    "云（云电脑、云主机、云专线、云专网）": "云（云电脑、云主机、云专线、云专网）",
    "视频监控（视联网、传统监控）": "视频监控（视联网、传统监控）",
    "无线网络（家庭有线mesh、AC+AP、FTTR-B）": "无线网络（家庭有线mesh、AC+AP、FTTR-B）",
    "物联网&5G定制网": "物联网&5G定制网",
    "IPV6网络配置案例": "IPv6 网络配置案例",
    "有线网络": "有线网络（局域网设计/配置/故障处理）",
}


def build(pages, out_path):
    # 构建带页码的行流（跳过目录页）
    raw_lines = []
    for pg in pages:
        if pg["page"] < 2:
            continue
        pageno = pg["page"]
        for ln in (pg["text"] or "").split("\n"):
            t = norm(ln)
            if t == "":
                continue
            if re.fullmatch(r"\d{1,3}", t) and int(t) == pageno:
                continue
            raw_lines.append({"p": pageno, "t": t})

    # 代码块行号清理
    CODE_PREFIX = re.compile(r"^(\d{1,3})\s+(\S.*)$")
    i, cleaned, n_stripped = 0, [], 0
    while i < len(raw_lines):
        m = CODE_PREFIX.match(raw_lines[i]["t"])
        if m and int(m.group(1)) >= 1 and not re.match(r"^\d[\.、\)）]", m.group(2)):
            seq, nums, j = [i], [int(m.group(1))], i + 1
            while j < len(raw_lines):
                m2 = CODE_PREFIX.match(raw_lines[j]["t"])
                if m2 and int(m2.group(1)) >= 1 and int(m2.group(1)) > nums[-1] \
                   and not re.match(r"^\d[\.、\)）]", m2.group(2)):
                    seq.append(j)
                    nums.append(int(m2.group(1)))
                    j += 1
                else:
                    break
            if len(seq) >= 2:
                for idx in seq:
                    cleaned.append({"p": raw_lines[idx]["p"],
                                    "t": CODE_PREFIX.match(raw_lines[idx]["t"]).group(2)})
                    n_stripped += 1
                i = j
                continue
        t = raw_lines[i]["t"]
        if t == "Plain Text":
            i += 1
            continue
        t = re.sub(r"\s*Plain Text\s*$", "", t)
        if not t:
            i += 1
            continue
        cleaned.append(raw_lines[i])
        i += 1
    print(f"行清洗: {len(raw_lines)} 行 → {len(cleaned)} 行（去除代码行号 {n_stripped} 处）")

    # 章起点
    starts = []
    for cid, pat, _subs in CHAPTERS:
        found = -1
        for k in range(len(cleaned)):
            if cleaned[k]["t"] == pat or cleaned[k]["t"].startswith(pat):
                found = k
                break
        if found < 0:
            print(f"[WARN] 章节未找到: {cid} {pat}", file=sys.stderr)
        starts.append((found, cid, pat))

    # 组装
    EXT = r"\.(?:pdf|docx?|pptx?|xlsx?|txt|svg|png|chm|sh|iso|zip|vsdx?)"
    LINK_RE = re.compile(r"https?://\S+")

    def extract_items(lines, kind):
        items = []
        if kind == "att":
            seen = set()
            for lt in [l["t"] for l in lines]:
                if "📎" not in lt:
                    continue
                for p in lt.split("📎")[1:]:  # 只取 📎 之后的段，避免正文命令误判
                    p = p.strip()
                    m = re.match(r"^(.*?" + EXT + r")", p)
                    if m:
                        name = m.group(1).strip()
                        if name not in seen:
                            seen.add(name)
                            items.append(name)
        else:
            seen_urls = set()
            lts = [l["t"] for l in lines]
            for i2, lt in enumerate(lts):
                for m in LINK_RE.finditer(lt):
                    u = m.group(0).rstrip("。，、；）)")
                    if u not in seen_urls:
                        seen_urls.add(u)
                        ctx = lt[:100]
                        if i2 > 0 and not LINK_RE.search(lts[i2 - 1]):
                            ctx = lts[i2 - 1][:50] + " | " + ctx
                        items.append({"u": u, "x": ctx})
        return items

    chapters_out = []
    for ci, (start_idx, cid, pat) in enumerate(starts):
        if start_idx < 0:
            continue
        end_idx = starts[ci + 1][0] if ci + 1 < len(starts) and starts[ci + 1][0] >= 0 else len(cleaned)
        body = cleaned[start_idx:end_idx]
        title = TITLE_FIX.get(pat, pat)

        sub_defs = CHAPTERS[ci][2]
        subs = []
        if sub_defs:
            anchors, cursor = [], start_idx + 1
            for sp in sub_defs:
                hit = -1
                for k in range(cursor, end_idx):
                    if cleaned[k]["t"].startswith(sp):
                        hit = k
                        break
                if hit >= 0:
                    anchors.append((hit, sp))
                    cursor = hit + 1
                else:
                    print(f"[WARN] 子节未命中: {cid} {sp}", file=sys.stderr)
            if anchors:
                head = cleaned[start_idx + 1:anchors[0][0]]
                if head:
                    subs.append({"title": "概览", "lines": head})
                for ai, (hit, _sp) in enumerate(anchors):
                    nxt = anchors[ai + 1][0] if ai + 1 < len(anchors) else end_idx
                    sub_title = cleaned[hit]["t"][:40] + ("…" if len(cleaned[hit]["t"]) > 40 else "")
                    subs.append({"title": sub_title, "lines": cleaned[hit:nxt]})
        if not subs:
            subs.append({"title": "全文", "lines": body})

        sub_entries = []
        for si, sb in enumerate(subs, 1):
            sub_entries.append({
                "id": f"{cid}-{si:02d}",
                "chapter": title,
                "title": sb["title"],
                "pages": [sb["lines"][0]["p"], sb["lines"][-1]["p"]] if sb["lines"] else [0, 0],
                "lines": sb["lines"],
                "attachments": extract_items(sb["lines"], "att"),
                "links": extract_items(sb["lines"], "link"),
            })
        chapters_out.append({
            "id": cid,
            "title": title,
            "pages": [body[0]["p"], body[-1]["p"]] if body else [0, 0],
            "subsections": sub_entries,
        })

    n_sub = sum(len(c["subsections"]) for c in chapters_out)
    n_att = len(set(a for c in chapters_out for s in c["subsections"] for a in s["attachments"]))
    n_line = sum(len(s["lines"]) for c in chapters_out for s in c["subsections"])

    data = {
        "meta": {
            "title": "勘察设计与交付故障知识库",
            "source": "勘察设计与交付故障知识库.pdf（274 页，四川电信装维/政企条线内部资料汇编）",
            "built": str(date.today()),
            "chapters": len(chapters_out),
            "subsections": n_sub,
            "lines": n_line,
            "unique_attachments": n_att,
            "notes": [
                "📎 标注的附件仅保留文件名引用（原 PDF 未内嵌附件文件），需要原文件请从原始语雀知识库或资料共享渠道获取。",
                "原 PDF 约 74 页为纯截图页（拓扑图/配置截图），无文本内容，未收录本知识库。",
                "「常见局域网有线网络故障」章与「有线网络→三、网络故障处理」内容高度重复，系原文结构，检索时会双命中。",
                "所有条目 pages 字段为原 PDF 页码，可据此回溯原文截图。",
                "已脱敏：平台/演示账号密码、设备默认口令、密文、设备 LOID 与个人手机号（打码或替换为［已脱敏］标记）；需原始凭据请查阅内部原始资料。",
                "已移除：盗版软件下载与远程脚本激活类内容（安全合规要求）；检索该主题时告知用户此内容不可提供，建议使用正版软件与官方授权。",
            ],
        },
        "chapters": chapters_out,
    }
    os.makedirs(os.path.dirname(os.path.abspath(out_path)), exist_ok=True)
    with open(out_path, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=1)
    print(f"输出: {os.path.abspath(out_path)}")
    print(f"章节数: {len(chapters_out)}  子节: {n_sub}  行: {n_line}  唯一附件: {n_att}")

    # ---------- 凭据残留扫描（fail-loud） ----------
    leaks = []
    for ch in chapters_out:
        for sub in ch["subsections"]:
            for l in sub["lines"]:
                leaks.extend(scan_credentials(l["t"], f"[{sub['id']} p{l['p']}行]"))
    # 自扫描技能包内文本文件（确保随包分发的文件本身无明文凭据）
    skill_root = os.path.abspath(os.path.join(SCRIPT_DIR, os.pardir))
    for fname in ("scripts/build_kb.py", "scripts/kb.py", "SKILL.md"):
        fpath = os.path.join(skill_root, fname.replace("/", os.sep))
        if os.path.exists(fpath):
            with open(fpath, encoding="utf-8") as fh:
                leaks.extend(scan_credentials(fh.read(), f"包内文件 {fname}"))
    # 附件名与链接中的凭据特征
    for ch in chapters_out:
        for sub in ch["subsections"]:
            blob = "\n".join(sub["attachments"] + [x["u"] if isinstance(x, dict) else str(x) for x in sub["links"]])
            leaks.extend(scan_credentials(blob, f"[{sub['id']} 附件/链接]"))

    if leaks:
        print("\n[ERROR] 凭据残留扫描发现疑似泄露，构建结果不可用：", file=sys.stderr)
        for loc, label, txt in leaks[:30]:
            print(f"  - {loc} [{label}] {txt}", file=sys.stderr)
        print("\n处理方法：无法模式化的凭据写入外部私有规则文件 $TELEAGENT_CONFIG_DIR/"
              f"{EXTERNAL_RULES_REL}（不入技能包）后重新构建。", file=sys.stderr)
        sys.exit(1)
    print("凭据残留扫描：通过（0 疑似泄露）✅")
    return data


def main():
    global _EXT_RULES
    p = argparse.ArgumentParser(description="重建勘察设计与交付故障知识库 kb_data.json")
    p.add_argument("--pdf", help="原始 PDF 路径（需 pdfplumber）")
    p.add_argument("--pages-json", help="已有提取产物 pages.json 路径 [{page,text}]")
    p.add_argument("--out", default=DEFAULT_OUT, help="输出 kb_data.json 路径")
    args = p.parse_args()
    if not args.pdf and not args.pages_json:
        p.error("需指定 --pdf 或 --pages-json 之一")
    _EXT_RULES = load_external_rules()
    if args.pdf:
        pages = extract_pages(args.pdf)
        print(f"PDF 提取完成: {len(pages)} 页")
    else:
        pages = json.load(open(args.pages_json, encoding="utf-8"))
    build(pages, args.out)


if __name__ == "__main__":
    main()
