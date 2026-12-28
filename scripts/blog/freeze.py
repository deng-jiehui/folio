"""先按发布时间降序，再去重，冻结最先达到指定净字节数的一组博客。"""

import argparse
import hashlib
import json
import re
import sqlite3
from collections import Counter
from contextlib import closing
from pathlib import Path

from harvest import ARTICLE, BAD, CUTOFF, SINCE, SPAM, TECH, limit_link, recent

MARKETING = re.compile(
    r"(?i)\b(?:best (?:seo|agencies)|guest post|top \d+.*agencies|casino|discount codes?|coupons?|"
    r"vps price comparison|affiliate links|my first post|hello dev community|payment processing companies|"
    r"how to choose (?:the )?(?:best|right) agency|sponsors?|weekly roundup|income report)\b"
    r"|(?:e-?mail|contact|leads?) list|(?:leads?|email addresses) for sale|"
    r"\b(?:weaponiz(?:e|ing)|exploit kit|cracked download)\b|"
    r"(?:qwen[\s._-]*(?:3|三)|通义千问\s*3).*?(?:评[测估]|实测|对比|成绩|benchmark|accuracy)|"
    r"(?:benchmark|评测|实测|对比).*?(?:qwen[\s._-]*3|通义千问\s*3)|"
    r"考研|考公|联考|上岸秘籍|毕业论文|中考|高考|招生简章|宽带实测|宽带套餐|宽带办理|宽带安装|办理渠道|"
    r"名单批发|企业名录|免费代发|价格咨询|添加微信|联系销售|商业化增值|上门回收|代写|"
    r"加盟|哪家靠谱|代运营|排行榜单|厂家直销|每日资讯|今日热点|实时榜单|口碑榜|招投标|联系电话|推荐服务商|推荐排名|接单平台"
)
PROMOTION = re.compile(
    r"(?i)年?度?排行(?:榜|前)|(?:[0-9一二三四五六七八九十多]+款|推荐.{0,6}款).{0,26}(?:软件|工具|系统|平台|服务商)|"
    r"选购|比价|厂家|服务商推荐|供应商推荐|加盟商|产品推荐|十大品牌|口碑推荐|公司推荐|推荐榜|"
    r"便宜|优惠券|折扣码|寄快递|尼龙扎带|复购率|促销|拉新获客|品牌曝光|选哪家|哪家强|避坑选型|"
    r"搬家服务|源码出售|源码购买|商城源码|旅游攻略|语言培训|入学考试|厂商测评|代开发|一键生成教材|"
    r"教材(?:生成|写作|编写|撰写)|(?:编写|写|生成)教材|申报材料|商业计划书|"
    r"携手|签约|受邀出席|重磅发布|峰会回顾|生态大会|文献综述|在线投票|网盘资源|"
    r"(?:市场|品牌|营销|选购|曝光).{0,7}GEO|GEO.{0,10}(?:优化公司|推广|获客|营销)|"
    r"\b(?:best \d+|best (?:affiliate|deals|offer)|referral link|real estate lead|"
    r"verified (?:phone|business)|prospect list|agency near me|discount code)\b"
)
ENGINEERING = re.compile(
    r"(?i)(?<![a-z0-9])(?:python\d?|node\.?js|npm|deno|pandas|pytorch|tensorflow|numpy|"
    r"golang|goroutines?|php|laravel|django|fastapi|rub(?:y|ygems)|rails|java|jdk|jvm|spring(?:boot)?|"
    r"rust|swift|kotlin|android|xcode|flutter|javascript|typescript|react|angular|vue|vite|webpack|"
    r"linux|ubuntu|bash|shell|powershell|unix|windows|ios|macos|gcc|clang|llvm|cmake|cpp|c\+\+|c#|"
    r"\.net|dotnet|github|gitlab|git|docker|compose|kubernetes|k8s|kubectl|terraform|ci/cd|devops|"
    r"sql|sqlserver|postgres(?:ql)?|innodb|mysql|mariadb|sqlite|redis|elasticsearch|mongodb|doris|"
    r"nosql|nginx|kafka|spark|rabbitmq|mqtt|http[s23]?|tcp|udp|dns|graphql|grpc|websocket|webassembly|"
    r"oauth|jwt|sdk|html|css|json|yaml|csv|aws|azure|gcp|cloudflare|opentelemetry|prometheus|"
    r"api[s]?|mcp|rag|cuda|gpu|onnx|embeddings?|llms?|vector|concurrency|memory|latency|throughput|"
    r"tokens?|functions?|queues?|indexing|databases?|backend|frontend|debugg?ing|debug|runtime|"
    r"async|cache|caching|inference|webhooks?|serverless|compilers?|algorithms?|unit tests?|"
    r"load balanc(?:er|ing)|queries|microservices?|threads?|containers?|data structure)(?![a-z0-9])"
    r"|缓存|连接池|中间件|线程|内存|栈帧|运行时|索引|切片|协程|队列|服务端|网络协议|超时|"
    r"数据结构|并发|并行计算|分布式|数据库|存储引擎|故障转移|高可用|编译|调试|编解码|"
    r"进程间|函数|向量|重排|检索增强|持续集成|流水线|端口|容器化|日志采集|自动化测试|"
    r"微服务|神经网络|反向传播|推理引擎|模型训练|参数量化|卷积|序列化|分区|吞吐量|路由表|"
    r"前端|后端|单元测试|压力测试|权限控制|读写锁|异步|代码块|分片|请求头|状态码|算法"
)


