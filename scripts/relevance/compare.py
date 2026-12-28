"""在上一轮固定题集上采集独立对照样本，并复核两版结果。"""

import argparse
import sys
from pathlib import Path
from statistics import mean

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "assessment"))
from local import BENCH, PROOF, ROOT, inventory, load, save, search, sha

QUESTIONS = ROOT / "bench/relevance"
OUT = PROOF.parent / "relevance"
TRANSFER = QUESTIONS / "transfer.json"


def transfer_metrics(rows):
    if not rows or len({r["id"] for r in rows}) != len(rows):
        raise ValueError("目标缺失或重复")
    ranks = []
    for row in rows:
        items = row["items"]
        if len(items) > 20 or len(items) != len(set(items)):
            raise ValueError("候选过多或重复")
        ranks.append(items.index(row["id"]) + 1 if row["id"] in items else 0)
    return {
        "n": len(rows),
        **{f"hit{k}": sum(0 < r <= k for r in ranks) for k in (1, 5, 20)},
        "mrr20": mean(1 / r if r else 0 for r in ranks),
    }


def transfer(path):
    rows = []
    picks = load(BENCH / "manifest.json")["picks"][::40]
    for item, pick in zip(load(TRANSFER), picks, strict=True):
        if any(item[key] != pick[key] for key in ["id", "shard"]):
            raise ValueError("核对原抽样清单失败")
        results = search(item["q"])["items"]
        rows.append({"id": item["id"], "items": [r["id"] for r in results]})
    result = transfer_metrics(rows)
    save(path, {**inventory(), "sha": sha(TRANSFER), "results": result, "rows": rows})
    print(result)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["transfer"])
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    if args.action == "transfer":
        transfer(args.output)


if __name__ == "__main__":
    main()
