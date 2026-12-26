"""仅监听回环地址的 BGE 向量服务，不记录请求内容。"""
import argparse
import json
import os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import BoundedSemaphore

import numpy as np
import onnxruntime as ort
from tokenizers import Tokenizer


class Encoder:
    def __init__(self, folder: Path):
        self.tokenizer = Tokenizer.from_file(str(folder / "tokenizer.json"))
        self.tokenizer.enable_truncation(max_length=512)
        options = ort.SessionOptions()
        options.intra_op_num_threads = 2
        options.inter_op_num_threads = 1
        options.log_severity_level = 3
        self.session = ort.InferenceSession(
            str(folder / "model.onnx"), options,
            providers=["CPUExecutionProvider"],
        )

    def encode(self, text, query=False):
        if not isinstance(text, str) or not text.strip() or len(text) > 1024:
            raise ValueError("输入无效")
        if query:
            text = "为这个句子生成表示以用于检索相关文章：" + text
        encoded = self.tokenizer.encode(text)
        data = {
            "input_ids": np.asarray([encoded.ids], dtype=np.int64),
            "token_type_ids": np.asarray([encoded.type_ids], dtype=np.int64),
            "attention_mask": np.asarray(
                [encoded.attention_mask], dtype=np.int64
            ),
        }
        vector = self.session.run(None, data)[0][0, 0]
        return (vector / np.linalg.norm(vector)).tolist()


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    slots = BoundedSemaphore(6)
    encoder: Encoder

    def setup(self):
        super().setup()
        self.connection.settimeout(5)

    def log_message(self, fmt, *args):
        pass

    def reply(self, status, obj):
        payload = json.dumps(obj, allow_nan=False).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Cache-Control", "no-store")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def do_GET(self):
        self.reply(200 if self.path == "/health" else 404, {})

    def do_POST(self):
        if (self.path != "/embed" or self.headers.get("Origin")
                or self.headers.get_content_type() != "application/json"):
            self.close_connection = True
            self.reply(403, {})
            return
        if not self.slots.acquire(blocking=False):
            self.close_connection = True
            self.reply(429, {})
            return
        try:
            length = int(self.headers.get("Content-Length", 0))
            if not 0 < length <= 16384:
                raise ValueError
            data = json.loads(self.rfile.read(length))
            if not isinstance(data, dict):
                raise ValueError
            vector = self.encoder.encode(
                data.get("input"), data.get("query") is True
            )
            self.reply(200, {"vector": vector})
        except (ValueError, TypeError):
            self.close_connection = True
            self.reply(400, {})
        except OSError:
            self.close_connection = True
        except Exception:
            self.close_connection = True
            self.reply(503, {})
        finally:
            self.slots.release()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dir", type=Path, default=os.getenv("XNS_BGE_DIR"))
    parser.add_argument("--port", type=int, default=18451)
    args = parser.parse_args()
    if not args.dir:
        parser.error("请使用 --dir 指定模型目录")
    Handler.encoder = Encoder(args.dir)
    with ThreadingHTTPServer(("127.0.0.1", args.port), Handler) as server:
        print(f"BGE listening on 127.0.0.1:{args.port}", flush=True)
        server.serve_forever()


if __name__ == "__main__":
    main()
