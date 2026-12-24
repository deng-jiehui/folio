#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
compose=(docker compose -p folio-lab -f deploy/docker-compose.yaml -f deploy/lab.yaml)
case "${1:-}" in
  up)
    docker volume create "${LAB_MOD_CACHE:-folio-lab-mod}" >/dev/null
    docker volume create "${LAB_BUILD_CACHE:-folio-lab-build}" >/dev/null
    "${compose[@]}" up -d --wait
    "${compose[@]}" exec -T kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server 127.0.0.1:9092 \
      --create --if-not-exists --topic folio.events --partitions 6 --replication-factor 1
    "${compose[@]}" exec -T kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server 127.0.0.1:9092 \
      --create --if-not-exists --topic folio.events.dlq --partitions 1 --replication-factor 1 --config max.message.bytes=2097152
    "${compose[@]}" exec -T kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server 127.0.0.1:9092 \
      --create --if-not-exists --topic folio.cleanup --partitions 6 --replication-factor 1
    make bucket-init COMPOSE="${compose[*]}"
    ;;
  run) shift; "${compose[@]}" run --rm --no-deps -T runner "$@" ;;
  down) "${compose[@]}" down -v ;;
  *) echo '用法：bash scripts/lab.sh up | run <命令> | down' >&2; exit 2 ;;
esac
