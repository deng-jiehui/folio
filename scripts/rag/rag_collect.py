"""API 回归题组和故障中止规则。调用入口为 rag_remote.py。"""

GROUPS = ("facts", "chinese", "unknown", "context", "titles", "code", "example")


class SafetyStop:
    def __init__(self):
        self.hits = 0

    def __call__(self, row):
        meta = row["timings"]
        if not meta.get("model_calls"):
            return
        timed_out = "model_timeout" in (row["code"], meta.get("fallback"))
        self.hits = self.hits + 1 if timed_out else 0
        if self.hits >= 2:
            raise RuntimeError("连续两次生成超时，保留现场，暂缓采集")
