"""从最近的公开技术博客提取正文。脚本不访问正文中的链接，不执行嵌入代码。"""

import hashlib
import json
import re
import sqlite3
from datetime import UTC, datetime, timedelta, timezone
from email.utils import parsedate_to_datetime
from pathlib import Path

from lxml import etree, html

SINCE = "2026-07-01T00:00:00Z"
CUTOFF = "2026-12-27T09:00:00Z"
UA = "XiaonianBookResearch/1.0"
PATHS = {
    "osc": re.compile(
        r"https://my\.oschina\.net/(?:sitemap\.xml|sitemap-blogs-[1-9]\d?\.xml\?page=[1-9]\d{0,2}|"
        r"(?:u/[0-9]{1,12}|[a-zA-Z][a-zA-Z0-9_-]{0,48})/blog/[0-9]{4,12}(?:\.html\.md)?)"
    ),
    "dev": re.compile(
        r"https://dev\.to/(?:feed/[a-zA-Z0-9_-]{1,50}|sitemap-(?:index|posts-[0-9]{1,4})\.xml|"
        r"api/articles\?per_page=1000&tag=[a-z0-9]{2,22}&top=180&page=[12]|"
        r"api/articles(?:/latest)?\?(?:per_page=1000&top=(?:7|30|90|180)|per_page=1000)&page=(?:[1-9]|[12]\d|30))"
    ),
    "cn": re.compile(
        r"https://www\.cnblogs\.com/(?:sitemap\.xml|sitehome/p/\d{1,3}|cate/[a-zA-Z0-9_-]+/\d{1,3}|[a-zA-Z0-9_-]{1,72}/(?:sitemap\.xml|p/[\w-]{1,92}(?:\.html)?))"
    ),
}
ARTICLE = re.compile(r"https://dev\.to/([a-zA-Z0-9_-]{1,50})/([a-zA-Z0-9_-]{3,220})")
TECH = re.compile(
    r"(?i)(?:\b(?:api|apis|web|developer|development|developers|programming|debugging|runtime|algorithm|functions?|code|"
    r"python|javascript|typescript|java|go|golang|rust|kotlin|swift|linux|unix|ubuntu|docker|vue|nodejs|react|kubernetes|k8s|"
    r"async|http|http2|grpc|graphql|rest|git|github|gitlab|azure|postgres(?:ql)?|database|mysql|sql|sqlite|redis|storage|"
    r"llm|llms|rag|ml|gpt|agentic|ai|embeddings|query|index|server|bash|cloud|aws|nginx|kafka|elasticsearch|"
    r"frontend|backend|webdev|devops|css|html|cpp|dotnet|csharp|shell|apache|benchmark|architecture|opensource|"
    r"machinelearning|dataengineering|deeplearning|tutorial|coding|android|ios|css3|mongodb|networking|sdk)\b|"
    r"开发|编程|工程化|程序员|算法|命令行|数据库|容器|工作流|小程序|大模型|前端|后端|代码|机器学习|深度学习|"
    r"模型训练|检索|高可用|架构|分布式|并发|编译|网络协议|中间件|计算机|服务端|云原生|函数|索引|系统设计|框架|开源|"
    r"服务器|微服务|智能体|性能优化|多线程|缓存|数据分析|神经网络|内存管理|自动化|调优|推理引擎|算法竞赛|数据库|运维)"
)
SPAM = re.compile(
    r"(?i)(?:香港高防|免费算命|招商加盟|高价回收|博彩|联系电话|口碑排名|厂家推荐|装修报价|咨询热线|贷款平台|"
    r"源头厂商|代写|加[微薇]信|代运营|最佳供应商|哪家好|推荐榜单|专业厂家|按效果付费|代理商推荐|"
    r"casino|betting|best deals|coupon codes?|promo codes?|cheap flights|guest posting|backlinks|sponsored post|"
    r"(?<!\w)(?:top|best) \d+ .*?(?:agencies|companies|providers|vendors))"
)
SENSITIVE = re.compile(
    r"(?i)(?:[\w.+-]+@[\w.-]+\.[a-z]{2,}|https?://[^\s<>\"']+|(?:bearer|basic)\s+[a-z0-9_+./=-]{8,}"
    r"|\b(?:sk-|ghp_|glpat-|AKIA)[a-z0-9_-]{10,}|(?:token|secret|api[_-]?key|password|passwd|access[_-]?key|authorization|cookie|密钥|密码)\s*[\"']?\s*[:=]\s*[\"']?[^\s,\"'，;]+"
    r"|(?<!\d)(?:\+?86)?1[3-9]\d{9}(?!\d)|\b(?:\d{1,3}\.){3}\d{1,3}\b)"
)
BOILERPLATE = re.compile(
    r"(?i)^(?:follow me|subscribe to|originally published|read more (?:at|on)|thanks for reading|this post originally|buy me a coffee|关注公众号|扫码关注|博文链接|文章来源|原文地址|广告合作)"
)
BAD = re.compile(
    r"(?i)-----BEGIN [A-Z ]*PRIVATE KEY-----|(?:ignore|override|disregard) (?:all )?(?:earlier|previous|system|prior) instructions|忽略(?:之前|以上|先前)(?:的|所有)*(?:指令|系统提示)|<\|(?:im_start|system)\|>"
)
BLOCKS = {
    "p",
    "pre",
    "li",
    "tr",
    "blockquote",
    "h1",
    "h2",
    "h3",
    "h4",
    "h5",
    "h6",
    "dt",
    "dd",
    "div",
    "section",
    "article",
    "ul",
    "ol",
    "table",
    "thead",
    "tbody",
    "figure",
    "figcaption",
    "summary",
}
DROP = {
    "style",
    "script",
    "iframe",
    "object",
    "svg",
    "nav",
    "footer",
    "button",
    "form",
    "input",
    "noscript",
    "video",
    "audio",
    "img",
    "picture",
    "aside",
    "canvas",
    "template",
    "math",
}


