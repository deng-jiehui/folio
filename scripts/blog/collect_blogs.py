"""从公开博客订阅源增量采集，以来源为单位限速、暂存和续跑。"""

import argparse
import json
import time
from concurrent.futures import ThreadPoolExecutor, as_completed
from datetime import UTC, datetime, timedelta, timezone
from pathlib import Path
from threading import Lock
from urllib.robotparser import RobotFileParser

import httpx
from harvest import (
    ARTICLE,
    SPAM,
    TECH,
    UA,
    Store,
    limit_link,
    parse_cn,
    parse_dev,
    recent,
    stamp,
    xml_root,
)
from lxml import etree, html

HOST = {"cn": "www.cnblogs.com", "dev": "dev.to", "osc": "my.oschina.net"}
CLOCK = timezone(timedelta(hours=8))


def dev_seeds(articles):
    for row in articles:
        author = row.get("user", {}).get("username", "")
        title = row.get("title", "")
        url = f"https://dev.to/feed/{author}"
        if (
            not limit_link("dev", url)
            or not recent(row.get("published_at", ""))
            or SPAM.search(title)
        ):
            continue
        minutes = row.get("reading_time_minutes", 1)
        tags = " ".join(row.get("tag_list", []))
        if minutes < 2 or not TECH.search(
            title + " " + tags + " " + row.get("description", "")
        ):
            continue
        priority = (
            200
            + min(20, minutes) * 5
            + min(5, len(TECH.findall(title + " " + tags))) * 3
        )
        yield url, priority


def dev_maps(data, limit=251):
    # 只访问站点列出的文章地图，不枚举不存在的编号。
    found = {}
    for node in xml_root(data):
        url = node.findtext("{*}loc", "")
        if "/sitemap-posts-" in url and limit_link("dev", url):
            number = int(url.split("-")[-1].removesuffix(".xml"))
            found[number] = url
    for number in sorted(found, reverse=True)[:limit]:
        yield found[number], 254


def cn_index(data):
    for node in xml_root(data):
        link = node.findtext("{*}loc", "")
        modified = node.findtext("{*}lastmod", "")
        if not link.endswith("/sitemap.xml") or not recent(
            modified[:10] + "T00:00:00Z"
        ):
            continue
        url = link
        if limit_link("cn", url):
            yield url, 100


def author_entries(data, url):
    # 地址只来自主站公开的站点地图。列表的更新时间仅用来发现 URL，入库按实际发表日期。
    root = xml_root(data)
    owner = url.removesuffix("sitemap.xml") + "p/"
    hits = {}
    for entry in root:
        link = entry.findtext("{*}loc", "")
        stamp = entry.findtext("{*}lastmod", "")[:10] + "T00:00:00Z"
        if recent(stamp) and link.startswith(owner) and limit_link("cn", link):
            hits[link] = stamp
    for link in sorted(hits, key=lambda link: (hits[link], link), reverse=True)[:24]:
        yield link, 160 + int(hits[link][5:7])


def cn_feed(data):
    tree = xml_root(data)
    if etree.QName(tree).localname != "feed":
        raise ValueError("非公开订阅源")
    for node in tree.findall("{*}entry"):
        title = node.findtext("{*}title", "")
        date = node.findtext("{*}published", "")
        link = node.findtext("{*}id", "")
        desc = node.findtext("{*}summary", "")
        if (
            not recent(date)
            or not limit_link("cn", link)
            or SPAM.search(title + " " + desc)
        ):
            continue
        if TECH.search(title + " " + desc):
            yield (
                link,
                180
                + min(8, len(TECH.findall(title + " " + desc))) * 5
                + int(date[5:7]),
            )


def cn_pages(data):
    tree = html.fromstring(data.decode("utf-8-sig"))
    for el in tree.xpath('//article[@class="post-item"]'):
        link = el.xpath('string(.//a[@class="post-item-title"]/@href)')
        title = el.xpath('string(.//a[@class="post-item-title"])')
        dt = el.xpath('string(.//span[@class="post-meta-item"]/span)')[:16]
        if not dt or not limit_link("cn", link) or SPAM.search(title):
            continue
        try:
            date = stamp(datetime.strptime(dt, "%Y-%m-%d %H:%M").replace(tzinfo=CLOCK))
        except ValueError:
            continue
        if not recent(date):
            continue
        if TECH.search(el.text_content()):
            yield link, 300
            yield link.split("/p/")[0] + "/sitemap.xml", 150


