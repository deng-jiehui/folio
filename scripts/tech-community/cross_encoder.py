"""将同一个问题与候选文本联合编码。分数只用于本轮排序，不解释为正确概率。"""

import re
from dataclasses import dataclass
from pathlib import Path

from multilingual import MODEL, TOKENIZER, verify

RANK_MODEL = "1825907d6c1a9001ff78124780bbde20a614a8c3df3b63409cf3c72c6fe5c8b4"
RANK_TOKENIZER = "62c24cdc13d4c9952d63718d6c9fa4c287974249e16b7ade6d5a85e7bbb75626"
LIMIT = 64


@dataclass
class Neighbor:
    key: tuple[str, int]
    keyword: int = 0
    dense: int = 0

    def prior(self):
        return sum(1 / (12 + r) for r in [self.keyword, self.dense] if r)


def merge(keyword, dense):
    """合并同一帖子同一版本的词法和语义名次，保留单路强候选。"""
    found = {}
    for field, items in [("keyword", keyword), ("dense", dense)]:
        for rank, hit in enumerate(items, 1):
            key = hit["id"], hit["revision"]
            record = found.setdefault(key, Neighbor(key))
            setattr(record, field, rank)
    return sorted(found.values(), key=lambda v: -v.prior())


# 专有名词优先。省略语言名时，常见语境仅作排序提示，不能限制搜索结果或替用户指定语言。
STACKS = frozenset(
    [
        "bash",
        "shell",
        "awk",
        "powershell",
        "linux",
        "windows",
        "java",
        "javascript",
        "typescript",
        "nodejs",
        "python",
        "go",
        "golang",
        "rust",
        "swift",
        "ruby",
        "scala",
        "lua",
        "dart",
        "kotlin",
        "php",
        "c++",
        "c#",
        "git",
        "docker",
        "kubernetes",
        "kubectl",
        "nginx",
        "elasticsearch",
        "redis",
        "mysql",
        "postgresql",
        "sql",
        "sqlite",
        "css",
        "html",
        "vue",
        "react",
        "npm",
        "pandas",
        "numpy",
        "android",
        "ios",
        "excel",
        "mongodb",
        "oracle",
        "spring",
        "django",
        "fastapi",
        "kafka",
        "rabbitmq",
        "terraform",
        "azure",
        "aws",
        "ssh",
        "http",
    ]
)
CUES = (
    ("git", {"branch", "staging", "unstage", "untracked", "stash", "commit", "rebase"}),
    ("docker", {"container", "dockerfile", "compose"}),
    ("kubernetes", {"kubectl", "k8s", "pod", "ingress"}),
    ("sql", {"database", "subquery", "table", "join", "aggregate", "salary", "query"}),
    ("bash", {"stdout", "stderr", "wildcard", "subdirectories", "stdin", "shell"}),
    ("go", {"goroutine", "goroutines", "slice", "channel", "channels", "nil"}),
    ("python", {"dictionary", "tuple", "list", "comprehension", "pandas"}),
)
# 有歧义的单词只用于第二路语义匹配，不对全文做强制过滤。
CONTEXT = {
    "日志": "logs",
    "示例": "example",
    "简短": "short",
    "最近": "recent",
    "属性": "property",
    "原型": "prototype",
    "属于": "own",
    "相等": "equality",
    "输入流": "input stream",
    "输出流": "output stream",
    "空格分隔": "whitespace",
    "汇总": "sum",
    "部门": "department",
    "员工": "employee",
    "会员": "member",
    "最高": "highest",
    "最低": "lowest",
    "并列": "ties",
    "不同的": "distinct",
    "小时": "hours",
    "分钟": "minutes",
    "秒钟": "seconds",
    "频次": "frequency",
    "次数": "occurrences",
    "分数": "score",
    "排序": "sort",
    "顺序": "order",
    "排列": "sort",
    "升序": "sort",
    "降序": "sort",
    "字典": "dictionary",
    "嵌套": "nested",
    "初始化": "initialization",
    "未初始化": "uninitialized",
    "空表": "table",
    "一列": "column",
    "每列": "column",
    "列名": "column name",
    "空行": "empty line",
    "重复行": "duplicate rows",
    "索引": "index",
    "第一个": "first",
    "第一个值": "first value",
    "重复": "duplicates",
    "所有": "all",
    "全部": "all",
    "查找": "find",
    "临时": "temporary",
    "取消": "undo",
    "目录下": "directory",
    "路径": "path",
    "行数": "lines",
    "持续": "follow",
    "换行": "newline",
    "普通文件": "regular files",
    "多线程": "multithreading",
    "共享": "shared",
    "生产者": "producer",
    "底层": "underlying",
    "安全": "safe",
    "维护": "maintain",
    "弹性": "flex",
    "水平": "horizontal",
    "垂直": "vertical",
    "居中": "center",
    "浏览器": "browser",
    "鼠标": "mouse",
    "点击": "click",
    "停用": "disable",
    "单元测试": "unit test",
    "断言": "assertion",
    "构造函数": "constructor",
    "权限": "permission",
    "恢复": "restore",
    "内存": "memory",
    "日志文件": "log file",
}