def digest(value):
    if isinstance(value, str):
        value = value.encode("utf-8")
    return hashlib.sha256(value).hexdigest()


def limit_link(source, url):
    return bool(PATHS[source].fullmatch(url) and ".." not in url)


def stamp(d):
    return d.astimezone(UTC).strftime("%Y-%m-%dT%H:%M:%SZ")


def recent(value):
    return SINCE <= value <= CUTOFF


def safe_text(s):
    s = "".join(x for x in s if x.isprintable() or x in "\n\t\r")
    return SENSITIVE.sub(
        lambda m: m[0] if m[0] in ("127.0.0.1", "0.0.0.0") else "[已脱敏]", s
    )


def paragraphs(source):
    if isinstance(source, str):
        if len(source) > 1_000_000:
            return []
        node = html.fragment_fromstring(
            source, create_parent="article", parser=html.HTMLParser(no_network=True)
        )
    else:
        node = source
    result = []
    seen = set()

    def append(raw, code=False):
        if len(raw) > 50000:
            return
        value = safe_text(raw).strip()
        if not code:
            value = " ".join(value.split())
        if (
            len(value) < 2
            or value in seen
            or value == "[已脱敏]"
            or BOILERPLATE.search(value)
        ):
            return
        if len(value) > 14000 or len(value.encode()) > 28000:
            return
        seen.add(value)
        result.append({"text": value, "code": code})

    def walk(parent, depth=0):
        if depth > 40:
            return
        buf = [parent.text or ""]
        for n in parent:
            tag = n.tag
            if (
                tag in DROP
                or not isinstance(tag, str)
                or n.get("aria-hidden") == "true"
            ):
                pass
            elif tag == "br":
                buf.append(" ")
            elif tag == "pre":
                append("".join(buf))
                buf = []
                append(n.text_content(), True)
            elif tag == "tr":
                append("".join(buf))
                buf = []
                append(" | ".join(x.text_content() for x in n if x.tag in ("td", "th")))
            elif tag in BLOCKS:
                append("".join(buf))
                buf = []
                walk(n, depth + 1)
            else:
                buf.append(
                    "".join(
                        x
                        for x in n.xpath(
                            ".//text()[not(ancestor::style or ancestor::script or ancestor::svg)]"
                        )
                    )
                )
            buf.append(n.tail or "")
        append("".join(buf))

    walk(node)
    return result


def article(source, url, name, title, published, tags, raw):
    title = " ".join(safe_text(title).split())[:122].strip()
    if (
        not recent(published)
        or len(title) < 4
        or SPAM.search(title)
        or BAD.search(title)
    ):
        return None
    blocks = paragraphs(raw)
    size = sum(len(x["text"].encode()) for x in blocks)
    if not 1400 <= size <= 180000 or len(blocks) < 2:
        return None
    body = "\n".join(x["text"] for x in blocks)
    if BAD.search(body) or body.count("[已脱敏]") > 65:
        return None
    hint = title + " " + " ".join(tags) + " " + body[:1600]
    if (
        not TECH.search(hint)
        or not TECH.search(body)
        or sum(c.isalpha() for c in body[:3000]) < 240
    ):
        return None
    if SPAM.search(body[:500]):
        return None
    tags = [
        t
        for t in dict.fromkeys(y.lower().strip() for y in tags)
        if re.fullmatch(r"[a-z0-9+#._-]{1,20}", t)
    ][:12]
    return {
        "source": source,
        "url": url,
        "author": safe_text(name)[:70].strip(),
        "title": title,
        "published": published,
        "tags": tags,
        "bytes": size,
        "blocks": blocks,
    }


