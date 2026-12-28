"""从固定基线生成诊断专用 Go overlay，不给普通构建增加接口或诊断头。"""

import argparse
import functools
import subprocess
from pathlib import Path

from local import ROOT, save, sha

REV = "892e2d29e84cc6c573dba567e2456d1d6c3c479e"
OPTIONS = (
    "baseline",
    "totals",
    "cache",
    "both",
    "nohighlight",
    "current",
    "transport",
    "sqlidle",
    "drain",
    "ports",
    "pool40",
)
INFRA = "internal/infra/deps.go"
UTIL = "internal/esutil/esutil.go"
SERVICE = "internal/search/service.go"
PAIR = "internal/search/pair.go"
HANDLER = "internal/search/handler.go"
FEED = "internal/feed/service.go"
POST = "internal/post/feed.go"
CLIENT = "scripts/scale/bench/workload.go"


def read(name):
    return (ROOT / name).read_text(encoding="utf-8")


@functools.cache
def base(name):
    # 只从本地仓库中的指定提交读取受控变量对应的原文件。
    cmd = ["git", "-c", "safe.directory=" + ROOT.as_posix(), "show", REV + ":" + name]
    return subprocess.check_output(cmd, cwd=ROOT).decode().replace("\r\n", "\n")


def change(src, old, new):
    if src.count(old) != 1:
        raise ValueError("源码与实验不匹配，检查 " + old[:60])
    return src.replace(old, new)


def time_call(src, line, stage, end=""):
    stop = "stop" + stage
    begin = stop + " := trace.End(ctx, trace." + stage + ")\n"
    if not end:
        return change(src, line, begin + line + "\n" + stop + "()")
    src = change(src, line, begin + line)
    return change(src, end, stop + "()\n" + end)


def traced(files):
    for path in [SERVICE, HANDLER, FEED, POST]:
        files[path] = change(
            files.get(path) or read(path),
            "import (",
            'import (\n"folio/scripts/assessment/trace"',
        )
    text = change(
        files[HANDLER],
        "page, err := h.svc.searchPage(c.Request.Context(),",
        "ctx, lab := trace.Begin(c.Request.Context())\n"
        "page, err := h.svc.searchPage(ctx,",
    )
    files[HANDLER] = change(
        text,
        "c.JSON(http.StatusOK, page)",
        'c.Header("X-Lab-Us", lab.Header())\nc.JSON(http.StatusOK, page)',
    )
    expr = "resp, _, err = s.keyword(ctx, q, tag, requestID)"
    text = change(
        files[SERVICE],
        "type searchResponse struct {",
        'type searchResponse struct {\nTook int64 `json:"took"`',
    )
    text = time_call(text, expr, "Search")
    files[SERVICE] = change(
        text, "stopSearch()", "stopSearch()\ntrace.Took(ctx, resp.Took)"
    )
    left, marker, right = files[FEED].partition("func (s *Service) DiscoveryItems")
    right = time_call(
        right, "details, err := post.CachedDetails(ctx, s.rdb, viewer, ids)", "Redis"
    )
    right = time_call(right, "visible, err := s.posts.PublicPosts(ctx, ids)", "MySQL")
    right = time_call(
        right, "if len(missing) != 0 {", "Refill", "items := make([]Item, 0, len(ids))"
    )
    files[FEED] = (
        left
        + marker
        + change(
            right, "stopRefill()", "stopRefill()\ntrace.Missing(ctx, len(missing))"
        )
    )
    files[POST] = change(
        files[POST],
        "posts := make(map[idgen.ID]*Post, len(rows))",
        "trace.Pool(ctx, s.db.Stats())\nposts := make(map[idgen.ID]*Post, len(rows))",
    )
    text = change(
        read(CLIENT),
        "type sample struct {",
        'type sample struct {\nTrace string `json:"trace,omitempty"`',
    )
    files[CLIENT] = change(
        text,
        "s.Hits, err = validate(q, data)",
        's.Trace = res.Header.Get("X-Lab-Us")\ns.Hits, err = validate(q, data)',
    )


