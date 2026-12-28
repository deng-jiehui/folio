"""以当前保留的 API 三轮记录重建第五册 Markdown。"""

from layout import BOOKS, OUT, proof, release_id


def markdown():
    fingerprint = release_id(BOOKS[4])["sha256"][:12]
    session = proof("rag/after/example.json")["rows"]
    if len(session) != 3 or any(
        r["code"] != "ok" or r["timings"]["model_calls"] != 1 for r in session
    ):
        raise ValueError("三轮 API 证据不完整")
    first, second, third = session
    lines = [
        "# 多轮问答实测",
        "",
        "[第三册](03-部署与实测.md) · [第六册](06-大规模搜索实测.md) · [目录](../README.md) · "
        f"[API 实测版本 `{fingerprint}`](../evidence/rag-version.json)",
        "",
        f"在实验站搜索 `{first['prompt']}`，接着问「{second['prompt']}」最后追问「{third['prompt']}」",
        "",
        "| 轮次 | 服务端首段（秒） | 服务端结束（秒） |",
        "| --- | ---: | ---: |",
    ]
    for i, row in enumerate(session, 1):
        stat = row["timings"]
        lines.append(
            f"| {i} | {stat['first_ms'] / 1000:.2f} | {stat['total_ms'] / 1000:.2f} |"
        )
    lines.extend(
        [
            "",
            "这里计时至服务端首次发送原文或生成片段。首段可能是引文，不能替代客户端看到第一段生成正文的时间。",
            "",
            "[首问和两次追问](../CHAT.md)记录了同一个服务、同一段对话中的三个回答。"
            "第二轮给出通道通信，第三轮保留通道并引入定时器。先运行原程序，再单独验证延迟分支。"
            "完整回答、引文和测试输出见[原始会话](../evidence/rag/after/example.json)、"
            "[隔离执行](../evidence/rag/after/examples.json)和[超时实验](../evidence/rag/checks/timeout.json)。",
            "",
            "另有十组每组三轮的问题，分别改变列表内容、文件名、端口、统计条件和排序规则。"
            "每轮核对目标和与前文是否冲突，同一组全部过关才计作完整。"
            "见[对应记录](../evidence/rag/after/context.json)和[逐题评分](../../../bench/rag/after/judgments.json)。",
            "",
            "复验需要独立数据卷和授权 API。接入配置、指标分母及限制见[实验指南](../RAG_RUN.md)。",
            "",
        ]
    )
    return "\n".join(lines)


def dialogue():
    path = OUT / BOOKS[4]
    path.write_text(markdown(), encoding="utf-8", newline="\n")


if __name__ == "__main__":
    dialogue()
