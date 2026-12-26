package post

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"folio/internal/idgen"
)

func TestDetailWaiters(t *testing.T) {
	id, err := idgen.New()
	if err != nil {
		t.Fatal(err)
	}
	public := &DetailSnapshot{postFields: postFields{ID: id, Title: "公开版"}}
	for _, tc := range []struct {
		name string
		read detailRead
		err  error
	}{
		{"公开发布版", detailRead{post: &Post{ID: id, AuthorID: 1, Status: statusPublished, Visibility: visibilityPublic}, public: public}, nil},
		{"新稿", detailRead{post: &Post{ID: id, AuthorID: 1, Status: statusDraft}}, nil},
		{"私密发布版", detailRead{post: &Post{ID: id, AuthorID: 1, Status: statusPublished, Visibility: "private"}}, nil},
		{"已删除", detailRead{post: &Post{ID: id, AuthorID: 1, Status: statusDeleted, Visibility: visibilityPublic}}, nil},
		{"查无记录", detailRead{}, ErrPostNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// 并发等待者复用详情，但必须独立确认公开状态。用只读校验器代替真实主库。
				var checks atomic.Int32
				h := &Handler{verifyPublic: func(_ context.Context, d *DetailSnapshot) (bool, error) {
					if d != public {
						t.Errorf("校验了错误的快照")
					}
					checks.Add(1)
					return true, nil
				}}
				_, err, shared := h.flight.Do(DetailCacheKey(id), func() (any, error) {
					for _, viewer := range []uint64{0, 2} {
						go func() {
							got, err := h.readDetail(t.Context(), viewer, id)
							if tc.read.public != nil {
								if err != nil || got != public {
									t.Errorf("读者 %d 未复用公开详情：%v，%v", viewer, got, err)
								}
							} else if got != nil || !errors.Is(err, ErrPostNotFound) {
								t.Errorf("读者 %d 不应看到该笔记：%v，%v", viewer, got, err)
							}
						}()
					}
					synctest.Wait()
					return tc.read, tc.err
				})
				synctest.Wait()
				var want int32
				if tc.read.public != nil {
					want = 2
				}
				if checks.Load() != want {
					t.Errorf("公开版本校验 %d 次，期望 %d 次", checks.Load(), want)
				}
				if !errors.Is(err, tc.err) || !shared {
					t.Fatalf("未合并并发请求：%v", err)
				}
			})
		})
	}
}
