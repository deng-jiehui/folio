# Folio

学习笔记社区的 Go 后端。作者可以发布带图片的 Markdown 笔记，修改期间读者仍然看到上次发布的版本。读者可以按标签筛选最新笔记、查看近期热门、搜索关键词，也可以点赞、收藏、关注作者和查看最近浏览。

## 核心设计

| 场景 | 做法 |
|---|---|
| 内容发现 | ES 按首次发布时间和笔记 ID 倒序选出一页笔记，支持按标签筛选。后台每小时按最近 30 天首次发布的公开笔记篇数选出前 10 个活跃标签。近期热门取前 100 名，Redis 保存版本化榜单 |
| 关键词搜索 | 按内容相关性排序，和首页、标签页共用公开详情缓存。ES 命中片段与缓存版本不一致时批量查主库，仍不一致就跳过。个人互动状态按页查 MySQL |
| 按作者和标签浏览 | 「我的关注」按关注时间展示作者，选中后与作者主页共用公开笔记列表。标签浏览由 ES 精确匹配标签，按时间排序，组装卡片时再核对当前可见性和标签 |
| 公开详情反复读取 | 读者命中 Redis 公开详情时无需查库，作者看自己的笔记仍查主库。转私密或删除后，旧公开版可能短暂可读 |
| 发布后继续编辑 | 作者单独保存修改稿，提交时校验编辑版本，在同一事务中更新发布版并写入变更消息。替换正文时还要记录旧文件名，供后台回收 |
| 异步消息与可靠投递 | 两类消息共用 outbox，后台按类型发往不同的 Kafka 主题。搜索和缓存组分别读取变更消息，清理组读取到期的清理消息 |
| 笔记正文和图片上传 | 客户端直传到私有桶的临时路径，api 校验后写入正式对象。读取时先查权限，再签发两分钟有效的地址 |
| 用户关系和认证 | MySQL 保存关注、点赞与收藏。接口按关系唯一键判重，JWT 双令牌和 Redis 支持会话刷新与撤销 |

```mermaid
flowchart LR
    Client[客户端] --> API[Go API]
    Client -->|预签名地址直传| MinIO[(MinIO)]
    API --> MySQL[(MySQL)]
    API --> Redis[(Redis)]
    API --> ES[(Elasticsearch)]
    MySQL -->|轮询 outbox| Publisher[后台转发任务]
    Publisher --> Kafka[[Kafka topic：folio.events]]
    Publisher -->|到期转发| CleanupTopic[[folio.cleanup]]
    CleanupTopic --> Cleanup[清理消费组] --> MinIO
    Cleanup -->|分批清理互动| MySQL
    Kafka --> Search[搜索消费组] --> ES
    Kafka --> Cache[缓存消费组] --> Redis
    Search -->|隔离异常消息| DLQ[[folio.events.dlq]]
    Cache -->|隔离异常消息| DLQ
    Cleanup -->|目标异常或重试耗尽| DLQ
    API -->|校验文件并另存| MinIO
    Search -->|读正文| MinIO
```

## 本地启动

需要 Docker Compose 和 `go.mod` 中指定的 Go 版本。先执行 `make deps-up` 初始化依赖，再在两个终端分别运行 `make run-api` 和 `make run-worker`。API 监听 `:8080`。

首页使用 `GET /api/v1/feed/latest`，可传 `tag` 精确筛选所有时间的公开笔记。`GET /api/v1/feed/tags` 返回近期活跃标签名数组（`tags`），`GET /api/v1/feed/hot` 返回全站近期热门。翻页传回上一页的 `cursor`，刷新或切换标签时从第一页开始。搜索使用 `GET /api/v1/search`，支持关键词 `q`、标签 `tag` 或两者组合。登录后可用 `GET /api/v1/users/me/recently-viewed` 查看最近 20 篇浏览记录。

`GET /api/v1/users/me/drafts` 按最后保存时间返回新稿和修改稿，`published_at` 为空表示尚未发布。`GET /api/v1/users/me/posts` 按原始创建时间返回作者已发布的笔记，每条都标明 `visibility`（`public` 或 `private`）。两个入口各自使用返回的 `next_cursor` 作为下一次查询的 `cursor`。

创建草稿返回 `id` 和 `edit_version`。用 `GET /api/v1/posts/:id/edit` 读取当前稿件。正文有变化时，先申请上传地址并直传 Markdown，再把申请时返回的 `object_key` 和其他改动一起提交到 `PATCH /api/v1/posts/:id`。示例中的对象名和版本号要换成实际返回值。

```json
{"title":"数据库索引","object_key":"uploads/posts/<笔记 ID>/<文件名>.md","edit_version":1}
```

