package main

import (
	"slices"
	"testing"
)

func TestSpreadSamples(t *testing.T) {
	for _, tc := range []struct {
		batches, requested int
		want               []int
	}{
		{0, 10, nil}, {1, 3, []int{1}}, {7, 1, []int{4}},
		{3, 3, []int{1, 2, 3}}, {8, 4, []int{1, 3, 5, 8}},
		{8000, 3, []int{1, 4000, 8000}},
	} {
		if got := sampleBatches(tc.batches, tc.requested); !slices.Equal(got, tc.want) {
			t.Errorf("总计 %d 选 %d，得到 %v", tc.batches, tc.requested, got)
		}
	}
}

func TestRankAndMissing(t *testing.T) {
	var s rankCounts
	s.add(1)
	s.add(0)
	s.add(12)
	if s.Queries != 3 || s.Top1 != 1 || s.Top20 != 2 {
		t.Fatalf("排名统计不正确 %+v", s)
	}
}