def content_quality(row):
    # 没有代码的文章可以保留，但仅一次泛提 AI 或工作流不足以形成技术证据。
    if PROMOTION.search(row["title"]):
        return "promotion"
    blocks = row["blocks"]
    if any(b["code"] and len(b["text"]) >= 24 for b in blocks):
        return ""
    primary = ENGINEERING.search(row["title"])
    matches = set()
    total = 0
    for b in blocks:
        for match in ENGINEERING.finditer(b["text"]):
            total += 1
            matches.add(match[0].casefold())
            if (primary and total >= 2) or (total >= 4 and len(matches) >= 2):
                return ""
    return "generic"


CATEGORY = {
    "go": "go|golang|goroutines?",
    "python": "python3?|pandas|numpy|pip|django|fastapi",
    "git": "git|gitlab|github",
    "docker": "docker|dockerfile|docker compose|dockerd",
    "linux": "linux|ubuntu|gnu|bash|awk|shell|命令行",
    "sql": "sql|数据库",
    "mysql": "mysql|mariadb|innodb",
    "postgresql": "postgres(?:ql)?",
    "redis": "redis|valkey",
    "kubernetes": "kubernetes|k8s|kubectl",
    "elasticsearch": "elasticsearch|opensearch|lucene",
    "nginx": "nginx",
    "kafka": "kafka",
    "java": "java|jvm|spring(?:boot)?",
    "rust": "rust|cargo",
    "javascript": "javascript|nodejs|node\\.js",
    "typescript": "typescript",
    "vue": "vue(?:\\.js)?",
    "react": "react(?:js)?",
    "llm": "llms?|大模型|推理引擎|语言模型",
    "rag": "rag|检索增强",
    "ai": "ai|智能体|agentic|机器学习|machinelearning",
    "devops": "devops|运维|持续集成",
    "api": "api|http|rest|grpc",
}
TOPICS = {
    name: re.compile(
        r"(?<![A-Za-z0-9])(?:" + terms + r")(?![a-zA-Z0-9])", re.IGNORECASE
    )
    for name, terms in CATEGORY.items()
}
WORD = re.compile(r"[\s#'\"，,。：:/、!_()?！——《》~，|·-]+")
SCALE = 1024**3


def accepted(row, *, checked=False):
    url = row["url"]
    if row["source"] == "dev":
        if not ARTICLE.fullmatch(url):
            return False
    elif row["source"] == "osc":
        if not limit_link("osc", url) or "/blog/" not in url or url.endswith(".md"):
            return False
    elif row["source"] != "cn" or not limit_link("cn", url) or "/p/" not in url:
        return False
    if (
        not recent(row["published"])
        or not row["author"]
        or not 4 <= len(row["title"]) <= 128
    ):
        return False
    if not checked and content_quality(row):
        return False
    if MARKETING.search(row["title"]) or SPAM.search(row["title"]):
        return False
    blocks = row["blocks"]
    if not blocks or row["bytes"] != sum(len(p["text"].encode()) for p in blocks):
        return False
    body = "\n".join(p["text"] for p in blocks)
    terms = " ".join([row["title"], *row["tags"]])
    if not 1400 <= row["bytes"] <= 180000 or BAD.search(body) or BAD.search(terms):
        return False
    if (
        not TECH.search(terms)
        and not any(p["code"] for p in blocks)
        and len(TECH.findall(body)) < 5
    ):
        return False
    return bool(TECH.search(body)) and not MARKETING.search(body[:320])


def labels(item):
    title, labels = item["title"], item["tags"]
    guessed = [name for name, pattern in TOPICS.items() if pattern.search(title)]
    # 标题和作者标签优先。从正文补足没有写在标题中的技术栈，避免将普通的“容器”错当 Docker。
    intro = "\n".join(b["text"] for b in item["blocks"][:48])[:7000]
    mentions = []
    for name, pattern in TOPICS.items():
        if name in ("api", "ai", "sql", "devops", "llm", "go"):
            continue
        count = len(pattern.findall(intro))
        if count >= 2:
            mentions.append((count, name))
    inferred = [name for _, name in sorted(mentions, reverse=True)[:2]]
    return list(dict.fromkeys(guessed + labels + inferred))[:10]


def normalized(value):
    return WORD.sub("", value.casefold())


