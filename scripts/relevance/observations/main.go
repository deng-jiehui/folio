// 只检查预先写好的固定行为，不编译或运行模型输出。
package main

import (
	"fmt"
	"unicode/utf8"
)

func deferred() int {
	i := 3
	defer fmt.Println(i)
	i = 8
	return i
}

func main() {
	if deferred() != 8 {
		panic("未执行登记之后的重新赋值")
	}
	fmt.Println(len("你好"), utf8.RuneCountInString("你好"))
	// 无缓冲且接收方尚未运行，观察能否立即发送，避免测试本身挂起。
	direct := make(chan int)
	select {
	case direct <- 9:
		fmt.Println("sent")
	default:
		fmt.Println("blocked")
	}
	buffered := make(chan int, 1)
	buffered <- 9
	close(buffered)
	for range 2 {
		n, ok := <-buffered
		fmt.Println(n, ok)
	}
}
