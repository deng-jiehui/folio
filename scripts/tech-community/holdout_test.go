package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

// 独立检查合成技术例子的语义。只用固定小样本，不从帖子、题库或模型执行任何代码。
func TestGoExamples(t *testing.T) {
	t.Run("defer", func(t *testing.T) {
		var order []int
		func() {
			record := func(n int) { order = append(order, n) }
			n := 1
			defer record(n)
			n++
			defer record(n)
			n++
		}()
		if !slices.Equal(order, []int{2, 1}) {
			t.Fatal(order)
		}
	})
	t.Run("fields-per-record", func(t *testing.T) {
		for _, count := range []int{-1, 0} {
			r := csv.NewReader(strings.NewReader("a,b\nc\n"))
			r.FieldsPerRecord = count
			rows, err := r.ReadAll()
			if count == 0 && !errors.Is(err, csv.ErrFieldCount) || count < 0 && (err != nil || len(rows) != 2) {
				t.Fatalf("列数设置 %d，结果 %d 行，错误 %v", count, len(rows), err)
			}
		}
	})
	t.Run("utf8", func(t *testing.T) {
		const s = "社区"
		if len(s) != 6 || utf8.RuneCountInString(s) != 2 || utf8.RuneCountInString("\xff") != 1 {
			t.Fatal("字节或码点数不匹配")
		}
	})
	t.Run("environment", func(t *testing.T) {
		const key = "XNS_TEST_ONLY_EMPTY_VARIABLE"
		t.Setenv(key, "")
		value, ok := os.LookupEnv(key)
		if !ok || value != "" || os.Getenv(key) != "" {
			t.Fatal("应能区分空值和未设置")
		}
	})
	t.Run("parse", func(t *testing.T) {
		n, err := strconv.ParseInt("0x2a", 0, 64)
		if err != nil || n != 42 || !slices.Equal(strings.Fields("  a\t\nb "), []string{"a", "b"}) {
			t.Fatal("进制或空白切分错误")
		}
	})
	t.Run("buffer", func(t *testing.T) {
		b := bytes.NewBufferString("left")
		view := b.Bytes()
		copyOf := bytes.Clone(view)
		view[0] = 'L'
		if b.String() != "Left" || string(copyOf) != "left" {
			t.Fatal("别名或复制关系不符")
		}
	})
	t.Run("map", func(t *testing.T) {
		m := map[string]int{"a": 1, "b": 2}
		alias := m
		for k := range m {
			delete(m, k)
		}
		if len(alias) != 0 || m == nil {
			t.Fatal("原映射未清理")
		}
		m["b"] = 3
		clear(m)
		if len(alias) != 0 || m == nil {
			t.Fatal("clear 未作用在原映射")
		}
	})
	t.Run("clock", func(t *testing.T) {
		start := time.Now()
		b, err := start.MarshalBinary()
		var v time.Time
		if err != nil || v.UnmarshalBinary(b) != nil || !start.Equal(v) || v != v.Round(0) || time.Since(start) < 0 {
			t.Fatal("往返序列化丢失时间点或保留了进程内读数")
		}
	})
	t.Run("end-of-stream", func(t *testing.T) {
		n, err := io.Copy(io.Discard, strings.NewReader("ok"))
		if err != nil || n != 2 || errors.Join(nil, nil) != nil {
			t.Fatal("结束状态不符")
		}
	})
	t.Run("shallow-copy", func(t *testing.T) {
		v := 1
		src := []*int{&v}
		clone := slices.Clone(src)
		*clone[0] = 2
		if *src[0] != 2 || &clone[0] == &src[0] {
			t.Fatal("复制深度不符")
		}
	})
	t.Run("extension", func(t *testing.T) {
		if filepath.Ext("report.tar.gz") != ".gz" {
			t.Fatal("后缀不符")
		}
	})
	t.Run("empty-pool", func(t *testing.T) {
		// 仅验证空池，不能以一次复用成功推断下次也能复用。
		var pool sync.Pool
		if pool.Get() != nil {
			t.Fatal("没有初始对象或构造函数")
		}
	})
}