def domain(hint):
    tokens = hint.lower().split()
    for token in tokens:
        if token in STACKS:
            return token
    words = set(tokens)
    if "image" in words and words & {
        "host",
        "running",
        "instance",
        "port",
        "tag",
        "build",
    }:
        return "docker"
    if "map" in words and words & {"write", "uninitialized", "append"}:
        return "go"
    if "script" in words and not words & {"browser", "web"}:
        return "bash"
    if words & {"file", "log", "text"} and words & {"column", "separated", "line"}:
        return "bash"
    if "concurrency" in words and "wait" in words:
        return "go"
    return next((tech for tech, cues in CUES if words & cues), "")


def enrich(query, hint):
    words = hint.split()
    extra = [value for key, value in CONTEXT.items() if key in query]
    terms = list(dict.fromkeys(words + extra))
    head = domain(" ".join(terms))
    if head and head not in hint.lower().split():
        terms.insert(0, head)
    return " ".join(terms)[:240].strip()


def topical(tech, title):
    if not tech:
        return False
    found = set(re.findall(r"[a-z0-9+#]+", title.casefold()))
    groups = {
        "go": {"go", "golang", "goroutine", "goroutines"},
        "bash": {"bash", "shell", "unix", "linux", "gnu", "command", "awk", "zsh"},
        "sql": {"sql", "mysql", "sqlite", "oracle", "postgresql", "mariadb", "tsql"},
        "docker": {"docker", "dockerfile", "dockerhub"},
        "git": {"git", "github", "gitlab"},
    }
    return bool(found & groups.get(tech, {tech}))


def combined(neighbor, original, translated, matches):
    # 两种语言下的交叉编码分数均有噪声。保留词法头部，避免一条弱近邻挤掉明确的命令。
    lexical = 37 / (6 + neighbor.keyword) if neighbor.keyword else 0
    dense = 16 / (8 + neighbor.dense) if neighbor.dense else 0
    return 0.35 * original + 0.65 * translated + lexical + dense + 2.5 * matches


class CrossEncoder:
    def __init__(self, folder: Path, threads=4):
        import onnxruntime as ort
        from tokenizers import Tokenizer

        verify(folder / MODEL, RANK_MODEL)
        verify(folder / TOKENIZER, RANK_TOKENIZER)
        self.tokenizer = Tokenizer.from_file(str(folder / TOKENIZER))
        self.tokenizer.enable_truncation(max_length=112)
        self.tokenizer.enable_padding(pad_id=1, pad_token="<pad>")
        options = ort.SessionOptions()
        options.intra_op_num_threads = threads
        options.inter_op_num_threads = 1
        options.log_severity_level = 3
        self.session = ort.InferenceSession(
            str(folder / MODEL), options, providers=["CPUExecutionProvider"]
        )

    def rank(self, query, candidates):
        import numpy as np

        if (
            not isinstance(query, str)
            or not 0 < len(query.strip()) <= 1024
            or not isinstance(candidates, list)
            or not 0 < len(candidates) <= LIMIT
            or any(
                not isinstance(s, str) or not 0 < len(s.strip()) <= 768
                for s in candidates
            )
        ):
            raise ValueError("重排输入不合规")
        # 按长度分组，避免一个长代码块令同批的所有标题都补齐到最大长度。
        order = sorted(range(len(candidates)), key=lambda i: len(candidates[i]))
        out = np.empty(len(candidates), np.float32)
        for start in range(0, len(order), 16):
            group = order[start : start + 16]
            batch = self.tokenizer.encode_batch([(query, candidates[i]) for i in group])
            ids = np.array([t.ids for t in batch], dtype=np.int64)
            mask = np.array([t.attention_mask for t in batch], dtype=np.int64)
            scores = self.session.run(None, {"input_ids": ids, "attention_mask": mask})[
                0
            ]
            out[group] = scores.ravel()
        if not np.isfinite(out).all():
            raise ValueError("非法重排输出")
        return out.tolist()
