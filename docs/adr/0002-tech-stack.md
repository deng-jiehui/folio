# ADR-0002：技术栈

- 状态：已采纳

## 背景

语言确定为 Go。项目的难点在数据流、一致性与缓存，不在框架本身，因此选型的标准是：**主流、代码直白、能把关键语义（SQL、Lua、提交位点）摆在明面上**。

## 决策

| 用途 | 选型 | 理由 |
|---|---|---|
| Web 框架 | Gin | 最主流，资料多；SSE 用`c.Stream`即可 |
| MySQL | 8.4 LTS，sqlx + 手写 SQL | 索引设计与 SQL 一目了然 |
| outbox 转发 | Go worker 批量轮询 | 按配置启动转发任务，用 `SKIP LOCKED` 分批领取，Kafka 确认后凭领取凭证更新发送状态 |
| Redis | 8.2，go-redis v9 | String、Hash 和 Lua 用于缓存、会话与限流 |
| Kafka | 单节点 KRaft，franz-go | 纯 Go；手动提交位点、按 key 分区、批量生产的控制都很直接 |
| 搜索 | Elasticsearch 8 + IK 分词插件，go-elasticsearch v8 | 中文全文检索与排序；查询 DSL 按官方文档的 JSON 形状书写 |
| 对象存储 | MinIO，minio-go | 兼容 S3，本地可跑；预签名直传的用法与云厂商的对象存储一致 |
| 合并并发回源 | golang.org/x/sync/singleflight | 标准实现 |
| 令牌桶 | 手写 Lua | 代码很短，语义完全可见 |
| ID | UUIDv7（google/uuid）、MySQL 自增 | 笔记和消息在应用进程内发号，用户和关注行继续由 MySQL 分配 |
| 密码 | golang.org/x/crypto/bcrypt | — |
| JWT | golang-jwt/jwt v5 | — |
| 配置 | YAML 文件（yaml.v3）+ 环境变量覆盖密钥 | 只在启动时加载为类型化配置，没有运行时修改的需求 |
| 日志 | 标准库`slog` | — |
| 运行环境 | Docker Compose | 依赖多，统一一键启动 |

## 备选方案

| 选项 | 备选 | 不选的原因 |
|---|---|---|
| 数据访问 | GORM | ORM 会隐藏关键 SQL 与索引的使用 |
| 对象存储 | 直接用云厂商 OSS | 需要账号与网络，不便本地复现；minio-go 的接口可平移 |

## 后果

- Elasticsearch 需要自建镜像安装 IK 插件，插件版本必须与 ES 版本严格一致。
- MinIO 官方已不再公开分发 Docker 镜像，本地使用同一版本的社区构建`milvusdb/minio:RELEASE.2024-12-18T13-15-44Z`（内含`minio`与`mc`）。代码只依赖 S3 接口，换成其他兼容 S3 的实现不影响业务代码。
