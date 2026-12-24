#!/usr/bin/env bash
# 只接入 scripts/lab.sh 创建的隔离网络，编译结果留在临时目录。
set -euo pipefail
cd "$(dirname "$0")/.."
image=${LAB_GO_IMAGE:-golang:1.26.8}
mkdir -p tmp/load-lab
base=(docker run --rm --network container:folio-lab-mysql-1
      -v "$PWD:/app:ro" -v "$PWD/tmp/load-lab:/lab" -w /app -e GIN_MODE=release)
case "${1:-}" in
  build)
    # 仅对实验副本打补丁。对照组仍检查可见性、查作者和计数、签发正文地址。
    trap 'rm -f tmp/load-lab/direct.go' EXIT
    patch --batch --fuzz=0 -o tmp/load-lab/direct.go internal/post/cache.go < scripts/load-direct.patch
    "${base[@]}" --cpus=4 -m 8g -e GOMAXPROCS=4 -e GOFLAGS=-buildvcs=false \
      -v "${LAB_MOD_CACHE:-folio-lab-mod}:/go/pkg/mod" -v "${LAB_BUILD_CACHE:-folio-lab-build}:/root/.cache/go-build" \
      "$image" sh -ec '
        go test -c -tags lab -o /lab/test ./cmd/api
        go build -o /lab/ ./cmd/api ./cmd/worker
        go build -overlay scripts/load-direct.json -o /lab/direct ./cmd/api
      ' ;;
  api|direct|worker)
    cpus=2
    if [[ $1 == worker ]]; then cpus=1; fi
    "${base[@]}" --name "folio-lab-$1" -d --cpus="$cpus" -m 1g -e GOMAXPROCS="$cpus" "$image" "/lab/$1" ;;
  *)
    "${base[@]}" --cpus=2 -m 1g -e GOMAXPROCS=2 -e FOLIO_LAB=1 -e LOAD_CASE="$*" "$image" \
      /lab/test -test.v -test.timeout=30m -test.run='^TestLoadLab$' ;;
esac
