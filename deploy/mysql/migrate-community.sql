-- 适用于 65514f7。停写并备份后执行，DDL 可能隐式提交，可重复执行。
USE folio;
SET @ddl = IF(EXISTS(
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = DATABASE() AND table_name = 'posts' AND column_name = 'hidden_at'
), 'SELECT 1', 'ALTER TABLE posts ADD COLUMN hidden_at DATETIME(3) NULL COMMENT ''管理员下架时间'' AFTER deleted_at');
PREPARE migration FROM @ddl;
EXECUTE migration;
DEALLOCATE PREPARE migration;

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
