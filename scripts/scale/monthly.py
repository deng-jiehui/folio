"""合并 ClickHouse 示例库同一自然月内的问题和回答，跨月孤立回答不单独成帖。"""

from collections import defaultdict

import pyarrow as pa

BASE = [
    "Id",
    "PostTypeId",
    "Body",
    "OwnerUserId",
    "OwnerDisplayName",
    "ContentLicense",
]
ANSWERS = BASE + ["ParentId", "Score"]
QUESTIONS = BASE + ["Title", "Tags", "CreationDate", "AcceptedAnswerId"]


def questions(table):
    groups = defaultdict(list)
    # 两遍列式读取，每次只保留一个月的回答和一小批问题。
    for batch in table.iter_batches(512, columns=ANSWERS, use_threads=False):
        for row in batch.to_pylist():
            if row["PostTypeId"] == 2 and row["ParentId"]:
                row["UserDisplayName"] = row.pop("OwnerDisplayName")
                # 月度 Parquet 的父 ID 是字符串，问题 ID 是整数。
                row["ParentId"] = int(row["ParentId"])
                groups[row["ParentId"]].append(row)
    for batch in table.iter_batches(512, columns=QUESTIONS, use_threads=False):
        # 源表时间戳是 UTC。以毫秒值读取避免依赖系统时区库。
        col = batch.schema.get_field_index("CreationDate")
        utc = batch.column(col).cast(pa.timestamp("ms"), safe=False)
        batch = batch.set_column(col, "CreationDate", utc)
        for row in batch.to_pylist():
            if row["PostTypeId"] != 1 or not row["CreationDate"]:
                continue
            row["UserDisplayName"] = row.pop("OwnerDisplayName")
            row["CreationDate"] = (
                row["CreationDate"].isoformat(timespec="milliseconds") + "Z"
            )
            tags = (row["Tags"] or "").split("|")
            row["Tags"] = "".join(f"<{tag}>" for tag in tags if tag)
            row["Answers"] = groups.pop(row["Id"], [])
            for item in row["Answers"]:
                item["IsAccepted"] = item["Id"] == row["AcceptedAnswerId"]
            yield row
