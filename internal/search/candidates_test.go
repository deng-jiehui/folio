package search

import (
	"slices"
	"testing"

	"folio/internal/idgen"
)

func TestFusionWithIncompleteVectors(t *testing.T) {
	// 第一篇精确匹配的帖子尚无向量，其余命中两条检索路径。
	var all []idgen.ID
	var ranked []rankedID
	for range 13 {
		id, err := idgen.New()
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, id)
		ranked = append(ranked, rankedID{id: id, version: 1})
	}
	var fused []idgen.ID
	for _, r := range fuse(ranked, ranked[1:])[:10] {
		fused = append(fused, r.id)
	}
	if slices.Contains(fused, all[0]) {
		t.Fatal("未复现单边命中落出候选窗口")
	}
	protected := preserveKeywords(fused, all[:10])
	if len(protected) != 10 || protected[0] != all[0] || !slices.Contains(protected, all[1]) || !slices.Contains(protected, all[2]) {
		t.Fatal("融合丢失了高位的关键词命中")
	}
	for i, id := range protected {
		if slices.Contains(protected[:i], id) {
			t.Fatal("重复候选")
		}
	}
	if got := preserveKeywords(fused, all[1:]); !slices.Equal(got, fused) {
		t.Fatal("完整候选不应改变顺序")
	}
	if got := preserveKeywords(nil, all[:1]); !slices.Equal(got, all[:1]) {
		t.Fatal("不应丢失唯一可见的候选")
	}
	if got := preserveKeywords(fused, []idgen.ID{all[12], fused[9], all[11]}); !slices.Contains(got, fused[9]) || len(got) != 10 {
		t.Fatal("补回其他关键词时不能挤掉已在尾部的重要候选")
	}
}