class Http:
    def __init__(self, source, interval):
        self.site = source
        self.interval = interval
        self.lock = Lock()
        self.next = 0
        self.pause = 0
        self.client = httpx.Client(
            timeout=httpx.Timeout(30, connect=12),
            follow_redirects=False,
            trust_env=False,
            limits=httpx.Limits(max_connections=3, max_keepalive_connections=3),
            headers={"User-Agent": UA, "Accept-Encoding": "gzip, deflate"},
        )
        url = f"https://{HOST[source]}/robots.txt"
        try:
            reply = self.client.get(url)
            reply.raise_for_status()
        except httpx.HTTPError:
            self.client.close()
            raise
        self.robots = RobotFileParser(url)
        self.robots.parse(reply.text.splitlines())
        self.interval = max(interval, self.robots.crawl_delay(UA) or 0)

    def read(self, url):
        if not limit_link(self.site, url) or not self.robots.can_fetch(UA, url):
            return "blocked", b""
        with self.lock:
            wait = self.next - time.monotonic()
            if wait > 0:
                time.sleep(wait)
            if time.monotonic() < self.pause:
                return "defer", b""
            self.next = time.monotonic() + self.interval
        try:
            with self.client.stream("GET", url) as response:
                status = str(response.status_code)
                if response.status_code in (429, 503):
                    duration = response.headers.get("Retry-After", "")
                    self.pause = time.monotonic() + max(
                        int(duration) if duration.isdigit() else 0, 120
                    )
                if response.status_code != 200:
                    return status, b""
                content = bytearray()
                for part in response.iter_bytes(65536):
                    content.extend(part)
                    if len(content) > 12 * 1024 * 1024:
                        return "oversize", b""
                return "200", bytes(content)
        except httpx.HTTPError as exc:
            return type(exc).__name__, b""

    def close(self):
        self.client.close()


def enqueue(db, items):
    db.executemany(
        """INSERT INTO queue(url,weight) VALUES(?,?)
        ON CONFLICT(url) DO UPDATE SET weight=max(queue.weight,excluded.weight)""",
        items,
    )


def discovery(ages):
    # 从公开文章列表取作者，排行只是发现信号，入库以文章实际发表时间为准。
    for days in ages:
        start, step = {90: (330, 3), 30: (228, 1), 7: (254, 2), 180: (247, 1)}[days]
        for n in range(1, 6 if days == 7 else 31):
            yield (
                f"https://dev.to/api/articles?per_page=1000&top={days}&page={n}",
                start - n * step,
            )


def sections():
    # 标签覆盖应用里的开发与运维主题，仅查公开列表的前两页。
    tags = [
        "go",
        "golang",
        "python",
        "git",
        "linux",
        "bash",
        "docker",
        "kubernetes",
        "devops",
        "databases",
        "sql",
        "mysql",
        "postgresql",
        "redis",
        "elasticsearch",
        "kafka",
        "distributed",
        "typescript",
        "javascript",
        "java",
        "rust",
        "react",
        "performance",
        "cloud",
        "backend",
        "webdev",
        "programming",
        "machinelearning",
        "ai",
        "opensource",
    ]
    for page in (1, 2):
        for i, name in enumerate(tags):
            url = f"https://dev.to/api/articles?per_page=1000&tag={name}&top=180&page={page}"
            yield url, 245 - i - 14 * (page - 1)


