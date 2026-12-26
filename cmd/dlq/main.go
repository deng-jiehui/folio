// dlq 按死信分区和位点查看或重放单条消息。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"folio/internal/safelog"
	"log/slog"
	"os"
	"time"

	"folio/internal/config"
	"folio/internal/feed"
	"folio/internal/infra"
	"folio/internal/messaging"
	"folio/internal/post"
	"folio/internal/search"
)

func main() {
	slog.SetDefault(safelog.New(os.Stdout))
	path := flag.String("config", "configs/folio.yaml", "配置文件路径")
	partition := flag.Int64("partition", 0, "死信分区")
	offset := flag.Int64("offset", -1, "死信位点")
	apply := flag.Bool("apply", false, "执行原消费组的处理逻辑，默认仅查看")
	file := flag.String("event", "", "修复后的消息 JSON 文件，仅用于无法解析的消息")
	flag.Parse()
	if *partition < 0 || *partition > 1<<31-1 || *offset < 0 || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*path, int32(*partition), *offset, *apply, *file); err != nil {
		slog.Error("dead letter command failed", "err", err)
		os.Exit(1)
	}
}

func run(path string, partition int32, offset int64, apply bool, file string) error {
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	d, err := messaging.ReadDeadLetter(ctx, cfg.Kafka.Brokers, partition, offset)
	if err != nil {
		return err
	}
	if !apply && file == "" {
		// 死信和原始载荷留在受限主题中。终端只显示诊断所需的定位字段。
		_, decodeErr := messaging.Decode(d.Value)
		return json.NewEncoder(os.Stdout).Encode(map[string]any{
			"group": d.Group, "topic": d.Topic, "partition": d.Partition, "offset": d.Offset,
			"failed_at": d.FailedAt, "bytes": len(d.Value), "decodable": decodeErr == nil,
		})
	}
	msg, err := messaging.Decode(d.Value)
	if file != "" {
		if err == nil {
			return errors.New("cannot replace a decodable message")
		}
		raw, readErr := os.ReadFile(file)
		if readErr != nil {
			return readErr
		}
		msg, err = messaging.Decode(raw)
	}
	if err != nil {
		return err
	}
	if d.Topic != messaging.TopicFor(msg.Type) || (d.Group == post.CleanupGroup) != (d.Topic == messaging.CleanupTopic) {
		return fmt.Errorf("message %s does not match source %s/%s", msg.Type, d.Topic, d.Group)
	}
	switch msg.Type {
	case messaging.PostPublished, messaging.PostUpdated, messaging.PostDeleted, messaging.PostPurge, messaging.ContentCleanup:
	default:
		return fmt.Errorf("unsupported message type %q", msg.Type)
	}
	if !apply {
		return json.NewEncoder(os.Stdout).Encode(map[string]any{
			"id": msg.ID, "type": msg.Type, "aggregate_id": msg.AggregateID,
		})
	}
	deps, err := infra.Open(cfg)
	if err != nil {
		return err
	}
	defer deps.Close()
	posts := post.NewService(deps.MySQL, deps.MinIO, deps.MinIOUpload, cfg.MinIO.Bucket, cfg.MinIO.PublicBaseURL)
	switch d.Group {
	case post.CleanupGroup:
		err = posts.HandleCleanup(ctx, msg)
	case search.IndexGroup:
		err = search.NewIndexer(deps.ES, posts).Handle(ctx, msg)
	case feed.CacheGroup:
		err = feed.ReplayInvalidation(ctx, deps.Redis, msg)
	default:
		return fmt.Errorf("unsupported consumer group %q", d.Group)
	}
	if err != nil {
		return fmt.Errorf("replay %s message %s: %w", d.Group, msg.ID, err)
	}
	slog.Info("dead letter replayed", "group", d.Group, "message_id", msg.ID, "post_id", msg.AggregateID, "partition", partition, "offset", offset)
	return nil
}
