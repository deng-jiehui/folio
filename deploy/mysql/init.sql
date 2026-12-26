-- Folio 表结构。所有建表语句都使用 IF NOT EXISTS，可以重复执行（make db-init）。
-- 数据库与业务账号由 docker-compose 的环境变量创建。

USE folio;

-- 用户 ID 由 MySQL 自增生成。
CREATE TABLE IF NOT EXISTS users (
    id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '用户 ID',
    email         VARCHAR(128) COLLATE utf8mb4_0900_bin NOT NULL COMMENT '统一转为小写的登录邮箱',
    password_hash VARCHAR(72)     NOT NULL COMMENT 'bcrypt 密码哈希',
    nickname      VARCHAR(32)     NOT NULL COMMENT '公开昵称',
    avatar        VARCHAR(512)    NOT NULL DEFAULT '' COMMENT '头像地址',
    bio           VARCHAR(256)    NOT NULL DEFAULT '' COMMENT '个人简介',
    created_at    DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '注册时间',
    updated_at    DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3) COMMENT '账号记录最后更新时间',
    PRIMARY KEY (id),
    UNIQUE KEY uk_email (email)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- 笔记。id 用 UUIDv7（design/03-post.md）。正文是 Markdown，存在对象存储，这里只记对象 key 与大小。