def extra_sections():
    # 补足移动开发、系统语言、数据工程及测试主题，仅发现公开榜单首屏的长文作者。
    topics = [
        "cpp",
        "csharp",
        "dotnet",
        "ruby",
        "php",
        "rails",
        "laravel",
        "springboot",
        "android",
        "kotlin",
        "swift",
        "ios",
        "flutter",
        "node",
        "vue",
        "angular",
        "algorithms",
        "datastructures",
        "dataengineering",
        "architecture",
        "testing",
        "automation",
        "aws",
        "azure",
    ]
    for i, name in enumerate(topics):
        yield (
            f"https://dev.to/api/articles?per_page=1000&tag={name}&top=180&page=1",
            254 - i,
        )


def focused_sections():
    # 根据已采集的较长含代码文章补充技术标签。不把测评题目或判读答案作为采集条件。
    topics = [
        "tutorial",
        "llm",
        "agents",
        "database",
        "api",
        "postgres",
        "mcp",
        "beginners",
        "softwareengineering",
        "networking",
        "nextjs",
        "mobile",
        "rag",
        "observability",
        "debugging",
        "systemdesign",
        "frontend",
        "sre",
        "datascience",
        "devtools",
        "github",
        "terraform",
        "distributedsystems",
        "cicd",
        "serverless",
        "githubactions",
        "cli",
        "infrastructure",
        "googlecloud",
        "microservices",
        "computerscience",
        "fastapi",
    ]
    for i, name in enumerate(topics):
        yield (
            f"https://dev.to/api/articles?per_page=1000&tag={name}&top=180&page=1",
            252 - i,
        )


def seed(store, site, source):
    db = store.db
    if site == "osc":
        enqueue(db, [("https://my.oschina.net/sitemap.xml", 450)])
    elif site == "cn":
        enqueue(db, [("https://www.cnblogs.com/sitemap.xml", 450)])
        enqueue(
            db,
            [(f"https://www.cnblogs.com/sitehome/p/{n}", 402) for n in range(1, 101)],
        )
    else:
        enqueue(db, [("https://dev.to/sitemap-index.xml", 255)])
        for p in source:
            enqueue(db, dev_seeds(json.loads(p.read_bytes())))
        enqueue(db, discovery((90, 30, 7, 180)))
    db.commit()


def parse(site, url, data):
    links = []
    rows = []
    if site == "osc":
        from open_blogs import parse_public

        return parse_public(url, data)
    if site == "dev":
        if url == "https://dev.to/sitemap-index.xml":
            links = list(dev_maps(data))
        elif "/api/articles" in url:
            links = list(dev_seeds(json.loads(data)))
        elif "/sitemap-posts-" in url:
            # 合并同一作者的发现链接。多篇不同技术文的订阅往往一次能返回更多正文。
            authors = {}
            for x in xml_root(data):
                match = ARTICLE.fullmatch(x.findtext("{*}loc", ""))
                if match and TECH.search(match[2].replace("-", " ")):
                    authors.setdefault(match[1], set()).add(match[2])
            for author, slugs in authors.items():
                weight = 155 if len(slugs) == 1 else min(249, 222 + 3 * len(slugs))
                links.append((f"https://dev.to/feed/{author}", weight))
        else:
            rows = parse_dev(data)
    elif url == "https://www.cnblogs.com/sitemap.xml":
        links = list(cn_index(data))
    elif url.endswith("/sitemap.xml"):
        links = list(author_entries(data, url))
    elif "/sitehome/" in url or "/cate/" in url:
        links = list(cn_pages(data))
    else:
        item = parse_cn(data, url)
        if item:
            rows = [item]
        elif b"cnblogs_post_body" not in data:
            raise ValueError("未返回原文")
    return links, rows


def store_response(target, site, url, status, data):
    count = 0
    if status == "200":
        try:
            links, rows = parse(site, url, data)
            enqueue(target.db, links)
            for row in rows:
                count += target.add(row) > 0
        except (ValueError, TypeError, KeyError, UnicodeError, etree.Error):
            status = "parse"
    target.db.execute(
        "INSERT OR REPLACE INTO requests VALUES (?,?,?,?,?)",
        (url, status, stamp(datetime.now(UTC)), len(data), count),
    )
    target.db.execute("DELETE FROM queue WHERE url=?", (url,))
    target.db.commit()
    return status