新稿和修改稿都用同一接口。未提交的字段保留原值，只改标题无需上传。保存成功后沿用响应中的新版本。缺少版本返回 400，提示需要提供编辑版本。版本冲突返回 409，提示重新读稿。保存超时后，先重新读稿，下载正文并与本地内容比较，同时核对其他提交字段。单独确认图片无需版本号。

**接口变更。** 正文保存只接受上传申请返回的临时 `object_key`。每次保存正文都会生成新的正式文件名。读稿和写入响应不再提供 `object_key`，请用 `content_url` 下载正文。图片确认仍原样提交上传申请返回的图片对象名。

首次发布调用 `POST /api/v1/posts/:id/publish`，例如 `{"visibility":"private","edit_version":2}`。使用最后保存的版本号，选择 `public` 或 `private`。重复首发返回当前发布版，不会再次设置权限。

发布修改用 `POST /api/v1/posts/:id/edit/publish`，请求体带 `edit_version`。放弃修改稿用 `DELETE /api/v1/posts/:id/edit?edit_version=…`。已发布笔记的可见性单独 PATCH，只提交 `visibility`，立即生效。

`DELETE /api/v1/posts/:id` 直接删除新稿，已发布笔记则移入回收站，丢弃未发布的修改。`GET /api/v1/users/me/trash` 按删除时间倒序翻页，`visibility` 表示删除前的可见性。使用列表返回的 `edit_version` 调用 `POST /api/v1/posts/:id/restore?edit_version=…` 按原可见性恢复，或 `DELETE /api/v1/posts/:id/permanent?edit_version=…` 彻底删除。满 30 天后不可恢复。永久删除会异步清理文件和互动。

修改密码时若收到 503 和 `password_changed_logout_failed`，说明密码已修改，旧会话可能仍然有效。请使用新密码登录并重试全端下线，避免重复提交改密请求。

`configs/folio.yaml` 中的 `worker.outbox_concurrency` 控制每个后台任务进程的转发并发数，仓库配置为 `2`。`worker.outbox_retention` 控制已发送记录的保留期，仓库配置为 `24h`。`worker.search_consumers` 和 `worker.cache_consumers` 分别控制搜索组和缓存组的消费者实例数，仓库配置各为 `2`。清理组有一个实例，处理单份正文和整篇笔记的清理消息。这些消息写入发件箱 10 分钟后才可领取。修改配置后重启后台任务进程生效。

查看消息积压用 `make event-lag`，转发与消费耗时看 `worker` 每 30 秒打印的 `message pipeline`。本地可在独立网络和数据卷里运行可复现实验，不需要停止开发服务。

## 死信重放

`make deps-up` 会创建变更主题 `folio.events`、清理主题 `folio.cleanup` 和共享死信主题 `folio.events.dlq`。已有环境也要先补建主题，再启动新版 worker。出现 `message quarantined` 日志时，用 `dlq_partition` 和 `dlq_offset` 定位死信。下面以死信分区 0、位点 17 为例，数字要换成日志里的值。

```bash
go run ./cmd/dlq -partition 0 -offset 17
```

默认只查看，`value` 是 Base64 编码的原始字节。核对原消费组、主题、分区和位点，避免重复处理同一来源。修复正文或索引映射后，在原命令末尾加 `-apply`，工具只执行一次原组的处理逻辑，失败时返回非零退出码。搜索重放与正常消费可能同时写同一文档，重放后核对索引和主库版本。

原消息无法解析时，先依据原始记录修复消息 JSON，放在 `tmp/` 下。加 `-event tmp/repaired.json` 预览修复结果，确认后再加 `-apply`。工具核对消息类型、原主题和原消费组。清理组重放会实际删除文件或互动关系，执行前要核对目标笔记 ID、对象名和当前引用。重放不会改变业务消费位点，也不会删除死信。死信受 Kafka 保留期限制，成功记录见 `dead letter replayed` 日志。

## 从旧版升级

新库首次启动通过 `deploy/mysql/init.sql` 建表，无需迁移。已有库先停写、停掉旧 worker 并备份数据库和对象桶。升级期间不要混用两版转发任务，旧程序无法识别清理主题。

### 已有回收站和两张清理任务表

确认存在 `post_content_cleanup`、`post_purges` 以及支持 `available_at` 和 `claim_token` 的 `outbox`。执行 `make deps-up` 补建清理主题，运行下列脚本，把未完成的清理任务移入 outbox，统一从迁移时起延后 10 分钟投递。已完成记录不再参与处理。

```bash
docker compose -f deploy/docker-compose.yaml exec -T mysql mysql -uroot -proot < deploy/mysql/migrate-cleanup.sql
```

