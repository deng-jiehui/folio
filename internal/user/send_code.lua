-- 写入一个新的注册验证码：先检查发送冷却与 24 小时内的发送上限，都通过才写入。
-- 检查与写入在一个脚本里完成，并发的两次发送不会都通过检查。
--
-- KEYS[1] 验证码 Hash，字段 code（验证码）、attempts（已输错次数）
-- KEYS[2] 冷却标记，存在即表示还在冷却期
-- KEYS[3] 24 小时内的发送次数
-- ARGV[1] 验证码
-- ARGV[2] 验证码有效期（秒）
-- ARGV[3] 冷却时长（秒）
-- ARGV[4] 24 小时内最多发送几次
--
-- 返回：1 已写入；0 冷却中；-1 已达到发送上限

if redis.call('EXISTS', KEYS[2]) == 1 then
    return 0
end

local sent = tonumber(redis.call('GET', KEYS[3]) or '0')
if sent >= tonumber(ARGV[4]) then
    return -1
end

-- 新验证码覆盖旧的，错误次数从 0 开始
redis.call('DEL', KEYS[1])
redis.call('HSET', KEYS[1], 'code', ARGV[1], 'attempts', 0)
redis.call('EXPIRE', KEYS[1], ARGV[2])

redis.call('SET', KEYS[2], 1, 'EX', ARGV[3])

-- 第一次发送时开始计 24 小时
if redis.call('INCR', KEYS[3]) == 1 then
    redis.call('EXPIRE', KEYS[3], 86400)
end

return 1
