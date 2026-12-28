"""只在核对过内容并登记摘要之后，才离线编译和隔离运行三轮对话里的 Go 示例。"""

import argparse
import re
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "assessment"))

import proofs
from compare import BENCH, ROOT, load, save, sha
from scores import require


def run(proof, review):
    capture = proof / "example.json"
    data = load(capture)
    spec = load(BENCH / "example.json")
    require(
        data["mode"] == "example" and data["questions"] == sha(BENCH / "example.json"),
        "示例题发生变化",
    )
    prompts = [r["prompt"] for r in data["rows"]]
    require(len(prompts) == 3 and prompts == spec[0]["prompts"], "追问发生变化")
    records = []
    with tempfile.TemporaryDirectory(dir=ROOT / "tmp") as folder:
        for i, row in enumerate(data["rows"][1:], 2):
            record = {"key": row["key"]}
            require(row["key"] == f"user-go.{i}", "示例编号不符")
            if row["event"] != "done" or row["code"] != "ok":
                record["status"] = "unfinished"
            elif not re.search(
                r"^```go\n(.*?)^```", row["text"], re.MULTILINE | re.DOTALL
            ):
                record["status"] = "missing"
            elif row["key"] not in load(review):
                record["status"] = "unreviewed"
            else:
                source = proofs.reviewed(row, review=review)
                record["sha"] = sha(source)
                try:
                    record.update(proofs.example(row, Path(folder), review=review))
                    record["status"] = "ran"
                except (OSError, subprocess.SubprocessError) as exc:
                    record["status"] = type(exc).__name__
            records.append(record)
    return {
        "capture": sha(capture),
        "review": sha(review),
        "image": proofs.IMAGE,
        "rows": records,
    }


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path)
    parser.add_argument("review", type=Path)
    args = parser.parse_args()
    result = run(args.directory, args.review)
    save(args.directory / "examples.json", result)
    print([row["status"] for row in result["rows"]])
