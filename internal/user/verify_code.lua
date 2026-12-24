-- 校验验证码。正确时删除验证码（只能用一次）；错误时累计次数，达到上限也删除，防止暴力猜测。
--
-- KEYS[1] 验证码 Hash，字段 code、attempts
-- ARGV[1] 用户输入的验证码
-- ARGV[2] 最多允许输错几次
--
-- 返回：1 正确；0 错误；-1 不存在或已过期；-2 错误次数已用完（验证码已作废）

local code = redis.call('HGET', KEYS[1], 'code')
if not code then
    return -1
end

if code == ARGV[1] then
    redis.call('DEL', KEYS[1])
    return 1
end

local attempts = redis.call('HINCRBY', KEYS[1], 'attempts', 1)
if attempts >= tonumber(ARGV[2]) then
    redis.call('DEL', KEYS[1])
    return -2
end

return 0