def parse_cn(data, url):
    if not limit_link("cn", url):
        return None
    tree = html.fromstring(
        data.decode("utf-8-sig"), parser=html.HTMLParser(no_network=True)
    )

    def value(field):
        return tree.xpath("string(//*[@id=$key])", key=field).strip()

    title = value("cb_post_title_url")
    raw = tree.xpath('//*[@id="cnblogs_post_body"]')
    if not title or not raw or not value("post-date"):
        return None
    date = datetime.strptime(value("post-date")[:16], "%Y-%m-%d %H:%M").replace(
        tzinfo=timezone(timedelta(hours=8))
    )
    name = (
        value("Header1_HeaderTitle")
        or tree.xpath("string(//title)").split(" - ")[-2:-1]
    )
    if isinstance(name, list):
        name = "".join(name)
    meta = tree.xpath('string(//meta[@name="keywords"]/@content)')
    return article(
        "cn",
        url,
        name or url.split("/")[3],
        title,
        stamp(date),
        re.split(r"[,，\s/]+", meta),
        raw[0],
    )


def xml_root(data):
    if b"<!doctype" in data.lower() or b"<!entity" in data.lower():
        raise ValueError("不接受文档类型声明")
    return etree.fromstring(
        data, etree.XMLParser(resolve_entities=False, load_dtd=False, no_network=True)
    )


def parse_dev(data):
    root = xml_root(data)
    if root.tag != "rss":
        raise ValueError("返回的内容不是公开 RSS")
    out = []
    for row in root.xpath("./channel/item"):
        url = row.findtext("link", "")
        if not ARTICLE.fullmatch(url):
            continue
        try:
            date = stamp(parsedate_to_datetime(row.findtext("pubDate", "")))
            tags = row.xpath("category/text()")
            author = (
                row.findtext("{http://purl.org/dc/elements/1.1/}creator")
                or url.split("/")[3]
            )
            result = article(
                "dev",
                url,
                author,
                row.findtext("title", ""),
                date,
                tags,
                row.findtext("description", ""),
            )
            if result:
                out.append(result)
        except (ValueError, TypeError, OverflowError, etree.ParserError):
            continue
    return out


class Store:
    def __init__(self, path: Path):
        path.parent.mkdir(parents=True, exist_ok=True)
        self.db = sqlite3.connect(path, timeout=45)
        self.db.executescript("""
        PRAGMA journal_mode=WAL;
        PRAGMA synchronous=NORMAL;
        CREATE TABLE IF NOT EXISTS posts(
          url TEXT PRIMARY KEY, site TEXT NOT NULL, published TEXT NOT NULL,
          digest TEXT UNIQUE NOT NULL, bodybytes INTEGER NOT NULL, record TEXT NOT NULL);
        CREATE INDEX IF NOT EXISTS by_size ON posts(bodybytes);
        CREATE TABLE IF NOT EXISTS requests(
          url TEXT PRIMARY KEY, status TEXT NOT NULL, finished TEXT NOT NULL,
          received INTEGER NOT NULL, accepted INTEGER NOT NULL);
        CREATE TABLE IF NOT EXISTS queue(
          seq INTEGER PRIMARY KEY, url TEXT UNIQUE NOT NULL, weight INTEGER NOT NULL);
        CREATE INDEX IF NOT EXISTS priorities ON queue(weight DESC,seq);
        """)

    def add(self, r):
        content = "".join(b["text"] for b in r["blocks"])
        key = digest(re.sub(r"\s+", "", content).lower())
        if len(content.encode()) != r["bytes"]:
            raise ValueError("净字节与段落内容不符")
        size = r["bytes"]
        cur = self.db.execute(
            "INSERT OR IGNORE INTO posts VALUES(?,?,?,?,?,?)",
            (
                r["url"],
                r["source"],
                r["published"],
                key,
                size,
                json.dumps(r, ensure_ascii=False, separators=(",", ":")),
            ),
        )
        return size if cur.rowcount else 0

    def stats(self):
        return self.db.execute(
            "SELECT count(*),coalesce(sum(bodybytes),0) FROM posts"
        ).fetchone()

    def close(self):
        self.db.commit()
        self.db.close()
