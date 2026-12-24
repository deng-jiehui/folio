-- 旧版升级。停写并备份后先运行 init.sql 补建空表，再用 mysql 批处理执行一次。
USE folio;
START TRANSACTION;
INSERT INTO post_drafts (post_id, author_id, draft_version,
    title, description, tags, cover_url, content_key, content_size, created_at, updated_at)
SELECT id, author_id, edit_version, title, description, tags, cover_url,
    content_key, content_size, created_at, updated_at
FROM posts WHERE published_at IS NULL AND status='draft';
INSERT INTO post_purges (post_id, run_after)
SELECT id, NOW(3) FROM posts WHERE published_at IS NULL AND status='deleted';

-- 旧编辑稿没有独立时间戳，沿用主表最后更新时间。孤儿记录触发非空约束并中止迁移。
INSERT INTO post_drafts (post_id, author_id, title, description, tags, cover_url,
    content_key, content_size, created_at, updated_at)
SELECT e.post_id, p.author_id, e.title, e.description, e.tags, e.cover_url,
    e.content_key, e.content_size, p.updated_at, p.updated_at
FROM post_edits e LEFT JOIN posts p ON p.id=e.post_id AND p.status='published';
DELETE FROM posts WHERE published_at IS NULL AND status IN ('draft','deleted');
COMMIT;

ALTER TABLE posts ADD COLUMN deleted_at DATETIME(3) NULL;
UPDATE posts SET deleted_at=NOW(3), updated_at=updated_at WHERE status='deleted';
ALTER TABLE posts DROP INDEX idx_feed, DROP INDEX idx_author, DROP COLUMN status,
    MODIFY published_at DATETIME(3) NOT NULL,
    ADD KEY idx_feed (deleted_at, visibility, published_at, id),
    ADD KEY idx_author (author_id, deleted_at, created_at, id),
    ADD KEY idx_trash (author_id, deleted_at, id), ADD KEY idx_expired (deleted_at, id);
RENAME TABLE post_edits TO post_edits_archive;