核对迁入数量及文件名后，同步升级客户端、API 和 worker。旧表不再读写，脚本保留表结构。下面的历史升级步骤仅适用于更早版本，需先使用提交 `230042b` 的初始化脚本和配套迁移，把数据库升级到有回收站的版本，再按本节迁移清理任务。

### 已有独立草稿箱，发布表仍有 `status`

停写并备份数据库和对象桶，执行 `make db-init` 补建清理任务表。按列名判断前两条命令是否需要执行。有 `initial_visibility` 才执行第一条，有 `initial_version` 才执行第二条。最后执行一次回收站迁移。已删除的新稿会进入永久清理队列，历史删除的发布版从迁移日起保留 30 天。启动前同步更新客户端。

```bash
docker compose -f deploy/docker-compose.yaml exec -T mysql mysql -uroot -proot < deploy/mysql/drop-draft-visibility.sql
docker compose -f deploy/docker-compose.yaml exec -T mysql mysql -uroot -proot < deploy/mysql/rename-draft-version.sql
docker compose -f deploy/docker-compose.yaml exec -T mysql mysql -uroot -proot < deploy/mysql/migrate-trash.sql
```

### 从 `post_edits` 升级到独立草稿箱

暂停 API、worker 和其他写入，备份数据库。先运行 `make db-init` 补建空的 `post_drafts`，再执行一次迁移。

```bash
docker compose -f deploy/docker-compose.yaml exec -T mysql mysql -uroot -proot < deploy/mysql/migrate-drafts.sql
```

脚本直接迁移到回收站版本，无需再执行上一节。保留原 ID 和编辑版本，已删除新稿进入永久清理队列。历史删除的发布版从迁移日起保留 30 天。旧修改稿沿用发布记录的更新时间。核对稿件数量、清理队列和私密权限后再启动服务。旧修改稿表保留为 `post_edits_archive`。脚本包含 DDL，中断后先检查已完成步骤，不能直接重跑。

### 更早的文件上传版本

尚未引入 `post_edits` 的旧库需先使用支持该表的旧版本完成本节升级，再按上节迁移草稿。已有数据卷升级前先备份 MySQL 和对象桶，暂停 api 和后台任务进程，等旧的直传签名过期（最长 10 分钟）。检查 `SHOW COLUMNS FROM posts`，只在旧表缺这两列时执行一次。

```sql
ALTER TABLE posts
    ADD COLUMN edit_version BIGINT UNSIGNED NOT NULL DEFAULT 1,
    ADD COLUMN revision BIGINT UNSIGNED NOT NULL DEFAULT 1;
```

1. `make db-init` 补建 `post_edits`。把 `minio.public_base_url` 改为客户端能访问的 API 源地址，包含协议、主机和端口。`minio.upload_url` 仍是用于签名的 S3 入口。
2. 旧封面和 Markdown 若引用了匿名桶地址，先把本篇的 `…/folio/posts/<ID>/<图片名>` 改为 `<api 地址>/api/v1/posts/<ID>/images/<图片名>`。旧图可保留原 key，正文修改后要同步 `content_size`。外部图片不能直接用作新封面。此步骤需要按现有数据迁移，重新运行种子导入会跳过同名笔记。
3. 执行 `make bucket-init` 关闭匿名读取，并导入 `uploads/` 的一天过期规则。此命令替换开发桶的生命周期配置；已有自定义规则时先合并。新客户端上传图片后要 `PUT /images` 确认，并使用 `image_url`，不再读取 `public_url`。
4. 旧 `folio_posts_v2` 缺少 `revision`。确认笔记与文件已完整备份后，在维护窗口移除这一可重建的物理索引，再启动新版 `worker`。它从主库和 MinIO 回灌并发布读别名 `folio_posts_read`。核对检索结果、匿名直读被拒绝和签名下载后恢复 api 流量。不要清空业务卷。

已有数据库的 `post_favorites` 表缺少 `created_at` 时，在启用「我的收藏」前执行一次以下变更。原有收藏关系会保留，历史记录以变更表结构时的时间作为排序时间。

```sql
ALTER TABLE post_favorites
    ADD COLUMN created_at DATETIME(3) NOT NULL DEFAULT (UTC_TIMESTAMP(3)),
    ADD KEY idx_user_created (user_id, created_at, post_id);
```

## 文档

- 项目学习和面试复习从[设计总览](design/00-overview.md)开始。各篇沿业务流程介绍实现、设计取舍、并发与故障处理。
- `docs/` 收录实测数据、项目进度和关键决策。尚未实施的方案见[后续计划](PLAN.md)。
