-- 轮换 refresh token：从用户的白名单中删除旧 jti、加入新 jti，原子完成。
--
-- 旧 jti 不在白名单里，而令牌签名又是合法、未过期的，说明这个 refresh token 已经被用过（或已登出）
-- 却又被拿来刷新：要么是令牌泄露后被攻击者使用，要么是合法用户在攻击者之后使用。
-- 无法分辨是哪一方，因此和全端下线一样：删除该用户的全部令牌，并记下下线时间，
-- 让已经签发的 access token 也立即失效，所有设备重新登录（refresh token 重用检测）。
-- 并发的两次刷新也只有一次能删掉旧 jti，另一次会走到这里。
--
-- KEYS[1] 用户的白名单（ZSet，成员为 jti，分数为过期时间）
-- KEYS[2] 用户最近一次全端下线的时间
-- ARGV[1] 旧 jti
-- ARGV[2] 新 jti
-- ARGV[3] 新令牌的过期时间（Unix 秒）
-- ARGV[4] 清理的上界：分数低于它的成员已过期，如 "(1767225600"
-- ARGV[5] 白名单的过期时间（秒）
-- ARGV[6] 当前时间（Unix 秒），检测到重用时作为下线时间
-- ARGV[7] 下线时间的过期时间（秒），等于 access token 的有效期
--
-- 返回：1 轮换成功；0 检测到重用，已全端下线

if redis.call('ZREM', KEYS[1], ARGV[1]) == 0 then
    redis.call('DEL', KEYS[1])
    redis.call('SET', KEYS[2], ARGV[6], 'EX', ARGV[7])
    return 0
end

redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', ARGV[4])
redis.call('ZADD', KEYS[1], ARGV[3], ARGV[2])
redis.call('EXPIRE', KEYS[1], ARGV[5])
return 1