def sources(variant, profiling):
    if variant not in OPTIONS:
        raise ValueError("没有该实验")
    files = {}
    if variant == "pool40":
        code = change(
            read(INFRA),
            "SetMaxOpenConns(cfg.MySQL.MaxOpenConns)",
            "SetMaxOpenConns(40)",
        )
        files[INFRA] = change(
            code, "SetMaxIdleConns(cfg.MySQL.MaxIdleConns)", "SetMaxIdleConns(40)"
        )
    elif variant != "current":
        files = {path: base(path) for path in (SERVICE, PAIR, INFRA, UTIL)}
        # 历史主查询没有排序指纹，候选和消费它的回答入口需同步回到相同接口。
        if (ROOT / "internal/search/titles.go").exists():
            for path in ("internal/search/candidates.go", "internal/answer/engine.go"):
                files[path] = base(path)
        for name in ("highlight", "titles", "expansion"):
            path = f"internal/search/{name}.go"
            if (ROOT / path).exists():
                files[path] = "package search\n"
    if variant in ("transport", "ports"):
        code = change(files[INFRA], "import (", 'import (\n"net/http"')
        files[INFRA] = change(
            code,
            "es, err := elasticsearch.NewClient(elasticsearch.Config{",
            "tr := http.DefaultTransport.(*http.Transport).Clone()\n"
            "tr.MaxIdleConnsPerHost = 64\n"
            "es, err := elasticsearch.NewClient(elasticsearch.Config{Transport: tr,",
        )
    if variant in ("sqlidle", "ports"):
        files[INFRA] = change(
            files[INFRA],
            "SetMaxIdleConns(cfg.MySQL.MaxIdleConns)",
            "SetMaxIdleConns(cfg.MySQL.MaxOpenConns)",
        )
    elif variant not in ("current", "pool40"):
        # 本机隔离站由 community.ps1 按当前模板生成配置，历史对照固定原值。
        files[INFRA] = change(
            files[INFRA],
            "SetMaxIdleConns(cfg.MySQL.MaxIdleConns)",
            "SetMaxIdleConns(10)",
        )
    if variant in ("drain", "ports"):
        files[UTIL] = change(
            files[UTIL],
            "defer func() { _ = res.Body.Close() }()",
            "defer func() { _, _ = io.Copy(io.Discard, "
            "res.Body); _ = res.Body.Close() }()",
        )
    if variant in ("totals", "both"):
        files[SERVICE] = change(
            files[SERVICE],
            '"docvalue_fields":',
            '"track_total_hits": false,\n"docvalue_fields":',
        )
    if variant in ("cache", "both"):
        txt = change(
            files[PAIR],
            "var result searchResponse",
            "var result searchResponse\nvar cache *bool\n"
            'if query["highlight"] != nil && query["search_after"] == nil '
            "{cache = new(true)}",
        )
        files[PAIR] = change(
            txt,
            "AllowPartialSearchResults: new(false)",
            "RequestCache: cache, AllowPartialSearchResults: new(false)",
        )
    if variant == "nohighlight":
        files[PAIR] = change(
            files[PAIR],
            "var result searchResponse",
            'var result searchResponse\ndelete(query, "highlight")',
        )
    if profiling:
        traced(files)
    return files


def build(directory, variant, trace):
    directory.mkdir(parents=True, exist_ok=False)
    files = sources(variant, trace)
    mapping = {}
    for name, text in files.items():
        dest = directory / name
        dest.parent.mkdir(parents=True, exist_ok=True)
        dest.write_text(text, encoding="utf-8", newline="\n")
        mapping[str(ROOT / name)] = str(dest)
    overlay = directory / "overlay.json"
    save(overlay, {"Replace": mapping})
    args = ["go", "build", "-buildvcs=false"]
    if files:
        args.append("-overlay=" + str(overlay))
    binaries = {}
    for service, package in (("api", "./cmd/api"), ("bench", "./scripts/scale/bench")):
        path = directory / (service + ".exe")
        subprocess.run([*args, "-o", str(path), package], cwd=ROOT, check=True)
        binaries[service] = sha(path)
    save(
        directory / "version.json",
        {
            "variant": variant,
            "trace": trace,
            "binaries": binaries,
            "files": {name: sha(src) for name, src in files.items()},
        },
    )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("variant", choices=OPTIONS)
    parser.add_argument("directory", type=Path)
    parser.add_argument("--trace", action="store_true")
    args = parser.parse_args()
    build(args.directory.resolve(), args.variant, args.trace)
