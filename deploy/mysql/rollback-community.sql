-- 仅在停写、备份后执行。保留新增表和列供恢复使用，先把下架帖隔离为私密。
-- 切回旧程序前必须同时使用已清理的旧索引和空的独立 Redis，禁用旧程序的可见性修改。
USE folio;
START TRANSACTION;
UPDATE posts
SET visibility='private', revision=revision+1
WHERE hidden_at IS NOT NULL AND visibility='public';
SELECT COUNT(*) AS hidden_still_public
FROM posts WHERE hidden_at IS NOT NULL AND visibility='public';
COMMIT;