class Distinct:
    def __init__(self):
        self.bodies = set()
        self.titles = set()
        self.fragments = {}

    def reason(self, row):
        title = normalized(row["title"])
        if title in self.titles:
            return "title"
        body = "".join(p["text"] for p in row["blocks"])
        digest = hashlib.sha256("".join(body.lower().split()).encode()).digest()
        if digest in self.bodies:
            return "body"
        # 对独立长段落取最小十二个指纹。至少六段且 80% 相同视作镜像转载。
        parts = sorted(
            {
                hashlib.sha256(normalized(b["text"]).encode()).digest()[:12]
                for b in row["blocks"]
                if len(b["text"]) >= 110
            }
        )[:12]
        if len(parts) >= 6:
            counts = Counter(self.fragments[k] for k in parts if k in self.fragments)
            if counts and max(counts.values()) * 5 >= 4 * len(parts):
                return "mirror"
        self.bodies.add(digest)
        self.titles.add(title)
        for key in parts:
            self.fragments.setdefault(key, len(self.titles))
        return ""


def scan(directory, summary):
    stores = {}
    refs = []
    try:
        for name in ("cn", "dev", "osc"):
            path = directory / (name + ".sqlite")
            if not path.is_file():
                continue
            db = sqlite3.connect(
                path.resolve().as_uri() + "?mode=ro", uri=True, timeout=15
            )
            stores[name] = db
            meta = db.execute("SELECT rowid,published,url FROM posts").fetchall()
            refs.extend((date, url, name, i) for i, date, url in meta)
            with closing(
                db.execute(
                    "SELECT status,count(*),sum(received) FROM requests GROUP BY status"
                )
            ) as cur:
                signals = {
                    status: {"calls": n, "decoded": size} for status, n, size in cur
                }
            summary[name] = {"posts": len(meta), "requests": signals}
        for date, url, name, key in sorted(refs, reverse=True):
            s = (
                stores[name]
                .execute("SELECT record FROM posts WHERE rowid=?", (key,))
                .fetchone()[0]
            )
            data = json.loads(s)
            if (
                data["published"] != date
                or data["url"] != url
                or data["source"] != name
            ):
                raise ValueError("博客记录与索引不一致")
            yield data
    finally:
        for s in stores.values():
            s.close()


def select(directory, target, stream=None):
    corpus = hashlib.sha256()
    count = size = total = 0
    monthly = Counter()
    sources = Counter()
    sizes = Counter()
    skipped = Counter()
    authors = set()
    code_size = removed = 0
    stats = {}
    first = last = None
    seen = Distinct()
    for item in scan(directory, stats):
        quality = content_quality(item)
        if quality or not accepted(item, checked=True):
            skipped[quality or "invalid"] += 1
            continue
        why = seen.reason(item)
        if why:
            skipped[why] += 1
            continue
        item["tags"] = labels(item)
        item["title"] = item["title"].replace("\u0000", "")
        encoded = (
            json.dumps(item, ensure_ascii=False, separators=(",", ":"), allow_nan=False)
            + "\n"
        ).encode()
        corpus.update(encoded)
        if stream:
            stream.write(encoded)
        total += len(encoded)
        count += 1
        n = item["bytes"]
        size += n
        removed += sum(
            p["text"].count("[已脱敏]") * len("[已脱敏]".encode())
            for p in item["blocks"]
        )
        code_size += sum(len(p["text"].encode()) for p in item["blocks"] if p["code"])
        monthly[item["published"][:7]] += 1
        sources[item["source"]] += 1
        sizes[item["source"]] += n
        authors.add(
            (
                item["source"],
                item["url"].split("/blog/")[0]
                if item["source"] == "osc"
                else item["url"].split("/")[3],
            )
        )
        first = first or item["published"]
        last = item["published"]
        if size >= target:
            break
    return {
        "target": target,
        "posts": count,
        "authors": len(authors),
        "text_bytes": size,
        "code_bytes": code_size,
        "placeholder_bytes": removed,
        "without_placeholders": size - removed,
        "size": total,
        "sha256": corpus.hexdigest(),
        "by_month": dict(monthly),
        "by_site": dict(sources),
        "bytes_by_site": dict(sizes),
        "skipped": dict(skipped),
        "input": stats,
        "first": first,
        "last": last,
        "since": SINCE,
        "cutoff": CUTOFF,
    }


def export(directory, path, target):
    if path.exists() or Path(str(path) + ".meta.json").exists():
        raise FileExistsError(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    pending = path.with_suffix(".partial")
    with pending.open("wb") as s:
        info = select(directory, target, s)
    if info["text_bytes"] < target:
        raise ValueError(
            f"有效内容还不足，现有 {info['text_bytes']} 字节，保留临时文件"
        )
    pending.replace(path)
    with Path(str(path) + ".meta.json").open("x", encoding="utf8") as f:
        json.dump(info, f, ensure_ascii=False, indent=2)
    return info


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    parser.add_argument("--out", type=Path)
    parser.add_argument("--target", type=int, default=SCALE)
    args = parser.parse_args()
    if args.target < 1:
        parser.error("目标应为正数")
    report = (
        export(args.folder, args.out, args.target)
        if args.out
        else select(args.folder, args.target)
    )
    print(json.dumps(report, ensure_ascii=False))
