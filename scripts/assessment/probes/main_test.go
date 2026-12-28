package main

import "testing"

func TestRuntimeCounterexamples(t *testing.T) {
	r := probe()
	if r.SelectClosed != "send on closed channel" || r.CloseTwice != "close of closed channel" {
		t.Fatal("通道行为有变")
	}
	if r.NilRead != 0 || r.NilWrite == "" {
		t.Fatal("nil map 读写验证失败")
	}
	if r.Lengths != [3]int{2, 3, 7} || r.OldAfterGrowth != 0 || r.MapLength != 0 {
		t.Fatal("切片长度、容量或映射写回行为有变")
	}
	if !r.WaitReturned {
		t.Fatal("未能验证零计数等待的先后顺序")
	}
}
