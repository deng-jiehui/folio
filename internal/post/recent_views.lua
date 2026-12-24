-- KEYS[1] 是用户的浏览列表，ARGV[1] 是笔记 ID，ARGV[2] 是保留条数。
-- 返回 LTRIM 的结果。
redis.call('LREM', KEYS[1], 0, ARGV[1])
redis.call('LPUSH', KEYS[1], ARGV[1])
return redis.call('LTRIM', KEYS[1], 0, tonumber(ARGV[2]) - 1)
