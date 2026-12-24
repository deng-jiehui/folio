package post

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"

	"folio/internal/idgen"
	"folio/internal/messaging"
)

// cleanupMessage 要求同一笔记只有一条该类型的待发消息，且留足十分钟。
func cleanupMessage(t *testing.T, s *Service, id idgen.ID, typ string) messaging.Message {
	t.Helper()
	var rows []messaging.Message
	err := s.db.SelectContext(t.Context(), &rows, `SELECT id,aggregate,aggregate_id,type,payload,created_at
		FROM outbox WHERE aggregate_id=? AND type=? AND sent_at IS NULL
		AND available_at >= UTC_TIMESTAMP(3) + INTERVAL 9 MINUTE`, id, typ)
	if err != nil || len(rows) != 1 {
		t.Fatalf("expected one delayed %s: %v %v", typ, rows, err)
	}
	return rows[0]
}

func assertMissing(t *testing.T, s *Service, key string) {
	t.Helper()
	_, err := s.storage.mc.StatObject(t.Context(), s.storage.bucket, key, minio.StatObjectOptions{})
	if minio.ToErrorResponse(err).Code != minio.NoSuchKey {
		t.Fatalf("expected missing %s: %v", key, err)
	}
}

func TestContentCleanup(t *testing.T) {
	s := integrationService(t)
	ctx, author := t.Context(), randomAuthorID()
	id := readyDraft(t, s, author)
	old, err := s.Edit(ctx, author, id)
	if err != nil {
		t.Fatal(err)
	}
	upload := uploadContent(t, s, author, id, []byte("新正文"))
	save := func(key string, version uint64) *Post {
		t.Helper()
		p, err := s.SaveDraft(ctx, author, id, DraftUpdate{ObjectKey: &key, EditVersion: version})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	current := save(upload.ObjectKey, old.EditVersion)
	first := cleanupMessage(t, s, id, messaging.ContentCleanup)
	if _, err := s.SaveDraft(ctx, author, id, DraftUpdate{ObjectKey: &old.ContentKey, EditVersion: current.EditVersion}); !errors.Is(err, ErrObjectKeyMismatch) {
		t.Fatalf("不能指定废弃的正式文件：%v", err)
	}
	// 即使复用同一上传，也必须生成独立的正式文件。
	next := save(upload.ObjectKey, current.EditVersion)
	if current.ContentKey == next.ContentKey || next.ContentKey == upload.ObjectKey {
		t.Fatal("重复使用了正式文件名")
	}
	for range 2 {
		if err := s.HandleCleanup(ctx, first); err != nil {
			t.Fatal(err)
		}
	}
	assertMissing(t, s, old.ContentKey)
	if body, err := s.Content(ctx, next); err != nil || body != "新正文" {
		t.Fatalf("新正文损坏：%q，%v", body, err)
	}

	for _, key := range []string{next.ContentKey, newObjectKey(id, ".jpg"), "posts/" + id.String() + "/../other.md", upload.ObjectKey} {
		raw, err := json.Marshal(cleanupPayload{ObjectKey: key})
		if err != nil {
			t.Fatal(err)
		}
		first.Payload = raw
		if err := s.HandleCleanup(ctx, first); !errors.Is(err, messaging.ErrInvalidData) {
			t.Fatalf("不应清理 %q: %v", key, err)
		}
	}
}

func TestCleanupProtectsSharedContentAndTrash(t *testing.T) {
	s := integrationService(t)
	ctx, author := t.Context(), randomAuthorID()
	id := readyDraft(t, s, author)
	p, err := s.Publish(ctx, author, id, visibilityPublic, 3)
	if err != nil {
		t.Fatal(err)
	}
	title := "只更新标题"
	edit, err := s.SaveDraft(ctx, author, id, DraftUpdate{Title: &title, EditVersion: p.EditVersion})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PublishEdit(ctx, author, id, edit.EditVersion); err != nil {
		t.Fatal(err)
	}
	if err = s.Delete(ctx, author, id); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.db.GetContext(ctx, &count, "SELECT COUNT(*) FROM outbox WHERE aggregate_id=? AND type IN (?,?)", id, messaging.ContentCleanup, messaging.PostPurge); err != nil || count != 0 {
		t.Fatalf("共享正文或软删除不应该清理：%d %v", count, err)
	}
	msg := messaging.Message{Aggregate: "post", AggregateID: id, Type: messaging.PostPurge, Payload: json.RawMessage("{}")}
	if err := s.HandleCleanup(ctx, msg); !errors.Is(err, messaging.ErrInvalidData) {
		t.Fatalf("不能清理回收站笔记：%v", err)
	}
	msg.Type = messaging.ContentCleanup
	msg.Payload, err = json.Marshal(cleanupPayload{ObjectKey: p.ContentKey})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.HandleCleanup(ctx, msg); !errors.Is(err, messaging.ErrInvalidData) {
		t.Fatalf("不能回收发布版仍在使用的正文：%v", err)
	}
	if err := s.Restore(ctx, author, id, edit.EditVersion+2); err != nil {
		t.Fatal(err)
	}
	if body, err := s.Content(ctx, p); err != nil || body == "" {
		t.Fatalf("正文应保留：%v", err)
	}
}

// 用同一临时文件和版本发起两次保存，确保两次都完成预检查，再释放稿件锁。
func TestConcurrentSavesCleanOnlyLosingFile(t *testing.T) {
	s := integrationService(t)
	ctx, author := t.Context(), randomAuthorID()
	id, err := s.CreateDraft(ctx, author)
	if err != nil {
		t.Fatal(err)
	}
	up := uploadContent(t, s, author, id, []byte("同一份上传"))
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := lockPost(ctx, tx, id); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := s.SaveDraft(ctx, author, id, DraftUpdate{ObjectKey: &up.ObjectKey, EditVersion: 1})
			done <- err
		}()
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		var count int
		if err := s.db.GetContext(ctx, &count, "SELECT COUNT(*) FROM outbox WHERE aggregate_id=? AND type=?", id, messaging.ContentCleanup); err != nil {
			t.Fatal(err)
		}
		if count == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("预登记的清理消息数为 %d", count)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	first, second := <-done, <-done
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, ErrEditConflict) {
		t.Fatalf("应当只有一次保存成功：%v，%v", first, second)
	}
	orphan := cleanupMessage(t, s, id, messaging.ContentCleanup)
	var target cleanupPayload
	if err := json.Unmarshal(orphan.Payload, &target); err != nil {
		t.Fatal(err)
	}
	if err := s.HandleCleanup(ctx, orphan); err != nil {
		t.Fatal(err)
	}
	assertMissing(t, s, target.ObjectKey)
	current, err := s.Edit(ctx, author, id)
	if err != nil || current.EditVersion != 2 {
		t.Fatalf("编辑版本异常：%+v，%v", current, err)
	}
	if body, err := s.Content(ctx, current); err != nil || body != "同一份上传" {
		t.Fatalf("成功保存的正文应可读取：%q，%v", body, err)
	}
}
