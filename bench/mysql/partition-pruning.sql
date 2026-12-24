-- 在已初始化 Folio 表结构的隔离 MySQL 中运行。实验只读原表结构，数据写入下列实验表。
USE folio;

CREATE TABLE probe_posts LIKE posts;
CREATE TABLE probe_likes LIKE post_likes;
CREATE TABLE probe_favorites LIKE post_favorites;

INSERT INTO probe_posts (id, author_id, tags, published_at) VALUES
    (UNHEX('01912345678970008000000000000001'), 1, '[]', '2026-01-01 00:00:00.000'),
    (UNHEX('01912345678970008000000000000002'), 1, '[]', '2026-01-01 00:00:01.000');
INSERT INTO probe_likes (user_id, post_id) SELECT 2, id FROM probe_posts;
INSERT INTO probe_favorites (user_id, post_id, created_at) SELECT 2, id, published_at FROM probe_posts;

-- 普通表的基线。对比添加分区前后 EXPLAIN 的 partitions 列。
EXPLAIN SELECT COUNT(*) FROM probe_likes
WHERE post_id = UNHEX('01912345678970008000000000000001');

ALTER TABLE probe_likes PARTITION BY KEY(post_id) PARTITIONS 4;
EXPLAIN SELECT COUNT(*) FROM probe_likes
WHERE post_id = UNHEX('01912345678970008000000000000001');

-- 两张假设分区的表用于对照首页和收藏的查询条件。
ALTER TABLE probe_posts PARTITION BY KEY(id) PARTITIONS 4;
ALTER TABLE probe_favorites PARTITION BY KEY(post_id) PARTITIONS 4;

EXPLAIN SELECT id, published_at FROM probe_posts
WHERE deleted_at IS NULL AND visibility = 'public'
ORDER BY published_at DESC, id DESC LIMIT 21;

EXPLAIN SELECT p.id, f.created_at FROM probe_favorites AS f
JOIN probe_posts AS p ON p.id = f.post_id
WHERE f.user_id = 2 AND p.deleted_at IS NULL
  AND (p.visibility = 'public' OR p.author_id = 2)
ORDER BY f.created_at DESC, f.post_id DESC LIMIT 21;
