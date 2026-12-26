package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// 仅检查手写的独立程序片段。题目、标注和帖子都不传给执行器。
func TestFreshGoExamples(t *testing.T) {
	t.Run("启动前计数", func(t *testing.T) {
		var wg sync.WaitGroup
		var n int
		wg.Add(1)
		go func() { defer wg.Done(); n = 3 }()
		wg.Wait()
		if n != 3 {
			t.Fatal(n)
		}
	})
	t.Run("重复扣减", func(t *testing.T) {
		var wg sync.WaitGroup
		wg.Add(1)
		wg.Done()
		defer func() {
			if recover() == nil {
				t.Error("计数负数应当引发异常")
			}
		}()
		wg.Done()
	})
	t.Run("取消原因", func(t *testing.T) {
		ctx, cancel := context.WithCancelCause(t.Context())
		err := errors.New("演示停止")
		cancel(err)
		if ctx.Err() != context.Canceled || context.Cause(ctx) != err {
			t.Error("取消原因丢失")
		}
	})
	t.Run("独立错误值", func(t *testing.T) {
		a, b := errors.New("缺少字段"), errors.New("缺少字段")
		if a == b || a.Error() != b.Error() {
			t.Fatal("同一消息应对应不同的错误对象")
		}
	})
	t.Run("构造器指针", func(t *testing.T) {
		var builder strings.Builder
		appendText := func(b *strings.Builder) { b.WriteString("后") }
		builder.WriteString("前")
		appendText(&builder)
		if builder.String() != "前后" {
			t.Error("没有继续写入")
		}
	})
	t.Run("单次去前缀", func(t *testing.T) {
		if strings.TrimPrefix("aa/aa/1", "aa/") != "aa/1" || strings.TrimPrefix("ab", "cd") != "ab" {
			t.Fail()
		}
	})
	t.Run("空切片", func(t *testing.T) {
		if !slices.Equal([]int{}, []int(nil)) {
			t.Fail()
		}
	})
	t.Run("查找首个或插入点", func(t *testing.T) {
		s := []int{1, 3, 3, 6}
		i, found := slices.BinarySearch(s, 3)
		j, foundGap := slices.BinarySearch(s, 4)
		if i != 1 || !found || j != 3 || foundGap {
			t.Fail()
		}
	})
	t.Run("复制映射", func(t *testing.T) {
		n := 1
		first := map[string]*int{"a": &n}
		second := maps.Clone(first)
		*second["a"] = 8
		delete(second, "a")
		if len(first) != 1 || *first["a"] != 8 {
			t.Fail()
		}
	})
	t.Run("追加和读取", func(t *testing.T) {
		h := make(http.Header)
		h.Add("X-Example", "a")
		h.Add("X-Example", "b")
		if !slices.Equal(h.Values("X-Example"), []string{"a", "b"}) || h.Get("X-Example") != "a" {
			t.Fail()
		}
	})
	t.Run("剩余字节", func(t *testing.T) {
		r := bytes.NewReader([]byte("abc"))
		if _, err := r.ReadByte(); err != nil || r.Len() != 2 || r.Size() != 3 {
			t.Fail()
		}
	})
	t.Run("布尔值", func(t *testing.T) {
		if _, err := strconv.ParseBool("yes"); err == nil {
			t.Fail()
		}
		for _, v := range []string{"1", "0", "TRUE", "f"} {
			if _, err := strconv.ParseBool(v); err != nil {
				t.Error(v)
			}
		}
	})
	t.Run("整数循环", func(t *testing.T) {
		var values []int
		for n := range 3 {
			values = append(values, n)
		}
		for range -1 {
			t.Fatal("负数不应进入循环")
		}
		if !slices.Equal(values, []int{0, 1, 2}) {
			t.Fail()
		}
	})
	t.Run("迭代器中断", func(t *testing.T) {
		stopped := false
		seq := func(yield func(int) bool) {
			if !yield(3) {
				stopped = true
				return
			}
			yield(4)
		}
		for n := range seq {
			if n == 3 {
				break
			}
		}
		if !stopped {
			t.Fatal("退出后应终止迭代")
		}
	})
	t.Run("非零值", func(t *testing.T) {
		if cmp.Or("", "a", "b") != "a" || cmp.Or("", "") != "" {
			t.Fail()
		}
	})
	t.Run("替换字段", func(t *testing.T) {
		h := make(http.Header)
		h.Add("X-Example", "a")
		h.Add("X-Example", "b")
		h.Set("X-Example", "c")
		if !slices.Equal(h.Values("X-Example"), []string{"c"}) {
			t.Fail()
		}
	})
}
