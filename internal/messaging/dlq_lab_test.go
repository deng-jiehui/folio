//go:build lab

package messaging

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

// TestLabDLQ 在死信确认后、业务批次提交前中断消费，再用同一组接手。
func TestLabDLQ(t *testing.T) {
	if os.Getenv("FOLIO_LAB") != "1" {
		t.Skip("仅限隔离实验环境")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cfg := ConsumerConfig{Brokers: []string{"127.0.0.1:9092"}}
	client, err := kgo.NewClient(kgo.SeedBrokers(cfg.Brokers...))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	group := fmt.Sprintf("lab-%d", time.Now().UnixNano())
	bad := &kgo.Record{Topic: PostTopic, Key: []byte(group), Value: []byte("{" + group)}
	good := testRecord(t)
	good.Topic, good.Key = PostTopic, bad.Key
	want, err := Decode(good.Value)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.ProduceSync(ctx, bad, good).FirstErr(); err != nil {
		t.Fatal(err)
	}
	var offsets []int64
	processed := 0
	for round := 0; round < 2; round++ {
		runCtx, stop := context.WithCancel(ctx)
		c, err := NewConsumer(cfg, group, func(_ context.Context, msg Message) error {
			if msg.ID == want.ID {
				processed++
				stop()
			}
			return nil
		}, 0)
		if err != nil {
			stop()
			t.Fatal(err)
		}
		send := c.sendDLQ
		c.sendDLQ = func(ctx context.Context, r *kgo.Record) error {
			if err := send(ctx, r); err != nil {
				return err
			}
			if string(r.Key) == fmt.Sprintf("%s:%s:%d:%d", group, PostTopic, bad.Partition, bad.Offset) {
				offsets = append(offsets, r.Offset)
				if round == 0 {
					stop()
				}
			}
			return nil
		}
		err = c.Run(runCtx)
		stop()
		if err != nil || ctx.Err() != nil {
			t.Fatalf("consumer: %v, context: %v", err, ctx.Err())
		}
	}
	if processed != 1 || len(offsets) != 2 || offsets[0] == offsets[1] {
		t.Fatalf("processed=%d offsets=%v", processed, offsets)
	}
	for _, offset := range offsets {
		d, err := ReadDeadLetter(ctx, cfg.Brokers, 0, offset)
		if err != nil || d.Group != group || d.Partition != bad.Partition || d.Offset != bad.Offset || string(d.Value) != string(bad.Value) {
			t.Fatalf("dead letter: %+v %v", d, err)
		}
	}
}
