"""合并知识库附件全文分片为单文件（兼容 backend/kb 六文件 embed）。

用法: python merge_kb_docs.py <母本references目录> <输出单文件路径>
part1 携带 meta + 首批 docs，part2/part3 仅 docs；无分片时若存在单文件则原样紧凑化。
"""
import json
import os
import sys


def main() -> int:
    ref, out = sys.argv[1], sys.argv[2]
    merged = None
    docs = []
    for i in (1, 2, 3):
        p = os.path.join(ref, f"attachments_docs_part{i}.json")
        if not os.path.exists(p):
            continue
        with open(p, encoding="utf-8") as f:
            d = json.load(f)
        if merged is None:
            merged = {k: v for k, v in d.items() if k != "docs"}
        docs.extend(d.get("docs", []))
    if merged is None:
        single = os.path.join(ref, "attachments_docs.json")
        if not os.path.exists(single):
            print("no attachment docs in master", file=sys.stderr)
            return 1
        with open(single, encoding="utf-8") as f:
            merged = json.load(f)
        docs = merged.get("docs", [])
    merged["docs"] = docs
    with open(out, "w", encoding="utf-8") as f:
        json.dump(merged, f, ensure_ascii=False, separators=(",", ":"))
    print("merged", len(docs))
    return 0


if __name__ == "__main__":
    sys.exit(main())
