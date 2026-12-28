package search

import (
	"encoding/json"
	"strings"
	"testing"

	"folio/internal/idgen"
	"folio/internal/intent"
	"folio/internal/post"
)

func TestOnlyRetrievePublicBody(t *testing.T) {
	query := bodyQuery(intent.ForEvidence("Python 如何批量读取多个文件？"), "命令行")
	body, err := json.Marshal(query)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{`"visible":true`, `"tags":"命令行"`, `"minimum_should_match"`, `"body"`, `"post_id"`} {
		if !strings.Contains(string(body), s) {
			t.Errorf("缺少 %s %s", s, body)
		}
	}
	if strings.Contains(string(body), "highlight") || query["size"].(int) > 12 {
		t.Error("正文补召回不分页、不取高亮或过多正文")
	}
	id, _ := idgen.New()
	second, _ := idgen.New()
	docs := []Candidate{{ID: id, Revision: 2, Title: "过期标题"}, {ID: second, Revision: 1}}
	row := &post.Post{Revision: 2, Title: "当前标题", Tags: post.Tags{"命令行"}}
	rows := map[idgen.ID]*post.Post{id: row}
	if got := visibleBodies(docs, rows, "命令行"); len(got) != 1 || got[0].Title != row.Title {
		t.Fatal("必须复查并使用主库中的元数据", got)
	}
	if len(visibleBodies(docs, rows, "数据库")) != 0 {
		t.Error("跨标签")
	}
	row.Hidden = true
	if len(visibleBodies(docs, rows, "")) > 0 {
		t.Error("包含已下架内容")
	}
	row.Hidden = false
	row.Revision++
	if len(visibleBodies(docs, rows, "")) > 0 {
		t.Error("使用了过期版本")
	}
}
