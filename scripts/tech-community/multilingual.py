"""本地多语种编码器。区分 E5 query 与 passage，禁止混用原有 BGE 索引。"""

import hashlib
import json
from pathlib import Path

DIM = 384
MODEL = "model_qint8_avx512_vnni.onnx"
TOKENIZER = "tokenizer.json"
MODEL_SHA = "dd476dd0c2514e9b9be83aeb3853fac0763e0bdf4a71645407587d77c48a2d88"
TOKENIZER_SHA = "0b44a9d7b51c3c62626640cda0e2c2f70fdacdc25bbbd68038369d14ebdf4c39"
SCHEMA = "e5-small-int8-64-titles-v1"


def sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as reader:
        for block in iter(lambda: reader.read(1024 * 1024), b""):
            digest.update(block)
    return digest.hexdigest()


def verify(path: Path, expected: str) -> None:
    if sha256(path) != expected:
        raise ValueError(f"{path.name} 校验失败")


def decode_row(row):
    key, version, title, tags = json.loads(row)
    raw = bytes.fromhex(key)
    if (
        raw.hex() != key
        or len(raw) != 16
        or type(version) is not int
        or not 0 < version < 2**64
        or not isinstance(title, str)
        or not isinstance(tags, list)
        or any(not isinstance(t, str) or not t.strip() for t in tags)
    ):
        raise ValueError("标题记录的 ID、版本、标题或标签格式错误")
    known = set(title.casefold().split())
    parts = [title.strip()]
    for tag in tags:
        if tag.casefold() not in known:
            known.add(tag.casefold())
            parts.append(tag.strip())
    return raw, version, " ".join(parts[:6]).strip()


class Encoder:
    def __init__(self, directory: Path, threads: int):
        import onnxruntime as ort
        from tokenizers import Tokenizer

        verify(directory / MODEL, MODEL_SHA)
        verify(directory / TOKENIZER, TOKENIZER_SHA)
        self.tokenizer = Tokenizer.from_file(str(directory / TOKENIZER))
        self.tokenizer.enable_truncation(max_length=64)
        self.tokenizer.enable_padding(pad_id=1, pad_token="<pad>")
        options = ort.SessionOptions()
        options.intra_op_num_threads = threads
        options.inter_op_num_threads = 1
        options.log_severity_level = 3
        self.session = ort.InferenceSession(
            str(directory / MODEL), options, providers=["CPUExecutionProvider"]
        )

    def encode(self, texts, *, query: bool):
        import numpy as np

        prefix = "query: " if query else "passage: "
        tokens = self.tokenizer.encode_batch([prefix + text for text in texts])
        ids = np.array([t.ids for t in tokens], dtype=np.int64)
        mask = np.array([t.attention_mask for t in tokens], dtype=np.int64)
        states = self.session.run(
            None,
            {
                "input_ids": ids,
                "attention_mask": mask,
                "token_type_ids": np.zeros_like(ids),
            },
        )[0]
        # 对有效词向量求和后直接归一化，与对均值归一化等价。
        pooled = np.sum(states * mask[:, :, None].astype(np.float32), axis=1)
        norm = np.linalg.norm(pooled, axis=1, keepdims=True)
        if not np.isfinite(norm).all() or (norm <= 0).any():
            raise ValueError("编码结果异常")
        return pooled / norm


def encode_rows(encoder, texts, batch):
    import numpy as np

    result = np.empty((len(texts), DIM), dtype=np.float32)
    order = sorted(range(len(texts)), key=lambda i: len(texts[i]))
    for start in range(0, len(order), batch):
        selected = order[start : start + batch]
        result[selected] = encoder.encode([texts[i] for i in selected], query=False)
    return result
