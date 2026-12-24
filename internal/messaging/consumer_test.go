package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"folio/internal/idgen"
)

func TestPostMessageContract(t *testing.T) {
	// 用既有消息核对契约，避免发送和接收两端同时改名而漏掉不兼容的变化。
	const raw = `{"id":"01930000-0000-7000-8000-000000000001","aggregate":"post","aggregate_id":"01930000-0000-7000-8000-000000000002","type":"post.updated","payload":{"author_id":"42"},"created_at":"2026-01-01T00:00:00Z"}`
	msg, err := Decode([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if msg.Type != PostUpdated || msg.CreatedAt.IsZero() || msg.AggregateID.String() != "01930000-0000-7000-8000-000000000002" {
		t.Fatalf("unexpected message: %+v", msg)
	}
	var payload PostPayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil || payload.AuthorID != 42 {
		t.Fatalf("unexpected post payload: %+v, %v", payload, err)
	}
	for _, tc := range []struct{ typ, name, topic string }{
		{PostPublished, "post.published", "folio.events"},
		{PostUpdated, "post.updated", "folio.events"},
		{PostDeleted, "post.deleted", "folio.events"},
		{ContentCleanup, "post.content.cleanup", "folio.cleanup"},
		{PostPurge, "post.purge", "folio.cleanup"},
	} {
		if tc.typ != tc.name || TopicFor(tc.typ) != tc.topic {
			t.Errorf("%s routed to %s, want %s on %s", tc.typ, TopicFor(tc.typ), tc.name, tc.topic)
		}
	}
}

func testRecord(t *testing.T) *kgo.Record {
	t.Helper()
	id, err := idgen.New()
	if err != nil {
		t.Fatal(err)
	}
	value, err := json.Marshal(Message{ID: id, Aggregate: "test", AggregateID: id, Type: "test.happened"})
	if err != nil {
		t.Fatal(err)
	}
	return &kgo.Record{Value: value}
}

// 暂时失败的消息一直重试到成功，不会被跳过。
func TestProcessRetriesTransientFailures(t *testing.T) {
	calls := 0
	c := &Consumer{group: "test", handle: func(context.Context, Message) error {
		calls++
		if calls < 3 {
			return errors.New("dependency unavailable")
		}
		return nil
	}}
	if err := c.process(context.Background(), testRecord(t)); err != nil {
		t.Fatal(err)
	}
	if calls != 3 {
		t.Fatalf("handler called %d times, want 3", calls)
	}
}

func TestMalformedWaitsForDLQConfirmation(t *testing.T) {
	c := &Consumer{group: "test", handle: func(context.Context, Message) error {
		t.Fatal("handler called for malformed message")
		return nil
	}}
	calls := 0
	c.sendDLQ = func(_ context.Context, r *kgo.Record) error {
		calls++
		if r.Topic != DLQTopic || string(r.Key) != "test:folio.events:2:17" {
			t.Fatalf("wrong destination or key: %s %s", r.Topic, r.Key)
		}
		if calls == 1 {
			return errors.New("unavailable")
		}
		return nil
	}
	if err := c.process(context.Background(), &kgo.Record{Topic: PostTopic, Partition: 2, Offset: 17, Value: []byte("{")}); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("send calls: %d", calls)
	}
}

func TestDLQFailurePreventsCommit(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c := Consumer{group: "test", sendDLQ: func(context.Context, *kgo.Record) error { cancel(); return errors.New("offline") }}
	if !errors.Is(c.process(ctx, &kgo.Record{Value: []byte("{}")}), context.Canceled) {
		t.Fatal("unconfirmed dead letter accepted")
	}
}

func TestLimitedAttempts(t *testing.T) {
	calls := 0
	c := Consumer{group: "test", maxAttempts: 3, handle: func(context.Context, Message) error { calls++; return errors.New("offline") }}
	if err := c.process(t.Context(), testRecord(t)); err != nil || calls != 3 {
		t.Fatalf("calls %d: %v", calls, err)
	}
}

// 一直失败时，只有进程退出（ctx 取消）才停止重试，并返回错误、不提交这一批。
func TestProcessStopsRetryingOnShutdown(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	c := &Consumer{group: "test", handle: func(context.Context, Message) error {
		return errors.New("dependency unavailable")
	}}
	if err := c.process(ctx, testRecord(t)); err == nil {
		t.Fatal("process returned nil, want ctx error")
	}
}

func TestBackoff(t *testing.T) {
	tests := []struct {
		attempt int
		want    time.Duration
	}{
		{1, 200 * time.Millisecond},
		{2, 400 * time.Millisecond},
		{3, 800 * time.Millisecond},
		{20, maxBackoff},
	}
	for _, tt := range tests {
		if got := backoff(tt.attempt); got != tt.want {
			t.Errorf("backoff(%d) = %s, want %s", tt.attempt, got, tt.want)
		}
	}
}

func TestCleanupExhaustionRequiresDLQ(t *testing.T) {
	var isolated DeadLetter
	c := Consumer{group: "post-cleanup", maxAttempts: 2, quarantineExhausted: true,
		handle:  func(context.Context, Message) error { return errors.New("storage unavailable") },
		sendDLQ: func(_ context.Context, r *kgo.Record) error { return json.Unmarshal(r.Value, &isolated) },
	}
	r := testRecord(t)
	r.Topic = CleanupTopic
	if err := c.process(t.Context(), r); err != nil || isolated.Group != c.group || isolated.Topic != CleanupTopic || isolated.Reason == "" {
		t.Fatalf("清理不能静默丢弃：%+v，%v", isolated, err)
	}
}
