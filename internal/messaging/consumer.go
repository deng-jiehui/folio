package messaging

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

// 单条消息处理失败时的重试策略：退避时间从 retryBackoff 开始每次翻倍，最多 maxBackoff。
const (
	retryBackoff = 200 * time.Millisecond
	maxBackoff   = 30 * time.Second
)

// ConsumerConfig 是消费组共用的连接配置。
type ConsumerConfig struct {
	Brokers []string
}

// clientOpts 返回加入消费组的基本选项。
func (c ConsumerConfig) clientOpts(group string, topic string) []kgo.Opt {
	return []kgo.Opt{
		kgo.SeedBrokers(c.Brokers...),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.ProducerBatchMaxBytes(dlqMaxBytes),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),    // 处理完再提交，不让客户端在后台自动提交
		kgo.BlockRebalanceOnPoll(), // 处理一批的过程中不发生再均衡，提交时分区仍归自己
	}
}

// Handler 处理一条消息。返回错误时会重试，因此必须幂等：
// 同一消息处理多次与处理一次的结果相同。
type Handler func(ctx context.Context, msg Message) error

// Consumer 以消费组的方式消费消息，处理完一批后手动提交位点。
type Consumer struct {
	group               string
	client              *kgo.Client
	handle              Handler
	maxAttempts         int
	quarantineExhausted bool
	sendDLQ             func(context.Context, *kgo.Record) error
}

// NewConsumer 创建一个加入指定消费组的实例。同组实例分摊分区，各组独立维护位点。
// maxAttempts 为零时持续重试，正数仅用于允许放弃的操作，如短期缓存失效。
func NewConsumer(cfg ConsumerConfig, group string, handle Handler, maxAttempts int) (*Consumer, error) {
	return newConsumer(cfg, PostTopic, group, handle, maxAttempts, false)
}

// NewCleanupConsumer 清理失败最多尝试六次，耗尽后写死信，保留人工重放的依据。
func NewCleanupConsumer(cfg ConsumerConfig, group string, handle Handler) (*Consumer, error) {
	return newConsumer(cfg, CleanupTopic, group, handle, 6, true)
}

func newConsumer(cfg ConsumerConfig, topic, group string, handle Handler, maxAttempts int, quarantineExhausted bool) (*Consumer, error) {
	client, err := kgo.NewClient(cfg.clientOpts(group, topic)...)
	if err != nil {
		return nil, fmt.Errorf("create consumer %s: %w", group, err)
	}
	return &Consumer{group: group, client: client, handle: handle, maxAttempts: maxAttempts, quarantineExhausted: quarantineExhausted,
		sendDLQ: func(ctx context.Context, record *kgo.Record) error {
			return client.ProduceSync(ctx, record).FirstErr()
		}}, nil
}

// Run 循环拉取并处理消息，直到 ctx 取消。
//
// 位点在一批处理完之后提交：处理到一半时进程退出，这一批会在重启后重新处理（至少一次）。
// ctx 取消时不提交当前这一批。
func (c *Consumer) Run(ctx context.Context) error {
	// 退出前先允许再均衡：BlockRebalanceOnPoll 下，PollFetches 之后到 AllowRebalance 之前，
	// 离开消费组（Close）会一直阻塞。ctx 取消时循环是从中间返回的，没有走到 AllowRebalance
	defer func() {
		c.client.AllowRebalance()
		c.client.Close()
	}()

	for {
		fetches := c.client.PollFetches(ctx)
		if ctx.Err() != nil {
			return nil
		}
		fetches.EachError(func(topic string, partition int32, err error) {
			slog.Warn("fetch error", "group", c.group, "topic", topic, "partition", partition, "err", err)
		})

		for iter := fetches.RecordIter(); !iter.Done(); {
			if ctx.Err() != nil {
				return nil
			}
			if err := c.process(ctx, iter.Next()); err != nil {
				if ctx.Err() == nil {
					return err
				}
				return nil
			}
		}

		// 提交失败不致命：这一批会在再均衡或重启后重新处理
		if ctx.Err() != nil {
			return nil
		}
		if err := c.client.CommitUncommittedOffsets(ctx); err != nil && ctx.Err() == nil {
			pipeline.Add(c.group+".commit_failures", 1)
			slog.Warn("commit offsets failed", "group", c.group, "err", err)
		}
		c.client.AllowRebalance()
	}
}

// process 等待业务处理或死信投递完成，取消时整批不提交。
func (c *Consumer) process(ctx context.Context, r *kgo.Record) error {
	msg, err := Decode(r.Value)
	if err != nil {
		pipeline.Add(c.group+".malformed", 1)
		return c.quarantine(ctx, r, err)
	}

	for attempt := 1; ; attempt++ {
		start := time.Now()
		err := c.handle(ctx, msg)
		pipeline.Add(c.group+".handle_us", time.Since(start).Microseconds())
		pipeline.Add(c.group+".attempts", 1)
		switch {
		case err == nil:
			// 处理成功
			return nil
		case ctx.Err() != nil:
			// 进程正在退出：不算失败，交给下次启动重新处理
			return ctx.Err()
		case errors.Is(err, ErrInvalidData):
			return c.quarantine(ctx, r, err)
		case c.maxAttempts > 0 && attempt >= c.maxAttempts:
			if c.quarantineExhausted {
				return c.quarantine(ctx, r, fmt.Errorf("failed after %d attempts: %w", attempt, err))
			}
			pipeline.Add(c.group+".abandoned", 1)
			slog.Error("message attempts exhausted", "group", c.group, "message_id", msg.ID, "attempt", attempt, "err", err)
			return nil
		default:
			if attempt == 6 {
				pipeline.Add(c.group+".stalled", 1)
				slog.Error("message processing stalled", "group", c.group, "partition", r.Partition, "offset", r.Offset, "message_id", msg.ID, "err", err)
			}
			pipeline.Add(c.group+".retries", 1)
			// 暂时失败：退避后重试
			slog.Warn("handle message failed, will retry", "group", c.group,
				"message_id", msg.ID, "type", msg.Type, "attempt", attempt, "err", err)
			if !sleep(ctx, backoff(attempt)) {
				return ctx.Err()
			}
		}
	}
}

// backoff 返回第 attempt 次失败后的等待时间：retryBackoff × 2^(attempt-1)，最多 maxBackoff。
func backoff(attempt int) time.Duration {
	d := retryBackoff
	for i := 1; i < attempt && d < maxBackoff; i++ {
		d *= 2
	}
	return min(d, maxBackoff)
}

// sleep 等待 d，ctx 先被取消时返回 false。
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}
