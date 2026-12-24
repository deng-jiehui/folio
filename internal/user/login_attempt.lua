-- 登录前为账号记一次尝试，并判断账号是否已被锁定（防暴力破解）。
--
-- 先计数、再核对密码：并发的多次尝试各自拿到不同的计数，不会一起越过上限。
-- 核对成功后删除计数，冷却期间的请求只增加计数，不续期。
-- 第一次尝试时开始计时；用掉最后一次机会时重新设置过期时间，从这一刻起锁定一个完整的时长。
--
-- KEYS[1] 尝试次数
-- ARGV[1] 最多尝试几次
-- ARGV[2] 计数窗口（秒）
-- ARGV[3] 冷却时长（秒）
--
-- 返回：1 放行；0 已锁定

local n = redis.call('INCR', KEYS[1])
local max = tonumber(ARGV[1])

if n == 1 then
    redis.call('EXPIRE', KEYS[1], ARGV[2])
elseif n == max then
    redis.call('EXPIRE', KEYS[1], ARGV[3])
end

if n > max then
    return 0
end
return 1
