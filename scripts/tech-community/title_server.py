"""本机跨语言检索。仅接收问题、候选编号及经筛选的短段，禁止记录请求内容。"""

import argparse
import json
import re
import sys
import uuid
from http.server import ThreadingHTTPServer
from pathlib import Path
from threading import BoundedSemaphore

if __name__ == "__main__":
    sys.path.insert(0, str(Path(__file__).resolve().parent))

from cross_encoder import CrossEncoder, combined, domain, enrich, merge, topical
from embedding import Handler as LocalHandler
from title_index import TitleIndex


def validate(text, hint, hits):
    if (
        not isinstance(text, str)
        or not 0 < len(text.strip()) <= 802
        or not isinstance(hint, str)
        or len(hint) > 240
        or not isinstance(hits, list)
        or len(hits) > 32
    ):
        raise ValueError("输入超出限制")
    for hit in hits:
        if (
            not isinstance(hit, dict)
            or not isinstance(hit.get("id"), str)
            or str(uuid.UUID(hit["id"])) != hit["id"]
            or type(hit.get("revision")) is not int
            or not 0 < hit["revision"] < 2**64
        ):
            raise ValueError("无效版本号")


class Reranker:
    def __init__(self, index, cross):
        self.index = index
        self.cross = cross

    def rank(self, text, hint, texts, *, fast=False):
        if not isinstance(hint, str) or len(hint) > 240:
            raise ValueError("术语过长")
        raw = self.cross.rank(text, texts)
        english = enrich(text, hint)
        if not english or english == text:
            return raw
        # 中文原段直接使用原问题，避免在英文提示与中文原文之间反向错配。
        # 只有确实需要另一种语言的段落才付出第二次联合编码成本。
        extra = [
            i
            for i, s in enumerate(texts)
            if not fast
            or not re.search(r"[\u4e00-\u9fff]", text)
            or len(re.findall(r"[\u4e00-\u9fff]", s)) < 6
        ]
        scores = list(raw)
        if extra:
            localized = self.cross.rank(english, [texts[i] for i in extra])
            for i, score in zip(extra, localized, strict=True):
                scores[i] = 0.35 * raw[i] + 0.65 * score
        return scores

    def related(self, text, hint, hits, *, fast=False):
        validate(text, hint, hits)
        hint = enrich(text, hint)
        # 一批内仍分别编码问题和提示，不把两者拼成一个查询。
        if fast:
            views = self.index.related_many([text, hint] if hint else [text])
            direct = views[0]
        else:
            direct = self.index.related(text)
        # 两路分别编码，防止术语补充淹没问句中的限定条件或否定词。
        if hint:
            extra = views[1] if fast else self.index.related(hint)
            joint = merge(direct, extra)
            dense = [{"id": n.key[0], "revision": n.key[1]} for n in joint[:48]]
        else:
            dense = direct
        # 两路先按倒数名次融合，再对头部做联合编码。旧客户端保留原预算。
        neighbors = merge(hits, dense)[: 24 if fast else 48]
        titles = self.index.read_titles([n.key for n in neighbors])
        available = [
            (n, title) for n, title in zip(neighbors, titles, strict=True) if title
        ]
        if not available:
            return []
        candidates = [title for _, title in available]
        scores = self.cross.rank(text, candidates)
        translated = self.cross.rank(hint, candidates) if hint else scores
        tech = domain(hint)
        ranked = []
        for (neighbor, title), raw, second in zip(
            available, scores, translated, strict=True
        ):
            # 仅由向量补充的文档必须有正面相关信号。关键词原有顺序是独立证据。
            same = topical(tech, title)
            score = combined(neighbor, raw, second, same)
            if score < -4 or (not neighbor.keyword and max(raw, second) < -3):
                continue
            key, version = neighbor.key
            ranked.append({"id": key, "revision": version, "score": round(score, 4)})
        return sorted(ranked, key=lambda row: (-row["score"], row["id"]))[:24]


class Handler(LocalHandler):
    slots = BoundedSemaphore(3)
    service: Reranker

    def do_GET(self):
        index = self.service.index
        if self.path != "/health":
            self.reply(404, {})
        else:
            self.reply(200, {"count": index.count, "version": index.version})

    def do_POST(self):
        if (
            self.path not in ("/rank", "/related")
            or self.headers.get("Origin")
            or self.headers.get_content_type() != "application/json"
            or self.headers.get("Transfer-Encoding")
        ):
            self.close_connection = True
            self.reply(403, {})
            return
        if not self.slots.acquire(blocking=False):
            self.close_connection = True
            self.reply(429, {})
            return
        try:
            length = int(self.headers.get("Content-Length", 0))
            if not 0 < length <= 128 * 1024:
                raise ValueError("无效长度")
            data = json.loads(self.rfile.read(length))
            if not isinstance(data, dict):
                raise TypeError("无效请求")
            query = data.get("input")
            if self.path == "/related":
                results = self.service.related(
                    query,
                    data.get("hint", ""),
                    data.get("hits", []),
                    fast=data.get("fast") is True,
                )
                self.reply(200, {"hits": results})
            else:
                self.reply(
                    200,
                    {
                        "scores": self.service.rank(
                            query,
                            data.get("hint", ""),
                            data.get("texts"),
                            fast=data.get("fast") is True,
                        )
                    },
                )
        except (ValueError, TypeError):
            self.close_connection = True
            self.reply(400, {})
        except OSError:
            self.close_connection = True
        except Exception as error:  # noqa: BLE001
            # 原生推理库的异常可能带有请求内容，服务边界仅报告类型，允许应用降级。
            print(f"本机重排异常 {type(error).__name__}", file=sys.stderr, flush=True)
            self.close_connection = True
            self.reply(503, {})
        finally:
            self.slots.release()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--index", required=True, type=Path)
    parser.add_argument("--e5", required=True, type=Path)
    parser.add_argument("--cross", required=True, type=Path)
    parser.add_argument("--port", type=int, default=18452)
    args = parser.parse_args()
    index = TitleIndex(args.index, args.e5)
    Handler.service = Reranker(index, CrossEncoder(args.cross))
    with ThreadingHTTPServer(("127.0.0.1", args.port), Handler) as server:
        print(f"标题服务就绪，共 {index.count} 条，端口 {args.port}", flush=True)
        server.serve_forever()


if __name__ == "__main__":
    main()
