#!/bin/bash
# 复用 Compose 中的监听、分区和 KRaft 设置，仅格式化新的隔离卷。
set -euo pipefail
cd /opt/kafka
export KAFKA_HEAP_OPTS="-Xms256m -Xmx512m"
cat >/tmp/xns-server.properties <<EOF
process.roles=$KAFKA_PROCESS_ROLES
node.id=$KAFKA_NODE_ID
controller.quorum.voters=$KAFKA_CONTROLLER_QUORUM_VOTERS
controller.listener.names=$KAFKA_CONTROLLER_LISTENER_NAMES
listeners=$KAFKA_LISTENERS
advertised.listeners=$KAFKA_ADVERTISED_LISTENERS
listener.security.protocol.map=$KAFKA_LISTENER_SECURITY_PROTOCOL_MAP
inter.broker.listener.name=$KAFKA_INTER_BROKER_LISTENER_NAME
auto.create.topics.enable=false
offsets.topic.replication.factor=1
transaction.state.log.replication.factor=1
transaction.state.log.min.isr=1
group.initial.rebalance.delay.ms=0
log.dirs=$KAFKA_LOG_DIRS
EOF
if [ ! -e "$KAFKA_LOG_DIRS/meta.properties" ]; then
    cluster_id="$(bin/kafka-storage.sh random-uuid)"
    bin/kafka-storage.sh format -t "$cluster_id" -c /tmp/xns-server.properties
fi
exec bin/kafka-server-start.sh /tmp/xns-server.properties
