#!/usr/bin/env bash
# 在独立开发环境演练 Kafka 停机。期间发布成功，恢复后等待消息发送和搜索索引更新。
. "$(dirname "$0")/lib.sh"
trap stop_all EXIT
start_all
TOKEN=$(login drill-kafka@example.com)
trap 'compose start kafka >/dev/null || true; stop_all' EXIT
compose stop kafka >/dev/null
P=$(publish "$TOKEN" 'Kafka 停机时发布' '# 正文')
uuid_pattern='^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$'
[[ $P =~ $uuid_pattern ]]
count_messages() { mysql "SELECT COUNT(*) FROM outbox WHERE aggregate_id = UUID_TO_BIN('$P') AND sent_at $1"; }
[[ $(count_messages 'IS NULL') = 1 ]]
say '发布已提交，消息等待 Kafka 恢复。'
compose start kafka >/dev/null
wait_until 120 'in_search "$P" && [[ $(count_messages "IS NOT NULL") = 1 ]]'
say '消息已确认发送，笔记已进入搜索索引。'
