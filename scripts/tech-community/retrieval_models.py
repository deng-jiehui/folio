"""校验本地检索模型。只有明确使用 fetch 才从固定的公开版本下载缺少的文件。"""

import argparse
import subprocess
from pathlib import Path

from cross_encoder import RANK_MODEL, RANK_TOKENIZER
from multilingual import MODEL, MODEL_SHA, TOKENIZER, TOKENIZER_SHA, verify

BASE = Path(__file__).resolve().parents[2] / "tmp"
EMBED = (
    "https://huggingface.co/intfloat/multilingual-e5-small/resolve/"
    "614241f622f53c4eeff9890bdc4f31cfecc418b3/"
)
RANKER = (
    "https://huggingface.co/cross-encoder/mmarco-mMiniLMv2-L12-H384-v1/resolve/"
    "1427fd652930e4ba29e8149678df786c240d8825/"
)


def checked(path: Path, url: str, checksum: str, fetch: bool):
    if fetch and not path.exists():
        path.parent.mkdir(parents=True, exist_ok=True)
        temp = path.with_suffix(path.suffix + ".partial")
        subprocess.run(
            [
                "curl",
                "-fSL",
                "--proto",
                "=https",
                "--proto-redir",
                "=https",
                "--retry",
                "3",
                "--connect-timeout",
                "20",
                "--max-time",
                "900",
                "-C",
                "-",
                "-o",
                str(temp),
                url,
            ],
            check=True,
        )
        verify(temp, checksum)
        temp.rename(path)
    verify(path, checksum)


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("action", choices=["check", "fetch"])
    cli.add_argument("--e5", type=Path, default=BASE / "multilingual-e5")
    cli.add_argument("--cross", type=Path, default=BASE / "multilingual-reranker")
    args = cli.parse_args()
    for folder, repo, weights, vocab in (
        (args.e5, EMBED, MODEL_SHA, TOKENIZER_SHA),
        (args.cross, RANKER, RANK_MODEL, RANK_TOKENIZER),
    ):
        for name, url, fingerprint in (
            (MODEL, repo + "onnx/" + MODEL, weights),
            (TOKENIZER, repo + TOKENIZER, vocab),
        ):
            checked(folder / name, url, fingerprint, args.action == "fetch")
            print("SHA256 通过", name, fingerprint)


if __name__ == "__main__":
    main()
