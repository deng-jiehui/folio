package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
	"github.com/twmb/franz-go/pkg/kgo"

	"folio/internal/idgen"
	"folio/internal/infra"
)

// TestPublisherPreservesContractAndResendsUnconfirmed 使用隔离依赖验证真实 Kafka 消息与未确认批次的重发。
func TestPublisherPreservesContractAndResendsUnconfirmed(t *testing.T) {
	db := openOutboxTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	client, err := kgo.NewClient(
		kgo.SeedBrokers(outboxTestAddress("FOLIO_KAFKA_PORT", "9092")),
		kgo.ConsumeTopics(PostTopic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	aggregateID, err := idgen.New()
	if err != nil {
		t.Fatal(err)
	}

	const aggregate = "test"
	const first, second = "test.first", "test.second"
	payload := PostPayload{AuthorID: rand.Uint64N(1<<62) + 1<<63}
	for _, messageType := range []string{first, second} {
		err := infra.InTx(ctx, db, func(tx *sqlx.Tx) error {
			return Append(ctx, tx, aggregate, aggregateID, messageType, payload)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	publisher := NewPublisher(db, client)
	batch, err := publisher.claim(ctx)
	if err != nil || len(batch.messages) != 2 {
		t.Fatalf("initial claim contains %d messages: %v", len(batch.messages), err)
	}
	// 模拟 Kafka 已确认、进程在更新 sent_at 之前退出。
	if err := publisher.send(ctx, batch.messages); err != nil {
		t.Fatal(err)
	}
	var pending int
	if err := db.GetContext(ctx, &pending, "SELECT COUNT(*) FROM outbox WHERE aggregate_id = ? AND sent_at IS NULL", aggregateID); err != nil || pending != 2 {
		t.Fatalf("pending = %d, %v", pending, err)
	}
	expireOutboxClaim(t, ctx, db, batch.token)
	for {
		n, err := publisher.publishBatch(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if n < publishBatchSize {
			break
		}
	}
	if err := db.GetContext(ctx, &pending, "SELECT COUNT(*) FROM outbox WHERE aggregate_id = ? AND sent_at IS NULL", aggregateID); err != nil || pending != 0 {
		t.Fatalf("pending after restart = %d, %v", pending, err)
	}

	key := fmt.Sprintf("%s:%s", aggregate, aggregateID)
	seen := 0
	for ctx.Err() == nil {
		iter := client.PollFetches(ctx).RecordIter()
		for !iter.Done() {
			record := iter.Next()
			if string(record.Key) != key {
				continue
			}
			var message Message
			if err := json.Unmarshal(record.Value, &message); err != nil {
				t.Fatal(err)
			}
			var decoded PostPayload
			if err := json.Unmarshal(message.Payload, &decoded); err != nil {
				t.Fatal(err)
			}
			want := batch.messages[seen%len(batch.messages)]
			if message.Aggregate != aggregate || message.AggregateID != aggregateID || decoded != payload ||
				message.ID != want.ID || message.Type != want.Type || !message.CreatedAt.Equal(want.CreatedAt) {
				t.Fatalf("unexpected message: %+v, want %+v", message, want)
			}
			seen++
			if seen == 4 {
				return
			}
		}
	}
	t.Fatalf("received %d messages for %s, want 4: %v", seen, key, ctx.Err())
}

func TestPublisherSkipsLockedMessagesAndReclaimsExpiredBatch(t *testing.T) {
	db := openOutboxTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	aggregateID, err := idgen.New()
	if err != nil {
		t.Fatal(err)
	}
	if err := infra.InTx(ctx, db, func(tx *sqlx.Tx) error {
		for range 2 {
			if err := Append(ctx, tx, "test", aggregateID, "test.claim", PostPayload{}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var ids []idgen.ID
	if err := db.SelectContext(ctx, &ids, "SELECT id FROM outbox WHERE aggregate_id = ? ORDER BY available_at, id", aggregateID); err != nil || len(ids) != 2 {
		t.Fatalf("load inserted message IDs: %v, %v", ids, err)
	}

	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	var locked idgen.ID
	if err := tx.GetContext(ctx, &locked, "SELECT id FROM outbox WHERE id = ? FOR UPDATE", ids[0]); err != nil {
		t.Fatal(err)
	}
	publisher := NewPublisher(db, nil)
	second, err := publisher.claim(ctx)
	if err != nil || len(second.ids) != 1 || second.ids[0] != ids[1] {
		t.Fatalf("claim with locked first message = %v, %v", second.ids, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	first, err := publisher.claim(ctx)
	if err != nil || len(first.ids) != 1 || first.ids[0] != ids[0] {
		t.Fatalf("claim after first message unlocked = %v, %v", first.ids, err)
	}
	var remainingMicros int64
	if err := db.GetContext(ctx, &remainingMicros, `SELECT TIMESTAMPDIFF(MICROSECOND, UTC_TIMESTAMP(3), available_at)
		FROM outbox WHERE id = ?`, ids[0]); err != nil || remainingMicros <= 0 || remainingMicros > 15_000_000 {
		t.Fatalf("unexpected remaining claim time: %d μs, %v", remainingMicros, err)
	}
	expireOutboxClaim(t, ctx, db, first.token)
	reclaimed, err := publisher.claim(ctx)
	if err != nil || len(reclaimed.ids) != 1 || reclaimed.ids[0] != ids[0] || reclaimed.token == first.token {
		t.Fatalf("claim after expiry = %v, %v", reclaimed.ids, err)
	}
	if n, err := publisher.confirm(ctx, first); err != nil || n != 0 {
		t.Fatalf("stale claim confirmed %d messages: %v", n, err)
	}
	if n, err := publisher.confirm(ctx, reclaimed); err != nil || n != 1 {
		t.Fatalf("current claim confirmed %d messages: %v", n, err)
	}
}

func TestCleanOutboxUsesConfiguredRetention(t *testing.T) {
	db := openOutboxTestDB(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var ids [3]idgen.ID
	for i := range ids {
		id, err := idgen.New()
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = id
	}
	// 两条已发送记录分别超过和未超过两小时，第三条尚未发送。
	if _, err := db.ExecContext(ctx, `INSERT INTO outbox (id, aggregate, aggregate_id, type, payload, sent_at) VALUES
		(?, 'post', ?, 'post.updated', '{}', UTC_TIMESTAMP(3) - INTERVAL 3 HOUR),
		(?, 'post', ?, 'post.updated', '{}', UTC_TIMESTAMP(3) - INTERVAL 1 HOUR),
		(?, 'post', ?, 'post.updated', '{}', NULL)`, ids[0], ids[0], ids[1], ids[1], ids[2], ids[2]); err != nil {
		t.Fatal(err)
	}
	if err := cleanOutbox(ctx, db, 2*time.Hour); err != nil {
		t.Fatal(err)
	}
	var remaining []idgen.ID
	if err := db.SelectContext(ctx, &remaining, "SELECT id FROM outbox ORDER BY sent_at"); err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 2 || remaining[0] != ids[2] || remaining[1] != ids[1] {
		t.Fatalf("remaining messages = %v, want pending and recently sent messages", remaining)
	}
}

func openOutboxTestDB(t *testing.T) *sqlx.DB {
	t.Helper()
	if os.Getenv("FOLIO_INTEGRATION") != "1" {
		t.Skip("set FOLIO_INTEGRATION=1 to run integration tests")
	}
	id, err := idgen.New()
	if err != nil {
		t.Fatal(err)
	}
	// 领取查询会扫描整张 outbox，用独立数据库隔离其他集成测试写入的消息。
	schema := fmt.Sprintf("folio_outbox_test_%x", id[:])
	dsn := fmt.Sprintf("root:root@tcp(%s)/", outboxTestAddress("FOLIO_MYSQL_PORT", "3306"))
	admin, err := sqlx.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	if _, err := admin.ExecContext(t.Context(), "CREATE DATABASE "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(ctx, "DROP DATABASE "+schema); err != nil {
			t.Error(err)
		}
	})
	if _, err := admin.ExecContext(t.Context(), "CREATE TABLE "+schema+".outbox LIKE folio.outbox"); err != nil {
		t.Fatal(err)
	}
	db, err := sqlx.Open("mysql", dsn+schema+"?parseTime=true&loc=UTC")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func outboxTestAddress(env, port string) string {
	if value := os.Getenv(env); value != "" {
		port = value
	}
	return "127.0.0.1:" + port
}

func expireOutboxClaim(t *testing.T, ctx context.Context, db *sqlx.DB, token idgen.ID) {
	t.Helper()
	if _, err := db.ExecContext(ctx, "UPDATE outbox SET available_at = UTC_TIMESTAMP(3) WHERE claim_token = ?", token); err != nil {
		t.Fatal(err)
	}
}

// 同一篇笔记的变更先发，清理到期后单独转发。失去租约不代表消息没有发出。
func TestDelayedCleanupDelivery(t *testing.T) {
	db := openOutboxTestDB(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	id, err := idgen.New()
	if err != nil {
		t.Fatal(err)
	}
	var cleanupID idgen.ID
	if err := infra.InTx(ctx, db, func(tx *sqlx.Tx) error {
		if err := Append(ctx, tx, "post", id, PostUpdated, PostPayload{AuthorID: 1}); err != nil {
			return err
		}
		var err error
		cleanupID, err = ScheduleCleanup(ctx, tx, id, ContentCleanup, map[string]string{"object_key": "posts/" + id.String() + "/old.md"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	client, err := kgo.NewClient(kgo.SeedBrokers(outboxTestAddress("FOLIO_KAFKA_PORT", "9092")),
		kgo.ConsumeTopics(PostTopic, CleanupTopic), kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	p := NewPublisher(db, client)
	if n, err := p.publishBatch(ctx); err != nil || n != 1 {
		t.Fatalf("只有变更消息可立即领取：%d，%v", n, err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE outbox SET available_at=UTC_TIMESTAMP(3) WHERE id=?", cleanupID); err != nil {
		t.Fatal(err)
	}
	batch, err := p.claim(ctx)
	if err != nil || len(batch.messages) != 1 || batch.messages[0].ID != cleanupID {
		t.Fatalf("到期后应只领到清理消息：%v，%v", batch.ids, err)
	}
	assertCannotCancel := func() {
		t.Helper()
		if err := infra.InTx(ctx, db, func(tx *sqlx.Tx) error {
			return CancelUnclaimed(ctx, tx, cleanupID)
		}); err == nil {
			t.Fatal("已领取的清理消息不能撤销")
		}
	}
	assertCannotCancel()
	expireOutboxClaim(t, ctx, db, batch.token)
	assertCannotCancel()
	if n, err := p.publishBatch(ctx); err != nil || n != 1 {
		t.Fatalf("重新领取清理消息：%d，%v", n, err)
	}
	assertCannotCancel()
	want := map[string]string{PostUpdated: PostTopic, ContentCleanup: CleanupTopic}
	for len(want) > 0 && ctx.Err() == nil {
		iter := client.PollFetches(ctx).RecordIter()
		for !iter.Done() {
			rec := iter.Next()
			if string(rec.Key) != "post:"+id.String() {
				continue
			}
			msg, err := Decode(rec.Value)
			if err != nil || msg.AggregateID != id || rec.Topic != want[msg.Type] {
				t.Fatalf("消息路由错误：%s，%+v，%v", rec.Topic, msg, err)
			}
			delete(want, msg.Type)
		}
	}
	if len(want) > 0 {
		t.Fatalf("未收到消息：%v", want)
	}
}
