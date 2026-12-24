# golangci-lint 通过 Docker 运行，版本锁定在此处。容器内下载依赖使用 GOPROXY（可由环境变量覆盖，如国内网络用 https://goproxy.cn,direct）
GOLANGCI_LINT_IMAGE := golangci/golangci-lint:v2.14.0
GOPROXY ?= https://proxy.golang.org,direct
GOLANGCI_LINT := docker run --rm \
	-v $(CURDIR):/app --tmpfs /app/tmp -w /app -e GOPROXY=$(GOPROXY) \
	-v folio-golangci-cache:/root/.cache \
	-v folio-gomod-cache:/go/pkg/mod \
	$(GOLANGCI_LINT_IMAGE) golangci-lint

COMPOSE := docker compose -f deploy/docker-compose.yaml
CONFIG ?= configs/folio.yaml

# 笔记变更主题与 messaging.PostTopic 一致。
POST_TOPIC := folio.events

.PHONY: help build test test-integration fmt lint tidy clean deps-up deps-down deps-clean db-init bucket-init seed-notes keys run-api run-worker event-lag

help: ## 列出可用目标
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-18s %s\n", $$1, $$2}'

build: ## 构建 api、worker 与死信重放工具
	go build -o bin/api ./cmd/api
	go build -o bin/worker ./cmd/worker
	go build -o bin/dlq ./cmd/dlq

test: ## 运行单元测试
	go test -race -count=1 ./...

test-integration: ## 运行单元测试与集成测试（需先 make deps-up）
	FOLIO_INTEGRATION=1 go test -race -count=1 ./...

fmt: ## 格式化代码
	$(GOLANGCI_LINT) fmt

lint: ## 静态检查
	$(GOLANGCI_LINT) run

tidy: ## 整理依赖
	go mod tidy

clean: ## 清理构建产物
	rm -rf bin

deps-up: ## 启动单机依赖并初始化 Kafka 主题和对象桶
	$(COMPOSE) up -d --build --wait
	$(COMPOSE) exec -T kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:29092 \
		--create --if-not-exists --topic $(POST_TOPIC) --partitions 6 --replication-factor 1
	$(COMPOSE) exec -T kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:29092 \
		--create --if-not-exists --topic $(POST_TOPIC).dlq --partitions 1 --replication-factor 1 --config max.message.bytes=2097152
	$(COMPOSE) exec -T kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:29092 \
		--create --if-not-exists --topic folio.cleanup --partitions 6 --replication-factor 1
	$(MAKE) bucket-init

deps-down: ## 停止 Docker 依赖（保留数据）
	$(COMPOSE) down

event-lag: ## 查看三个消费组每个分区的已提交位点和积压
	$(COMPOSE) exec -T kafka /opt/kafka/bin/kafka-consumer-groups.sh --bootstrap-server 127.0.0.1:9092 --describe --group search-index --group feed-cache --group post-cleanup

deps-clean: ## 停止 Docker 依赖并删除数据卷
	$(COMPOSE) down -v

db-init: ## 重新执行 deploy/mysql/init.sql（建表语句可重复执行，用于在已有数据卷上补建新表）
	$(COMPOSE) exec -T mysql mysql -uroot -proot < deploy/mysql/init.sql

bucket-init: ## 创建私有桶，临时上传一天后由 MinIO 回收
	$(COMPOSE) exec -T minio sh -ec 'mc alias set folio http://127.0.0.1:9000 "$$MINIO_ROOT_USER" "$$MINIO_ROOT_PASSWORD" >/dev/null; mc mb --ignore-existing folio/folio; mc anonymous set none folio/folio; mc ilm rule import folio/folio' < deploy/minio/lifecycle.json

seed-notes: ## 经 api 发布本地 Markdown 种子笔记（需先启动依赖、api 和 worker），参数 DIR=<笔记根目录>
	go run ./cmd/seed-notes -config $(CONFIG) -dir $(DIR)

keys: ## 生成本地 JWT 签名密钥对（已存在时不覆盖）
	@mkdir -p deploy/keys
	@test -f deploy/keys/private.pem || openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out deploy/keys/private.pem
	@test -f deploy/keys/public.pem || openssl rsa -in deploy/keys/private.pem -pubout -out deploy/keys/public.pem

run-api: build keys ## 本地启动 api
	bin/api -config $(CONFIG)

run-worker: build ## 本地启动 worker
	bin/worker -config $(CONFIG)
