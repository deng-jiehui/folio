package search

import (
	"strings"
	"testing"

	"folio/internal/post"
)

func TestSuggestionFullTitleAndAuthorization(t *testing.T) {
	prefix := "python " + strings.Repeat("a", 43)
	for _, tc := range []struct {
		name     string
		text     string
		indexed  string
		visible  bool
		revision uint64
		current  *post.Post
		want     string
	}{
		{"短标题", "git", "git", true, 1, &post.Post{Title: "git", Revision: 1}, "git"},
		{"联想被截短", prefix, prefix + " 完整标题", true, 2, &post.Post{Title: prefix + " 完整标题", Revision: 2}, prefix + " 完整标题"},
		{"同前缀改名", prefix, prefix + " 旧", true, 2, &post.Post{Title: prefix + " 新", Revision: 2}, ""},
		{"版本落后", "git", "git", true, 2, &post.Post{Title: "git", Revision: 3}, ""},
		{"索引已撤下", "git", "git", false, 1, &post.Post{Title: "git", Revision: 1}, ""},
		{"主库已撤下", "git", "git", true, 1, nil, ""},
		{"缺少版本", "git", "git", true, 0, &post.Post{Title: "git"}, ""},
		{"选项错位", "python", "git", true, 2, &post.Post{Title: "git", Revision: 2}, ""},
		{"选项缺失", "", "git", true, 2, &post.Post{Title: "git", Revision: 2}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var match suggestion
			match.Text = tc.text
			match.Source.Title = tc.indexed
			match.Source.Revision = tc.revision
			match.Source.Visible = tc.visible
			if got := match.currentTitle(tc.current); got != tc.want {
				t.Fatalf("实际标题 %q，预期 %q", got, tc.want)
			}
		})
	}
}
