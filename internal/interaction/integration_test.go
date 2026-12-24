package interaction

import (
	"context"
	"errors"
	"math/rand/v2"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"

	"folio/internal/idgen"
	"folio/internal/post"
)

func integrationEnv(t *testing.T) (*Service, *sqlx.DB) {
	t.Helper()
	if os.Getenv("FOLIO_INTEGRATION") != "1" {
		t.Skip("set FOLIO_INTEGRATION=1 to run integration tests")
	}
	db, err := sqlx.Open("mysql", "folio:folio@tcp(127.0.0.1:3306)/folio?parseTime=true&loc=UTC")
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	t.Cleanup(func() { _ = rdb.Close(); _ = db.Close() })
	return NewService(db, rdb), db
}

func TestInteractionState(t *testing.T) {
	svc, db := integrationEnv(t)
	ctx := context.Background()
	postID, err := idgen.New()
	if err != nil {
		t.Fatal(err)
	}
	userID := rand.Uint64N(1<<62) + 1
	if _, err := db.ExecContext(ctx, `INSERT INTO posts (id, author_id, tags, published_at)
		VALUES (?, 1, '[]', NOW(3))`, postID); err != nil {
		t.Fatal(err)
	}
	steps := []struct {
		relation relationship
		on, want bool
	}{
		{like, true, true}, {like, true, false}, {favorite, true, true},
		{like, false, true}, {like, false, false}, {like, true, true}, {favorite, true, false},
	}
	for _, step := range steps {
		if got, err := svc.set(ctx, userID, postID, step.relation, step.on); err != nil || got != step.want {
			t.Fatalf("%+v: changed %v, err %v", step, got, err)
		}
	}
	states, err := svc.States(ctx, userID, []idgen.ID{postID})
	if err != nil || states[postID] != (State{Liked: true, Faved: true}) {
		t.Fatalf("states %v, err %v", states, err)
	}
	// 转私密尚未提交时，读者仍能按主库已提交的公开状态点赞。
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	if _, err := tx.ExecContext(ctx, "UPDATE posts SET visibility = 'private' WHERE id = ?", postID); err != nil {
		t.Fatal(err)
	}

	lockedCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if changed, err := svc.set(lockedCtx, userID, postID, like, false); err != nil || !changed {
		t.Fatalf("cancel like while post is locked: changed %v, err %v", changed, err)
	}
	if changed, err := svc.set(lockedCtx, userID, postID, like, true); err != nil || !changed {
		t.Fatalf("like before visibility change commits: changed %v, err %v", changed, err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if changed, err := svc.set(ctx, userID, postID, like, false); err != nil || !changed {
		t.Fatalf("cancel like after visibility change: changed %v, err %v", changed, err)
	}
	if changed, err := svc.set(ctx, userID, postID, like, true); changed || !errors.Is(err, post.ErrPostNotFound) {
		t.Fatalf("like after visibility change: changed %v, err %v", changed, err)
	}
	// 转私密前已经收藏过，重试时仍须先检查可见性。
	if changed, err := svc.set(ctx, userID, postID, favorite, true); changed || !errors.Is(err, post.ErrPostNotFound) {
		t.Fatalf("repeat favorite after visibility change: changed %v, err %v", changed, err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE posts SET deleted_at=NOW(3) WHERE id = ?", postID); err != nil {
		t.Fatal(err)
	}
	if changed, err := svc.set(ctx, userID, postID, favorite, false); err != nil || !changed {
		t.Fatalf("cancel after post deletion: changed %v, err %v", changed, err)
	}
	if changed, err := svc.set(ctx, userID, postID, favorite, false); err != nil || changed {
		t.Fatalf("repeat cancel after post deletion: changed %v, err %v", changed, err)
	}
}

func TestInteractionVisibility(t *testing.T) {
	svc, db := integrationEnv(t)
	ctx := t.Context()
	postID, err := idgen.New()
	if err != nil {
		t.Fatal(err)
	}
	author := rand.Uint64N(1<<62) + 1
	reader := author + 1
	check := func(user uint64, visible bool) {
		t.Helper()
		for _, relation := range []relationship{like, favorite} {
			changed, err := svc.set(ctx, user, postID, relation, true)
			if changed != visible || (visible && err != nil) || (!visible && !errors.Is(err, post.ErrPostNotFound)) {
				t.Fatalf("%s for user %d, visible %v: changed %v, err %v", relation, user, visible, changed, err)
			}
			// 取消应当恰好删掉刚才允许写入的关系。
			if removed, err := svc.set(ctx, user, postID, relation, false); err != nil || removed != visible {
				t.Fatalf("%s for user %d, visible %v: removed %v, err %v", relation, user, visible, removed, err)
			}
		}
	}
	check(reader, false)
	if _, err := db.ExecContext(ctx, `INSERT INTO posts (id, author_id, visibility, tags, published_at)
		VALUES (?, ?, 'private', '[]', NOW(3))`, postID, author); err != nil {
		t.Fatal(err)
	}
	check(reader, false)
	check(author, true)
	if _, err := db.ExecContext(ctx, "UPDATE posts SET deleted_at=NOW(3) WHERE id = ?", postID); err != nil {
		t.Fatal(err)
	}
	check(author, false)
}

func TestConcurrentLikes(t *testing.T) {
	svc, db := integrationEnv(t)
	ctx := context.Background()
	postID, err := idgen.New()
	if err != nil {
		t.Fatal(err)
	}
	userID := rand.Uint64N(1<<62) + 1
	if _, err := db.ExecContext(ctx, `INSERT INTO posts (id, author_id, tags, published_at)
		VALUES (?, 1, '[]', NOW(3))`, postID); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			if _, err := svc.set(ctx, userID, postID, like, true); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	var likes int
	if err := db.GetContext(ctx, &likes, "SELECT COUNT(*) FROM post_likes WHERE post_id = ?", postID); err != nil || likes != 1 {
		t.Fatalf("like rows %d, err %v", likes, err)
	}
}
