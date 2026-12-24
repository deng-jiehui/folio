-- 仅用于同时已有 post_content_cleanup、post_purges 的旧库。备份并停写，停止旧 worker。
USE folio;
START TRANSACTION;

-- 生成 UUIDv7，前 48 位为毫秒时间戳，版本与变体固定，其余位置填随机数。
SET @ms = LPAD(HEX(FLOOR(UNIX_TIMESTAMP(CURRENT_TIMESTAMP(3)) * 1000)), 12, '0');
INSERT INTO outbox (id, aggregate, aggregate_id, type, payload, available_at)
SELECT UNHEX(CONCAT(@ms, '7', LEFT(HEX(RANDOM_BYTES(2)), 3), '8', LEFT(HEX(RANDOM_BYTES(8)), 15))),
       'post', post_id, task_type, body, UTC_TIMESTAMP(3) + INTERVAL 10 MINUTE
FROM (
    SELECT post_id, 'post.content.cleanup' AS task_type,
           JSON_OBJECT('object_key', CONVERT(object_key USING utf8mb4)) AS body
    FROM post_content_cleanup WHERE status IN ('pending', 'deleting')
    UNION ALL
    SELECT post_id, 'post.purge', JSON_OBJECT() FROM post_purges
) AS tasks;

DELETE FROM post_content_cleanup WHERE status IN ('pending', 'deleting');
DELETE FROM post_purges;
COMMIT;
