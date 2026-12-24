//go:build lab

package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/twmb/franz-go/pkg/kgo"

	"folio/internal/config"
	"folio/internal/feed"
	"folio/internal/idgen"
	"folio/internal/infra"
	"folio/internal/messaging"
	"folio/internal/post"
	"folio/internal/search"
)

func TestLabReplay(t *testing.T) {
	if os.Getenv("FOLIO_LAB") != "1" {
		t.Skip("仅限隔离实验环境")
	}
	const path = "../../configs/folio.yaml"
	ctx := t.Context()
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	d, err := infra.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	id, err := idgen.New()
	if err != nil {
		t.Fatal(err)
	}
	key := post.DetailCacheKey(id)
	if err := d.Redis.Set(ctx, key, "old", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(messaging.Message{ID: id, Type: messaging.PostDeleted, Aggregate: "post", AggregateID: id})
	if err != nil {
		t.Fatal(err)
	}
	for _, group := range []string{search.IndexGroup, feed.CacheGroup} {
		dead := messaging.DeadLetter{Group: group, Topic: messaging.PostTopic, FailedAt: time.Now(), Value: raw}
		value, err := json.Marshal(dead)
		if err != nil {
			t.Fatal(err)
		}
		r, err := d.Kafka.ProduceSync(ctx, &kgo.Record{Topic: messaging.DLQTopic, Value: value}).First()
		if err != nil {
			t.Fatal(err)
		}
		if err := run(path, r.Partition, r.Offset, false, ""); err != nil {
			t.Fatal(err)
		}
		if n, err := d.Redis.Exists(ctx, key).Result(); err != nil || n != 1 {
			t.Fatalf("preview changed cache: %d %v", n, err)
		}
		if err := run(path, r.Partition, r.Offset, true, ""); err != nil {
			t.Fatal(err)
		}
		if n, err := d.Redis.Exists(ctx, key).Result(); err != nil || (n == 1) != (group == search.IndexGroup) {
			t.Fatalf("%s cache=%d err=%v", group, n, err)
		}
	}
}

// 只有清理组从清理主题隔离的消息能执行删除，预览和其他来源均不改动存储。
func TestLabReplayCleanup(t *testing.T) {
	if os.Getenv("FOLIO_LAB") != "1" {
		t.Skip("仅限隔离实验环境")
	}
	const path = "../../configs/folio.yaml"
	ctx := t.Context()
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	d, err := infra.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	id, err := idgen.New()
	if err != nil {
		t.Fatal(err)
	}
	key := "posts/" + id.String() + "/orphan.md"
	if _, err := d.MinIO.PutObject(ctx, cfg.MinIO.Bucket, key, strings.NewReader("test"), 4, minio.PutObjectOptions{}); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(messaging.Message{ID: id, Type: messaging.ContentCleanup, Aggregate: "post", AggregateID: id,
		Payload: json.RawMessage(`{"object_key":"` + key + `"}`)})
	if err != nil {
		t.Fatal(err)
	}
	send := func(group, topic string) *kgo.Record {
		t.Helper()
		value, err := json.Marshal(messaging.DeadLetter{Group: group, Topic: topic, FailedAt: time.Now(), Value: raw})
		if err != nil {
			t.Fatal(err)
		}
		r, err := d.Kafka.ProduceSync(ctx, &kgo.Record{Topic: messaging.DLQTopic, Value: value}).First()
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, r := range []*kgo.Record{send(feed.CacheGroup, messaging.CleanupTopic), send(post.CleanupGroup, messaging.PostTopic)} {
		if err := run(path, r.Partition, r.Offset, true, ""); err == nil {
			t.Fatal("应拒绝来源不符的清理消息")
		}
	}
	r := send(post.CleanupGroup, messaging.CleanupTopic)
	if err := run(path, r.Partition, r.Offset, false, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := d.MinIO.StatObject(ctx, cfg.MinIO.Bucket, key, minio.StatObjectOptions{}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := run(path, r.Partition, r.Offset, true, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.MinIO.StatObject(ctx, cfg.MinIO.Bucket, key, minio.StatObjectOptions{}); minio.ToErrorResponse(err).Code != minio.NoSuchKey {
		t.Fatalf("重放后文件仍在或无法确认：%v", err)
	}
}
