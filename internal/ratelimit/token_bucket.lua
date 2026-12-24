-- 令牌桶：桶里最多 capacity 个令牌，每秒补充 rate 个；每次请求消耗 1 个，没有令牌时拒绝。
-- 允许短时间突发（最多 capacity 次），长期平均速率不超过 rate。
--
-- 时间取 Redis 服务端的 TIME，而不是调用方传入：多台 api 机器的时钟可能不一致。
-- 不需要定时补充令牌：每次请求时按「距上次更新经过的时间 × rate」补上。
--
-- KEYS[1] 桶，Hash：tokens（当前令牌数，可以是小数）、updated_ms（上次更新的毫秒时间戳）
-- ARGV[1] 容量 capacity
-- ARGV[2] 每秒补充的令牌数 rate
--
-- 返回：1 放行；0 拒绝

local capacity = tonumber(ARGV[1])
local rate = tonumber(ARGV[2])

local t = redis.call('TIME')
local now = tonumber(t[1]) * 1000 + math.floor(tonumber(t[2]) / 1000)

local bucket = redis.call('HMGET', KEYS[1], 'tokens', 'updated_ms')
local tokens = tonumber(bucket[1]) or capacity -- 新桶是满的
local updated = tonumber(bucket[2]) or now

tokens = math.min(capacity, tokens + (now - updated) * rate / 1000)

local allowed = 0
if tokens >= 1 then
    tokens = tokens - 1
    allowed = 1
end

redis.call('HSET', KEYS[1], 'tokens', tokens, 'updated_ms', now)
-- 桶从空到满需要 capacity / rate 秒，之后再保留它没有意义
redis.call('PEXPIRE', KEYS[1], math.ceil(capacity / rate * 1000) + 1000)

return allowed