-- 只有首次发布才插入，后续发布保留首次发布时间和当前权限。
CREATE TABLE IF NOT EXISTS posts (
    id                 BINARY(16)      NOT NULL COMMENT '笔记 ID，沿用新稿的 UUIDv7',
    author_id          BIGINT UNSIGNED NOT NULL COMMENT '作者 ID',
    deleted_at         DATETIME(3)     NULL COMMENT '移入回收站的时间，正常发布时为 NULL',
    hidden_at          DATETIME(3)     NULL COMMENT '管理员下架时间',
    visibility         VARCHAR(16)     NOT NULL DEFAULT 'public' COMMENT 'public 公开，private 仅作者可见',
    title              VARCHAR(128)    NOT NULL DEFAULT '' COMMENT '已发布的标题',
    description        VARCHAR(256)    NOT NULL DEFAULT '' COMMENT '列表摘要',
    tags               JSON            NOT NULL COMMENT '标签名数组',
    cover_url          VARCHAR(512)    NOT NULL DEFAULT '' COMMENT '封面图的 Folio 访问地址，空串表示无封面',
    content_key        VARCHAR(256)    NOT NULL DEFAULT '' COMMENT '已发布正文的 MinIO 对象名',
    content_size       INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT '已发布正文的字节数',
    edit_version       BIGINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '首次发布后校验编辑请求的版本号',
    revision           BIGINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '发布内容版本，用于核对搜索结果',
    created_at         DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '最初创建新稿的时间',
    updated_at         DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3) COMMENT '发布行最后更新时间，保存修改稿也会更新',
    published_at       DATETIME(3)     NOT NULL COMMENT '首次发布时间，发布修改时保留',
    PRIMARY KEY (id),
    -- 首页 Feed：已发布、公开的笔记按发布时间倒序，游标为 (published_at, id)
    KEY idx_feed (deleted_at, visibility, published_at, id),
    -- 我的笔记：作者的笔记按创建时间倒序，游标为 (created_at, id)
    KEY idx_author (author_id, deleted_at, created_at, id),
    -- 作者主页和「我的关注」：仅公开笔记，按首次发布时间和 ID 倒序
    KEY idx_author_public (author_id, deleted_at, visibility, published_at, id),
    KEY idx_trash (author_id, deleted_at, id),
    KEY idx_expired (deleted_at, id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- draft_version 仅新稿使用，发布后由 posts 维护编辑版本。
CREATE TABLE IF NOT EXISTS post_drafts (
    post_id       BINARY(16)      NOT NULL COMMENT '笔记 ID，新稿和修改稿沿用同一 UUIDv7',
    author_id     BIGINT UNSIGNED NOT NULL COMMENT '作者 ID',
    draft_version BIGINT UNSIGNED NULL COMMENT '新稿的编辑版本，修改稿为 NULL',
    title         VARCHAR(128)    NOT NULL DEFAULT '' COMMENT '待发布的标题',
    description   VARCHAR(256)    NOT NULL DEFAULT '' COMMENT '待发布的摘要',
    tags          JSON            NOT NULL COMMENT '标签名数组',
    cover_url     VARCHAR(512)    NOT NULL DEFAULT '' COMMENT '封面图的 Folio 访问地址，空串表示无封面',
    content_key   VARCHAR(256)    NOT NULL DEFAULT '' COMMENT '正文的 MinIO 对象名，空串表示尚未上传',
    content_size  INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT '正文字节数',
    created_at    DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '本次草稿创建时间',
    updated_at    DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3) COMMENT '草稿最后保存时间',
    PRIMARY KEY (post_id),
    KEY idx_drafts (author_id, updated_at, post_id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- 消息发件箱（design/02-messaging.md）。笔记变更与对应消息一起提交。
-- worker 把待发送记录转发到 Kafka，定期清理已经确认送达的旧记录。
CREATE TABLE IF NOT EXISTS outbox (
    id           BINARY(16)      NOT NULL COMMENT 'UUIDv7 消息 ID',
    aggregate    VARCHAR(32)     NOT NULL COMMENT '消息所属的实体类型，如 post',
    aggregate_id BINARY(16)      NOT NULL COMMENT '实体 ID，用于构造 Kafka 消息的 key',
    type         VARCHAR(64)     NOT NULL COMMENT '消息类型，如 post.published',
    payload      JSON            NOT NULL COMMENT '消息携带的业务数据',
    created_at   DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '消息写入发件箱的时间',
    available_at DATETIME(3)     NOT NULL DEFAULT (UTC_TIMESTAMP(3)) COMMENT '最早可领取时间',
    claim_token  BINARY(16)      NULL COMMENT '本次领取的凭证',
    sent_at      DATETIME(3)     NULL COMMENT '收到 Kafka 确认的时间，空表示待发送',
    PRIMARY KEY (id),
    KEY idx_available (sent_at, available_at, id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- 点赞和收藏以 MySQL 为准。主键用于按用户查状态，二级索引用于按笔记统计。
CREATE TABLE IF NOT EXISTS post_likes (
    user_id BIGINT UNSIGNED NOT NULL COMMENT '点赞者 ID',
    post_id BINARY(16)      NOT NULL COMMENT '被点赞的笔记 ID',
    PRIMARY KEY (user_id, post_id),
    KEY idx_post (post_id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

CREATE TABLE IF NOT EXISTS post_favorites (
    user_id    BIGINT UNSIGNED NOT NULL COMMENT '收藏者 ID',
    post_id    BINARY(16)      NOT NULL COMMENT '被收藏的笔记 ID',
    created_at DATETIME(3)     NOT NULL DEFAULT (UTC_TIMESTAMP(3)) COMMENT '收藏时间，用于收藏列表排序',
    PRIMARY KEY (user_id, post_id),
    KEY idx_post (post_id),
    KEY idx_user_created (user_id, created_at, post_id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- 关注和粉丝列表分别沿对应方向的索引按关注时间倒序分页。
CREATE TABLE IF NOT EXISTS follows (
    user_id     BIGINT UNSIGNED NOT NULL COMMENT '关注者 ID',
    followee_id BIGINT UNSIGNED NOT NULL COMMENT '被关注者 ID',
    created_at  DATETIME(3)     NOT NULL DEFAULT (UTC_TIMESTAMP(3)) COMMENT '建立关注关系的时间',
    PRIMARY KEY (user_id, followee_id),
    KEY idx_following_page (user_id, created_at, followee_id),
    KEY idx_follower_page (followee_id, created_at, user_id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- 评论仅允许一级与回复。父评论必须属于同一篇文章，写入前由发布行锁串行确认。
CREATE TABLE IF NOT EXISTS post_comments (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    post_id BINARY(16) NOT NULL,
    parent_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
    author_id BIGINT UNSIGNED NOT NULL,
    body VARCHAR(1200) NOT NULL,
    hidden_at DATETIME(3) NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    KEY idx_comment_thread (post_id, parent_id, hidden_at, id),
    KEY idx_comment_page (post_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 仅可信运维人员可以写入管理员名单，注册和改资料接口不接受权限字段。
CREATE TABLE IF NOT EXISTS community_moderators (
    user_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    granted_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS post_reports (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    post_id BINARY(16) NOT NULL,
    comment_id BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 表示举报帖子',
    reporter_id BIGINT UNSIGNED NOT NULL,
    reason VARCHAR(300) NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uk_report (post_id, comment_id, reporter_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 审计记录仅保存对象编号和治理信息，永久删除文章不删除审计。
CREATE TABLE IF NOT EXISTS moderation_actions (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    post_id BINARY(16) NOT NULL,
    comment_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
    moderator_id BIGINT UNSIGNED NOT NULL,
    action ENUM('hide','restore') NOT NULL,
    reason VARCHAR(300) NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    KEY idx_action (post_id, comment_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
