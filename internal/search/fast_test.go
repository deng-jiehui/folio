package search

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"folio/internal/idgen"
	"folio/internal/semantic"
)

func TestLongFirstPageKeepsFreshHighlightedHits(t *testing.T) {
	t.Setenv("XNS_TITLE_URL", "")
	s, fake := fixtureES(t)
	for _, q := range []string{"如何在日志中查找请求头？", "how to find headers in a log"} {
		fake.next("", false)
		firstPage, err := s.firstKeywordPage(t.Context(), q, "")
		if err != nil || first(firstPage.Hits.Hits[0].Highlight["body"]) != "正文" {
			t.Fatal("首屏未取回高亮", err)
		}
		fake.next("修订", false)
		updated, err := s.firstKeywordPage(t.Context(), q, "")
		if err != nil || first(updated.Hits.Hits[0].Highlight["body"]) != "正文修订" {
			t.Fatal("未采用本次 ES 返回的修订", err)
		}
	}
	fake.expect(t, "完整", "校验缓存", "完整", "完整", "校验缓存", "完整")
	if searchQuery("检索", "")["track_total_hits"] != false {
		t.Fatal("首屏和翻页均无需计算总数")
	}
}

func TestPageBoundRetainsEveryBoostedRevision(t *testing.T) {
	var lexical []semantic.TitleHit
	for i := range 32 {
		id, err := idgen.Parse(fmt.Sprintf("01887ceb-f95d-71a7-9800-%012x", i))
		if err != nil {
			t.Fatal(err)
		}
		lexical = append(lexical, semantic.TitleHit{ID: id, Revision: 1})
	}
	extra, err := idgen.Parse("01887ceb-f95d-71a7-9800-0000000000de")
	if err != nil {
		t.Fatal(err)
	}
	additions := []semantic.TitleHit{lexical[0], {ID: extra, Revision: 2}}
	ids := candidateIDs(lexical, additions)
	if len(ids) != 33 || !slices.Contains(ids, extra.String()) || !slices.Contains(ids, lexical[31].ID.String()) {
		t.Fatal("首屏必须包括完整词法头部以及所有额外提分候选")
	}
	if candidateIDs(lexical[:pageSize], additions) != nil {
		t.Fatal("候选不足不能限制后续查询")
	}
}

func TestFrequentHintsSurviveOneOffQueries(t *testing.T) {
	var cache titleCache
	hits := 0
	hot := highlightKey("必须复查修订的常用问题", "")
	lookup := func() ([]semantic.TitleHit, error) { hits++; return []semantic.TitleHit{{Revision: 1}}, nil }
	cache.retrieve(t.Context(), hot, lookup)
	initial := cache.recent[hot]
	initial.expires = time.Now().Add(time.Minute)
	cache.recent[hot] = initial
	cache.retrieve(t.Context(), hot, lookup)
	for i := 0; i < maxHighlightPages*2; i++ {
		cache.retrieve(t.Context(), highlightKey(fmt.Sprint(i), ""), lookup)
	}
	calls := hits
	cache.retrieve(t.Context(), hot, lookup)
	if hits != calls || len(cache.recent) > maxHighlightPages {
		t.Fatal("一次性查询排挤了活跃的提示，或者容量失守")
	}
	entry := cache.recent[hot]
	entry.expires = time.Now().Add(-time.Second)
	cache.recent[hot] = entry
	cache.retrieve(t.Context(), hot, lookup)
	if hits != calls+1 {
		t.Fatal("重复访问不能延长过期时间")
	}
}

func TestHotHighlightSurvivesButStillRechecks(t *testing.T) {
	s, f := fixtureES(t)
	t.Setenv("XNS_TITLE_URL", "")
	for range 2 {
		if _, err := s.firstKeywordPage(t.Context(), "如何维护热点查询", ""); err != nil {
			t.Fatal(err)
		}
	}
	for n := 0; n < 2*maxHighlightPages; n++ {
		if _, err := s.firstKeywordPage(t.Context(), fmt.Sprint(n), ""); err != nil {
			t.Fatal(err)
		}
	}
	if s.fragments.get(highlightKey("如何维护热点查询", ""), time.Now()) == nil {
		t.Fatal("热点丢失")
	}
	f.next("改内容", false)
	out, err := s.firstKeywordPage(t.Context(), "如何维护热点查询", "")
	if err != nil || first(out.Hits.Hits[0].Highlight["body"]) != "正文改内容" {
		t.Fatal("错误地恢复了旧文章")
	}
}
