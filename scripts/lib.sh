#!/usr/bin/env bash
# 故障演练脚本的公共函数。由 scripts/drill-*.sh 引用，不单独运行。
# 前提：make deps-up 已启动依赖。
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
API=http://127.0.0.1:8080/api/v1
LOG_DIR=$ROOT/tmp
mkdir -p "$LOG_DIR"

say()   { echo "== $*"; }
field() { python3 -I -c "import json,sys;d=json.load(sys.stdin);print(eval('d'+sys.argv[1]))" "$1"; }
compose() { docker compose -f "$ROOT/deploy/docker-compose.yaml" "$@"; }
mysql() { compose exec -T mysql mysql -ufolio -pfolio folio -N -e "$1" 2>/dev/null; }

start_api() {
  (cd "$ROOT" && exec bin/api) >>"$LOG_DIR/drill-api.log" 2>&1 &
  API_PID=$!
  wait_until 30 "kill -0 $API_PID 2>/dev/null && curl -sf http://127.0.0.1:8080/healthz >/dev/null"
}
start_worker() {
  (cd "$ROOT" && exec bin/worker) >>"$LOG_DIR/drill-worker.log" 2>&1 &
  WORKER_PID=$!
  sleep 2
  kill -0 "$WORKER_PID"
}
start_all() {
  if curl -s --max-time 1 -o /dev/null http://127.0.0.1:8080/healthz; then
    echo "8080 端口已有 HTTP 服务，请在独立测试环境运行演练。" >&2
    return 1
  fi
  make -s -C "$ROOT" build keys >/dev/null
  start_api
  start_worker
}
stop_all() {
  local pid
  for pid in ${API_PID:-} ${WORKER_PID:-}; do
    kill -TERM "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  done
}

# wait_until 秒数 条件命令：每 0.1 秒检查一次，成立时返回 0，超时返回 1
wait_until() {
  local deadline=$(( $(date +%s) + $1 )); shift
  until eval "$*"; do
    [ "$(date +%s)" -ge "$deadline" ] && return 1
    sleep 0.1
  done
}

# login 账号：登录并输出 access token；账号不存在时先用日志中的验证码注册
login() {
  local account=$1 body
  body="{\"account\":\"$account\",\"password\":\"password123\"}"
  if ! curl -sf -o /dev/null -H 'Content-Type: application/json' -X POST $API/auth/login -d "$body"; then
    curl -s -o /dev/null -H 'Content-Type: application/json' -X POST $API/auth/codes -d "{\"account\":\"$account\"}"
    sleep 0.3
    local code
    code=$(grep -F "account=$account code=" "$LOG_DIR/drill-api.log" | tail -1 | grep -o 'code=[0-9]*' | cut -d= -f2)
    curl -s -o /dev/null -H 'Content-Type: application/json' -X POST $API/auth/register \
      -d "{\"account\":\"$account\",\"code\":\"$code\",\"password\":\"password123\",\"nickname\":\"drill\"}"
  fi
  curl -s -H 'Content-Type: application/json' -X POST $API/auth/login -d "$body" | field "['tokens']['access_token']"
}

# publish token 标题 正文：走完整的发布流程，输出笔记 ID
publish() {
  local token=$1 title=$2 body=$3 id up draft version changes
  local auth="Authorization: Bearer $token"
  draft=$(curl -fsS -X POST $API/posts -H "$auth") || return 1
  id=$(field "['id']" <<< "$draft")
  version=$(field "['edit_version']" <<< "$draft")
  up=$(curl -fsS -H 'Content-Type: application/json' -X POST $API/posts/$id/uploads -H "$auth" -d '{"kind":"content","content_type":"text/markdown"}') || return 1
  printf '%s' "$body" | curl -fsS -o /dev/null -X PUT --data-binary @- "$(field "['upload_url']" <<< "$up")" || return 1
  changes=$(python3 -c '
import json, sys
print(json.dumps({
    "title": sys.argv[1],
    "edit_version": int(sys.argv[2]),
    "object_key": json.load(sys.stdin)["object_key"],
}))' "$title" "$version" <<< "$up") || return 1
  draft=$(curl -fsS -H 'Content-Type: application/json' -X PATCH $API/posts/$id -H "$auth" -d "$changes") || return 1
  version=$(field "['edit_version']" <<< "$draft")
  curl -fsS -o /dev/null -X POST $API/posts/$id/publish -H "$auth" -H 'Content-Type: application/json' -d "{\"visibility\":\"public\",\"edit_version\":$version}" || return 1
  echo "$id"
}

# in_search 笔记 ID：笔记是否已写入搜索索引。
in_search() { curl -s "http://127.0.0.1:9200/folio_posts_read/_doc/$1" | grep -q '"found":true'; }
