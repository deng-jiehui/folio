package relation

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"

	"folio/internal/user"
)

// 集成测试连接 make deps-up 启动的 MySQL 与 Redis，以 FOLIO_INTEGRATION=1 门控。

func integrationService(t *testing.T) *Service {
	t.Helper()
	if os.Getenv("FOLIO_INTEGRATION") != "1" {
		t.Skip("set FOLIO_INTEGRATION=1 to run integration tests")
	}
	db, err := sqlx.Open("mysql", "folio:folio@tcp(127.0.0.1:3306)/folio?parseTime=true&loc=UTC")
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	t.Cleanup(func() {
		_ = rdb.Close()
		_ = db.Close()
	})
	return NewService(db, rdb, user.NewService(db, rdb))
}

// newUser 直接插入一个用户作为测试数据。
func newUser(t *testing.T, svc *Service) uint64 {
	t.Helper()
	res, err := svc.db.ExecContext(context.Background(),
		"INSERT INTO users (email, password_hash, nickname) VALUES (?, 'x', 'tester')",
		fmt.Sprintf("rel-%d@example.com", rand.Uint64()))
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return uint64(id)
}

func TestFollowIsIdempotent(t *testing.T) {
	svc := integrationService(t)
	ctx := context.Background()
	alice, bob := newUser(t, svc), newUser(t, svc)
	for _, want := range []bool{true, false} {
		if got, err := svc.Follow(ctx, alice, bob); err != nil || got != want {
			t.Fatalf("follow changed = %v, err = %v; want %v", got, err, want)
		}
	}
	if _, err := svc.Follow(ctx, alice, alice); !errors.Is(err, ErrFollowSelf) {
		t.Fatalf("follow self returned %v", err)
	}
	for _, want := range []bool{true, false} {
		if got, err := svc.Unfollow(ctx, alice, bob); err != nil || got != want {
			t.Fatalf("unfollow changed = %v, err = %v; want %v", got, err, want)
		}
	}
}

func TestListPagination(t *testing.T) {
	svc := integrationService(t)
	ctx := context.Background()
	alice := newUser(t, svc)
	var people []uint64
	older := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newer := older.Add(time.Millisecond)
	for i := range 5 {
		other := newUser(t, svc)
		at := newer
		if i == 4 {
			at = older
		}
		if _, err := svc.db.ExecContext(ctx,
			`INSERT INTO follows (user_id, followee_id, created_at) VALUES (?, ?, ?), (?, ?, ?)`,
			alice, other, at, other, alice, at); err != nil {
			t.Fatal(err)
		}
		people = append(people, other)
	}
	want := []uint64{people[3], people[2], people[1], people[0], people[4]}
	for _, list := range []func(context.Context, uint64, string, int) ([]uint64, string, error){svc.Followings, svc.Followers} {
		first, next, err := list(ctx, alice, "", 2)
		if err != nil || next == "" || !slices.Equal(first, want[:2]) {
			t.Fatalf("first page %v, %q, %v", first, next, err)
		}
		last, next, err := list(ctx, alice, next, 3)
		if err != nil || next != "" || !slices.Equal(last, want[2:]) {
			t.Fatalf("last page %v, %q, %v", last, next, err)
		}
	}
	if changed, err := svc.Unfollow(ctx, want[0], alice); err != nil || !changed {
		t.Fatalf("unfollow changed %v, err %v", changed, err)
	}
	fans, _, err := svc.Followers(ctx, alice, "", 5)
	if err != nil || !slices.Equal(fans, want[1:]) {
		t.Fatalf("followers after unfollow: %v, %v", fans, err)
	}
}

func TestStatus(t *testing.T) {
	svc := integrationService(t)
	ctx := context.Background()
	alice, bob := newUser(t, svc), newUser(t, svc)
	if _, err := svc.Follow(ctx, bob, alice); err != nil {
		t.Fatal(err)
	}

	st, err := svc.Status(ctx, alice, bob)
	if err != nil {
		t.Fatal(err)
	}
	if st.Following || !st.FollowedBy {
		t.Fatalf("status = %+v, want followed by bob only", st)
	}
}
