// 在本机验证可疑的 Go 断言，不运行来自论坛的代码。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

type behavior struct {
	SelectClosed   string `json:"select_closed"`
	CloseTwice     string `json:"close_twice"`
	NilRead        int    `json:"nil_read"`
	NilWrite       string `json:"nil_write"`
	Lengths        [3]int `json:"old_length_new_length_resliced_value"`
	OldAfterGrowth int    `json:"old_value_after_growth"`
	MapLength      int    `json:"stored_length_without_writeback"`
	WaitReturned   bool   `json:"zero_wait_finished_before_registration"`
}

func panicText(f func()) (out string) {
	defer func() {
		if v := recover(); v != nil {
			out = fmt.Sprint(v)
		}
	}()
	f()
	return
}

func probe() behavior {
	var result behavior
	c := make(chan int)
	close(c)
	result.SelectClosed = panicText(func() {
		select {
		case c <- 1:
		default:
		}
	})
	result.CloseTwice = panicText(func() { close(c) })
	m := map[string]int(nil)
	result.NilRead = m["x"]
	result.NilWrite = panicText(func() { m["x"] = 1 })
	a := make([]int, 2, 5)
	// 保存旧切片头，分别检查追加前后的长度与底层数组。
	b := a
	b = append(b, 7)
	result.Lengths = [3]int{len(a), len(b), a[:3][2]}
	old := make([]int, 2)
	grown := old
	grown = append(grown, 1)
	grown[0] = 9
	result.OldAfterGrowth = old[0]
	words := map[string][]string{"tags": make([]string, 0, 2)}
	more := words["tags"]
	more = append(more, "go")
	if len(more) == 1 {
		result.MapLength = len(words["tags"])
	}

	// 人为控制执行次序，确保 Wait 先看到零，不依靠调度随机性。
	var wg sync.WaitGroup
	start, done := make(chan struct{}), make(chan struct{})
	register := func() { wg.Add(1); defer wg.Done() }
	go func() {
		<-start
		register()
		close(done)
	}()
	wg.Wait()
	result.WaitReturned = true
	close(start)
	<-done
	return result
}

func main() {
	if err := json.NewEncoder(os.Stdout).Encode(probe()); err != nil {
		panic(err)
	}
}
