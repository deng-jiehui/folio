-- 已有双表结构，先运行 init.sql 补建 post_purges。停写并备份后执行一次。
USE folio;
INSERT INTO post_purges (post_id, run_after)
SELECT post_id, NOW(3) FROM post_drafts WHERE deleted_at IS NOT NULL;
DELETE FROM post_drafts WHERE deleted_at IS NOT NULL;
ALTER TABLE post_drafts DROP INDEX idx_drafts, DROP COLUMN deleted_at,
    ADD KEY idx_drafts (author_id, updated_at, post_id);
ALTER TABLE posts ADD COLUMN deleted_at DATETIME(3) NULL;
-- 历史删除没有独立时间戳，从迁移时起给作者完整的恢复期。
UPDATE posts SET deleted_at=NOW(3), updated_at=updated_at WHERE status='deleted';
ALTER TABLE posts DROP CHECK posts_chk_1, DROP INDEX idx_feed, DROP INDEX idx_author,
    DROP COLUMN status, ADD KEY idx_feed (deleted_at, visibility, published_at, id),
    ADD KEY idx_author (author_id, deleted_at, created_at, id),
    ADD KEY idx_trash (author_id, deleted_at, id), ADD KEY idx_expired (deleted_at, id);