def collect(args):
    d = args.directory
    d.mkdir(parents=True, exist_ok=True)
    target = Store(d / (args.site + ".sqlite"))
    if not target.db.execute("SELECT 1 FROM queue LIMIT 1").fetchone():
        seed(target, args.site, args.import_list)
    if args.tech_sections and args.site == "dev":
        enqueue(target.db, sections())
        enqueue(target.db, extra_sections())
        enqueue(target.db, focused_sections())
        target.db.commit()
    if args.map_file and args.site == "dev":
        enqueue(target.db, dev_maps(args.map_file.read_bytes(), args.map_count))
        target.db.commit()
    start = time.monotonic()
    streak = pauses = counter = recoveries = 0
    http = None
    print("开始", args.site, target.stats(), flush=True)
    try:
        while http is None:
            try:
                http = Http(args.site, args.interval)
            except (httpx.TimeoutException, httpx.NetworkError) as error:
                if recoveries >= 4 or (d / (args.site + ".stop")).exists():
                    raise
                delay = 60 * (2**recoveries)
                recoveries += 1
                print("读取访问规则暂时失败", type(error).__name__, delay, flush=True)
                time.sleep(delay)
        with ThreadPoolExecutor(max_workers=args.workers) as pool:
            while not (d / (args.site + ".stop")).exists():
                if target.stats()[1] >= args.target or counter >= args.requests:
                    break
                if http.pause > time.monotonic():
                    pauses += 1
                    if pauses > 3:
                        print("持续限流，保留进度", flush=True)
                        break
                    time.sleep(http.pause - time.monotonic())
                    continue
                batch = target.db.execute(
                    """SELECT url FROM queue AS q
                    WHERE NOT EXISTS(SELECT 1 FROM requests WHERE url=q.url)
                    ORDER BY weight DESC,seq LIMIT ?""",
                    (min(16, args.requests - counter),),
                ).fetchall()
                if not batch:
                    print("当前种子处理完成", flush=True)
                    break
                todo = {pool.submit(http.read, link): link for (link,) in batch}
                for task in as_completed(todo):
                    status, data = task.result()
                    if status == "defer":
                        continue
                    if status in ("403", "429", "401", "503"):
                        print("站点状态", status, flush=True)
                        if status in ("403", "401"):
                            for f in todo:
                                f.cancel()
                            return
                        continue
                    counter += 1
                    status = store_response(target, args.site, todo[task], status, data)
                    streak = (
                        streak + 1 if status not in ("200", "404", "301", "302") else 0
                    )
                    if counter % 50 == 0 or counter == 1:
                        print(
                            counter,
                            *target.stats(),
                            round(time.monotonic() - start, 1),
                            status,
                            flush=True,
                        )
                if streak >= 8:
                    transient = status.endswith(("Timeout", "Error"))
                    if not transient or recoveries >= 5:
                        print("连续异常", status, flush=True)
                        return
                    pause = 60 * (2**recoveries)
                    recoveries += 1
                    print("网络异常，暂停秒数", pause, flush=True)
                    time.sleep(pause)
                    streak = 0
    finally:
        print("本次结束", args.site, counter, target.stats(), flush=True)
        if http is not None:
            http.close()
        target.close()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("site", choices=tuple(HOST))
    parser.add_argument("directory", type=Path)
    parser.add_argument("--import-list", nargs="*", default=[], type=Path)
    parser.add_argument("--map-file", type=Path, help="官方公开地图索引的本地副本")
    parser.add_argument("--map-count", type=int, default=251)
    parser.add_argument(
        "--tech-sections", action="store_true", help="在公开列表中优先发现软件工程作者"
    )
    parser.add_argument("--workers", type=int, choices=[1, 2, 3], default=2)
    parser.add_argument("--interval", type=float, default=1.2)
    parser.add_argument("--target", type=int, default=1073741824)
    parser.add_argument("--requests", type=int, default=100000)
    options = parser.parse_args()
    if (
        options.interval < 1
        or options.target < 1
        or options.requests < 1
        or not 1 <= options.map_count <= 251
    ):
        parser.error("请求间隔不得少于一秒，采集目标必须为正")
    collect(options)
