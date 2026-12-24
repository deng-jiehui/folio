package auth

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// refresh token 白名单（design/01-account.md）：每个用户一个有序集合，
//
//	auth:refresh:{用户 ID}   ZSet，成员是 refresh token 的 jti，分数是它的过期时间（Unix 秒）
//
// jti 在集合里就表示这个 refresh token 有效（一个设备一个成员）。令牌过没过期由 JWT 的 exp 判断，
// 分数只用来清理：成员不能各自过期，每次写入时用 ZREMRANGEBYSCORE 删掉已过期的。
// 集合本身的过期时间随每次写入延长到 refresh token 的有效期，最后写入的令牌过期后它也随之过期。
//
// 全端下线还要让已经签出去的 access token 立即失效，因此记下下线的时间：
//
//	auth:revoked:{用户 ID}   String，最近一次全端下线的时间（Unix 秒），过期时间等于 access token 的有效期
//
// 签发时间不晚于它的 access token 一律拒绝。key 过期时，下线前签发的 access token 也都已自然过期。
//
// 两个 key 里的花括号是 Redis Cluster 的 hash tag：只用花括号里的用户 ID 计算槽位，同一个用户的两个 key
// 落在同一个槽，全端下线的事务、重用检测的脚本同时操作它们，在集群下也能执行。

//go:embed rotate_refresh.lua
var rotateRefreshLua string

var rotateRefreshScript = redis.NewScript(rotateRefreshLua)

func sessionsKey(userID uint64) string {
	return "auth:refresh:{" + strconv.FormatUint(userID, 10) + "}"
}

func revokedKey(userID uint64) string {
	return "auth:revoked:{" + strconv.FormatUint(userID, 10) + "}"
}

// expiredBefore 是 ZREMRANGEBYSCORE 的上界：过期时间早于 now 的成员。
// 用开区间：过期时间恰好等于 now 的令牌，JWT 校验仍然认为有效，不能先被清理掉。
func expiredBefore(now time.Time) string {
	return "(" + strconv.FormatInt(now.Unix(), 10)
}

// addSession 把新签发的 refresh token 加入白名单，并顺带清理已经过期的成员。
func addSession(ctx context.Context, rdb *redis.Client, userID uint64, jti string, expiresAt time.Time) error {
	key := sessionsKey(userID)
	_, err := rdb.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.ZRemRangeByScore(ctx, key, "-inf", expiredBefore(time.Now()))
		pipe.ZAdd(ctx, key, redis.Z{Score: float64(expiresAt.Unix()), Member: jti})
		pipe.Expire(ctx, key, refreshTTL)
		return nil
	})
	if err != nil {
		return fmt.Errorf("add refresh session: %w", err)
	}
	return nil
}

// rotateSession 用新 jti 替换旧 jti。旧 jti 已不在白名单时，判定为令牌泄露：和全端下线一样，
// 删除该用户全部会话并记下下线时间，让已签发的 access token 也立即失效，返回 ErrRefreshReused。
func rotateSession(ctx context.Context, rdb *redis.Client, userID uint64, oldJTI, newJTI string, newExpiresAt time.Time) error {
	now := time.Now()
	result, err := rotateRefreshScript.Run(ctx, rdb,
		[]string{sessionsKey(userID), revokedKey(userID)},
		oldJTI, newJTI, newExpiresAt.Unix(), expiredBefore(now), int(refreshTTL.Seconds()),
		now.Unix(), int(accessTTL.Seconds()),
	).Int()
	if err != nil {
		return fmt.Errorf("rotate refresh session: %w", err)
	}

	switch result {
	case 1:
		// 轮换成功
		return nil
	case 0:
		// 旧令牌被重复使用，已全端下线
		return ErrRefreshReused
	default:
		return fmt.Errorf("rotate_refresh.lua returned unexpected %d", result)
	}
}

// removeSession 登出一个设备。jti 不存在时也视为成功（重复登出是幂等的）。
func removeSession(ctx context.Context, rdb *redis.Client, userID uint64, jti string) error {
	if err := rdb.ZRem(ctx, sessionsKey(userID), jti).Err(); err != nil {
		return fmt.Errorf("remove refresh session: %w", err)
	}
	return nil
}

// removeAllSessions 让用户的所有设备下线：删除全部 refresh token，并记下下线时间，
// 让这一刻之前签发的 access token 也立即失效。两者在一个事务里一起生效。
func removeAllSessions(ctx context.Context, rdb *redis.Client, userID uint64, now time.Time) error {
	_, err := rdb.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Del(ctx, sessionsKey(userID))
		pipe.Set(ctx, revokedKey(userID), now.Unix(), accessTTL)
		return nil
	})
	if err != nil {
		return fmt.Errorf("remove all refresh sessions: %w", err)
	}
	return nil
}

// revokedAt 返回用户最近一次全端下线的时间；最近 accessTTL 内没有下线过时返回零值。
func revokedAt(ctx context.Context, rdb *redis.Client, userID uint64) (time.Time, error) {
	sec, err := rdb.Get(ctx, revokedKey(userID)).Int64()
	switch {
	case errors.Is(err, redis.Nil):
		// 没有下线记录
		return time.Time{}, nil
	case err != nil:
		return time.Time{}, fmt.Errorf("get logout-all time: %w", err)
	default:
		return time.Unix(sec, 0), nil
	}
}
