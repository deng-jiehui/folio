package post

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"

	"folio/internal/idgen"
	"folio/internal/messaging"
)

func TestTrashLifecycle(t *testing.T) {
	s := integrationService(t)
	ctx, author := t.Context(), randomAuthorID()
	id := readyDraft(t, s, author)
	p, err := s.Publish(ctx, author, id, visibilityPublic, 3)
	if err != nil {
		t.Fatal(err)
	}
	title := "未发布的标题"
	edit, err := s.SaveDraft(ctx, author, id, DraftUpdate{Title: &title, EditVersion: p.EditVersion})
	if err != nil {
		t.Fatal(err)
	}
	imageKey := newObjectKey(id, ".png")
	if _, err := s.storage.mc.PutObject(ctx, s.storage.bucket, imageKey, strings.NewReader("test"), 4, minio.PutObjectOptions{}); err != nil {
		t.Fatal(err)
	}
	// 多出一条关系，确保清理不会在第一批 500 条后提前结束。
	for _, table := range []string{"post_likes", "post_favorites"} {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO `+table+` (user_id,post_id)
			WITH RECURSIVE users(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM users WHERE n<501)
			SELECT n,? FROM users`, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Delete(ctx, author, id); err != nil {
		t.Fatal(err)
	}
	list := func(user uint64) []TrashItem {
		t.Helper()
		rows, err := s.Trash(ctx, user, time.Time{}, idgen.ID{}, 10)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	rows := list(author)
	if len(rows) != 1 || rows[0].Title != p.Title || rows[0].Visibility != visibilityPublic ||
		rows[0].ExpiresAt.Sub(rows[0].DeletedAt) != 30*24*time.Hour || len(list(author+1)) != 0 {
		t.Fatalf("trash: %+v", rows)
	}
	v := rows[0].EditVersion
	if err := s.Purge(ctx, author+1, id, v); !errors.Is(err, ErrPostNotFound) {
		t.Fatalf("foreign purge: %v", err)
	}
	if err := s.Restore(ctx, author, id, v); err != nil {
		t.Fatal(err)
	}
	if err := s.expirePost(ctx, id); err != nil {
		t.Fatal(err)
	}
	restored, err := s.Edit(ctx, author, id)
	if err != nil || restored.Visibility != visibilityPublic || restored.Title != p.Title || !restored.PublishedAt.Equal(*p.PublishedAt) || len(list(author)) != 0 {
		t.Fatalf("restored: %+v %v", restored, err)
	}
	if _, err := s.Get(ctx, 0, id); err != nil {
		t.Fatalf("public after restore: %v", err)
	}
	if _, err := s.SaveDraft(ctx, author, id, DraftUpdate{Title: &title, EditVersion: edit.EditVersion}); !errors.Is(err, ErrEditConflict) {
		t.Fatalf("stale save: %v", err)
	}
	if err := s.Delete(ctx, author, id); err != nil {
		t.Fatal(err)
	}
	if err := s.Restore(ctx, author, id, v); !errors.Is(err, ErrTrashConflict) {
		t.Fatalf("stale restore: %v", err)
	}
	if err := s.Purge(ctx, author, id, v); !errors.Is(err, ErrTrashConflict) {
		t.Fatalf("stale purge: %v", err)
	}
	if err := s.Purge(ctx, author, id, list(author)[0].EditVersion); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(postMessageTypes(t, s, id), []string{messaging.PostPublished, messaging.PostDeleted, messaging.PostUpdated, messaging.PostDeleted}) {
		t.Fatal("unexpected messages")
	}
	purge := cleanupMessage(t, s, id, messaging.PostPurge)
	for range 2 {
		if err := s.HandleCleanup(ctx, purge); err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range []string{"post_drafts", "post_likes", "post_favorites"} {
		var n int
		if err := s.db.GetContext(ctx, &n, "SELECT COUNT(*) FROM "+table+" WHERE post_id=?", id); err != nil || n != 0 {
			t.Fatalf("%s: %d %v", table, n, err)
		}
	}
	for _, key := range []string{p.ContentKey, imageKey} {
		if _, err := s.storage.mc.StatObject(ctx, s.storage.bucket, key, minio.StatObjectOptions{}); minio.ToErrorResponse(err).Code != minio.NoSuchKey {
			t.Fatalf("%s: %v", key, err)
		}
	}
}

func TestRestoreKeepsVisibilityAtDeletion(t *testing.T) {
	s := integrationService(t)
	ctx, author := t.Context(), randomAuthorID()
	id := readyDraft(t, s, author)
	if _, err := s.Publish(ctx, author, id, visibilityPublic, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetVisibility(ctx, author, id, "private"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, author, id); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Trash(ctx, author, time.Time{}, idgen.ID{}, 10)
	if err != nil || len(rows) != 1 || rows[0].Visibility != "private" {
		t.Fatalf("回收站应显示删除前的私密状态：%+v，%v", rows, err)
	}
	if err := s.Restore(ctx, author, id, rows[0].EditVersion); err != nil {
		t.Fatal(err)
	}
	if p, err := s.Get(ctx, author, id); err != nil || p.Visibility != "private" {
		t.Fatalf("恢复后应保留私密状态：%+v，%v", p, err)
	}
	if _, err := s.Get(ctx, 0, id); !errors.Is(err, ErrPostNotFound) {
		t.Fatalf("游客不应读到恢复后的私密笔记：%v", err)
	}
}

func TestExpiredTrashCannotReturn(t *testing.T) {
	s := integrationService(t)
	ctx, author := t.Context(), randomAuthorID()
	id := readyDraft(t, s, author)
	p, err := s.Publish(ctx, author, id, visibilityPublic, 3)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, author, id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "UPDATE posts SET deleted_at=NOW(3)-INTERVAL 30 DAY WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Restore(ctx, author, id, p.EditVersion+1) }()
	if err := s.cleanTrash(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, ErrPostNotFound) {
		t.Fatalf("restore expired: %v", err)
	}
	if _, err := findPost(ctx, s.db, id); !errors.Is(err, ErrPostNotFound) {
		t.Fatalf("expired row: %v", err)
	}
	cleanupMessage(t, s, id, messaging.PostPurge)
}

func TestPublishAndDiscardCompete(t *testing.T) {
	s := integrationService(t)
	ctx, author := t.Context(), randomAuthorID()
	id := readyDraft(t, s, author)
	p, err := s.Publish(ctx, author, id, visibilityPublic, 3)
	if err != nil {
		t.Fatal(err)
	}
	title := "新版"
	edit, err := s.SaveDraft(ctx, author, id, DraftUpdate{Title: &title, EditVersion: p.EditVersion})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.DiscardEdit(ctx, author, id, edit.EditVersion) }()
	_, publishErr := s.PublishEdit(ctx, author, id, edit.EditVersion)
	discardErr := <-done
	published := publishErr == nil && errors.Is(discardErr, ErrEditConflict)
	discarded := discardErr == nil && errors.Is(publishErr, ErrEditConflict)
	if !published && !discarded {
		t.Fatalf("publish %v discard %v", publishErr, discardErr)
	}
}
