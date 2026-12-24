package feed

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"folio/internal/messaging"
	"folio/internal/post"
)

// detailSecondDeleteDelay 给单库回源后的详情组装和回填留出余量（design/03-post.md 第 5 节）。
const detailSecondDeleteDelay = time.Second

// CacheGroup 标识处理详情缓存失效的消费组。
const CacheGroup = "feed-cache"

// NewInvalidator 创建缓存组的一个消费者，短期缓存会自然过期，首次删除最多尝试三次。
func NewInvalidator(kafka messaging.ConsumerConfig, rdb *redis.Client) (*messaging.Consumer, error) {
	return messaging.NewConsumer(kafka, CacheGroup, func(ctx context.Context, msg messaging.Message) error {
		return invalidate(ctx, rdb, msg)
	}, 3)
}

// ReplayInvalidation 等第二次删除完成后再退出，避免命令退出时丢失定时器。
func ReplayInvalidation(ctx context.Context, rdb *redis.Client, msg messaging.Message) error {
	key := post.DetailCacheKey(msg.AggregateID)
	if err := rdb.Del(ctx, key).Err(); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(detailSecondDeleteDelay):
		return rdb.Del(ctx, key).Err()
	}
}

func invalidate(ctx context.Context, rdb *redis.Client, msg messaging.Message) error {
	switch msg.Type {
	case messaging.PostPublished, messaging.PostUpdated, messaging.PostDeleted:
		detailKey := post.DetailCacheKey(msg.AggregateID)
		if err := rdb.Del(ctx, detailKey).Err(); err != nil {
			return fmt.Errorf("invalidate caches for post %s: %w", msg.AggregateID, err)
		}

		// 清掉第一次删除后才写回的旧详情。等待期间 Kafka 消费继续处理后续消息。
		time.AfterFunc(detailSecondDeleteDelay, func() {
			if ctx.Err() != nil {
				return
			}
			if err := rdb.Del(ctx, detailKey).Err(); err != nil {
				slog.WarnContext(ctx, "delete post detail cache again failed", "post_id", msg.AggregateID, "err", err)
			}
		})
	}
	return nil
}
