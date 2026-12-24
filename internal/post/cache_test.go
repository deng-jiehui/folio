package post

import (
	"errors"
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
				// 先登记一个未完成的调用。等待者没有数据库连接，必须在查笔记之前加入。
				h := &Handler{}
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
				if !errors.Is(err, tc.err) || !shared {
					t.Fatalf("未合并并发请求：%v", err)
				}
			})
		})
	}
}
