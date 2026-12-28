"""开源中国公开 Markdown。按页面标注的发表时间入选，拒收广告外链和缺失原文。"""

import re
from collections import Counter
from datetime import datetime, timedelta, timezone
from html import escape

from harvest import article, limit_link, recent, stamp, xml_root

ROOT = "https://my.oschina.net/sitemap.xml"
SOURCE = re.compile(
    r"^# (?P<title>[^\n]+)\n+> Source: (?P<url>https://my\.oschina\.net/\S+)\n+"
    r"\*\*\[(?P<author>[^\]]+)\]\(https://my\.oschina\.net/[^)\n]+\) · "
    r"(?P<date>\d{4}-\d\d-\d\d \d\d:\d\d)\*\*\n+"
)
AD = re.compile(
    r"(?i)招商|直销|年度经营|项目商业化|商业化增值|平台商业化|口碑如何|优质服务商|"
    r"一站式供应|定制哪家|火热推荐|促销|日报|周报|(?<![a-z])[\w.-]+\.(?:com|cn|net)/\d+\.s?html"
)
LINKS = re.compile(r"(?i)(?<!\w)(?:www\.|[\w-]+\.[\w-]+\.(?:cn|com|net|biz)/)")
URL = re.compile(r"(?i)!?\[([^\]\n]*)\]\(https?://[^)\s]*\)")
TEASER = re.compile(r"(?:\.{3}|…+)$")
CST = timezone(timedelta(hours=8))


def sitemap(data):
    for child in xml_root(data):
        url = child.findtext("{*}loc", "")
        m = re.search(r"/sitemap-blogs-(\d+)\.xml\?page=(\d+)$", url)
        if m and int(m[1]) <= 3 and limit_link("osc", url):
            yield url, 320 - int(m[1]) * 80


def links(data):
    authors = Counter()
    found = []
    for child in xml_root(data):
        url = child.findtext("{*}loc", "")
        when = child.findtext("{*}lastmod", "")[:10]
        if (
            "/blog/" not in url
            or not limit_link("osc", url)
            or not recent(when + "T00:00:00Z")
        ):
            continue
        owner = url.split("/blog/")[0]
        found.append((when, owner, url))
    for when, owner, url in sorted(found, reverse=True):
        authors[owner] += 1
        if authors[owner] > 48:
            continue
        # 先查有固定专栏地址的作者，再处理通用账号地址。单个作者不占满队列。
        priority = 195 if "/u/" not in owner else 110
        priority += int(when[5:7]) - min(16, authors[owner] // 2)
        yield url + ".html.md", priority


def sections(body):
    out = []
    fence = ""
    lines = []
    for raw in body.splitlines():
        line = raw.strip()
        if fence:
            if line.startswith(fence) and not line.strip(fence[0]):
                out.append("<pre>" + escape("\n".join(lines)) + "</pre>")
                lines.clear()
                fence = ""
            else:
                lines.append(raw)
            continue
        match = re.match(r"^(`{3,}|~{3,})", line)
        if match:
            fence = match[1]
            continue
        if not line or line.startswith("!["):
            continue
        text = URL.sub(r"\1", line)
        text = re.sub(r"^(?:#{1,6}|>)\s*", "", text)
        text = text.replace("**", "").replace("`", "").strip()
        if text:
            out.append("<p>" + escape(text) + "</p>")
    return "".join(out)


def single(url, data):
    text = data.decode("utf-8-sig").replace("\r\n", "\n")
    head = SOURCE.match(text)
    if not head or head["url"] + ".html.md" != url:
        return None
    date = stamp(datetime.strptime(head["date"], "%Y-%m-%d %H:%M").replace(tzinfo=CST))
    if not recent(date) or AD.search(text[:1000]) or AD.search(text[-640:]):
        return None
    parts = text[head.end() :].strip().split("\n\n")
    tags = []
    if parts and parts[0].startswith("Tags:"):
        tags = re.findall(r"`([a-zA-Z0-9_.+#-]{1,20})`", parts.pop(0))
    if parts and TEASER.search(parts[0].strip()):
        parts.pop(0)
    body = "\n\n".join(parts)
    if len(LINKS.findall(URL.sub("", body))) >= 5 or body.count("http") > 55:
        return None
    return article(
        "osc", head["url"], head["author"], head["title"], date, tags, sections(body)
    )


def parse_public(url, data):
    if not limit_link("osc", url):
        raise ValueError("非公开博客地址")
    if url == ROOT:
        return list(sitemap(data)), []
    if "/sitemap-blogs-" in url:
        return list(links(data)), []
    obj = single(url, data)
    return [], [obj] if obj else []
