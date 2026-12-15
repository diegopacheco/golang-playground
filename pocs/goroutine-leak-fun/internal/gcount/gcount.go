package gcount

import (
	"runtime"
	"time"
)

type Count struct {
	Before int
	After  int
}

func (c Count) Leaked() int {
	return max(c.After-c.Before, 0)
}

func Measure(run func()) Count {
	before := runtime.NumGoroutine()
	run()
	return Count{Before: before, After: settle(before)}
}

func settle(target int) int {
	for range 200 {
		if n := runtime.NumGoroutine(); n <= target {
			return n
		}
		time.Sleep(time.Millisecond)
	}
	return runtime.NumGoroutine()
}
