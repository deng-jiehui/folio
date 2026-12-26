package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"folio/internal/idgen"
)

// DLQTopic 由 Folio 的消费组共享，原消息坐标和组名共同标识一次失败。
const DLQTopic = PostTopic + ".dlq"

// 原始字节写入 JSON 时会经过 Base64 编码，需要为死信预留额外空间。
const dlqMaxBytes = 2 << 20

// ErrInvalidData 仅标记确定属于单条记录的数据错误。
var ErrInvalidData = errors.New("invalid message data")

// DeadLetter 保留原始字节，即使消息无法解析也可供人工修复。
type DeadLetter struct {
	Group     string    `json:"group"`
	Topic     string    `json:"topic"`
	Partition int32     `json:"partition"`
	Offset    int64     `json:"offset"`
	FailedAt  time.Time `json:"failed_at"`
	Reason    string    `json:"reason"`
	Value     []byte    `json:"value"`
}

// Decode 校验消费所需的消息字段，避免把空对象当作无关消息跳过。
func Decode(raw []byte) (Message, error) {
	var msg Message
	if err := json.Unmarshal(raw, &msg); err != nil {
		return Message{}, fmt.Errorf("decode message: %w", err)
	}
	if msg.ID == (idgen.ID{}) || msg.AggregateID == (idgen.ID{}) || msg.Aggregate == "" || msg.Type == "" {
		return Message{}, errors.New("missing message identity or type")
	}
	switch msg.Type {
	case PostPublished, PostUpdated, PostDeleted, ContentCleanup, PostPurge:
		if msg.Aggregate != "post" {
			return Message{}, errors.New("post message has invalid aggregate")
		}
	}
	return msg, nil
}

func (c *Consumer) quarantine(ctx context.Context, r *kgo.Record, cause error) error {
	key := fmt.Sprintf("%s:%s:%d:%d", c.group, r.Topic, r.Partition, r.Offset)
	data, err := json.Marshal(DeadLetter{Group: c.group, Topic: r.Topic, Partition: r.Partition, Offset: r.Offset,
		FailedAt: time.Now().UTC(), Reason: fmt.Sprintf("%T", cause), Value: r.Value})
	if err != nil {
		return fmt.Errorf("encode dead letter %s: %w", key, err)
	}
	// 发送和提交位点分两步。确认丢失时可能重复投递，重试沿用原来源键。
	for attempt := 1; ; attempt++ {
		out := &kgo.Record{Topic: DLQTopic, Key: []byte(key), Value: data}
		err := c.sendDLQ(ctx, out)
		if err == nil {
			pipeline.Add(c.group+".dead_letters", 1)
			slog.Error("message quarantined", "source", key, "dlq_partition", out.Partition, "dlq_offset", out.Offset, "err", cause)
			return nil
		}
		pipeline.Add(c.group+".dlq_failures", 1)
		slog.Error("send dead letter failed", "source", key, "err", err)
		if !sleep(ctx, backoff(attempt)) {
			return ctx.Err()
		}
	}
}

// ReadDeadLetter 按死信坐标直接读取，不加入业务消费组，不推进任何位点。
func ReadDeadLetter(ctx context.Context, brokers []string, partition int32, offset int64) (DeadLetter, error) {
	var d DeadLetter
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.FetchMaxPartitionBytes(dlqMaxBytes),
		kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{DLQTopic: {partition: kgo.NoResetOffset().At(offset)}}))
	if err != nil {
		return d, err
	}
	defer client.Close()
	batch := client.PollRecords(ctx, 1)
	if err := batch.Err(); err != nil {
		return d, fmt.Errorf("read dead letter: %w", err)
	}
	records := batch.Records()
	if len(records) != 1 || records[0].Offset != offset || records[0].Partition != partition {
		return d, fmt.Errorf("dead letter %d/%d unavailable", partition, offset)
	}
	if err := json.Unmarshal(records[0].Value, &d); err != nil {
		return d, fmt.Errorf("decode dead letter: %w", err)
	}
	if (d.Topic != PostTopic && d.Topic != CleanupTopic) || d.Group == "" || d.Partition < 0 || d.Offset < 0 || d.FailedAt.IsZero() {
		return d, errors.New("invalid dead letter source")
	}
	return d, nil
}
