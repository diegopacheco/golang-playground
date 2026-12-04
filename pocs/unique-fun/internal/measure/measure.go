package measure

import (
	"runtime"
	"time"
)

type Usage struct {
	Allocs    uint64
	HeapBytes int64
}

func Heap[T any](build func() (T, error)) (T, Usage, error) {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	v, err := build()
	runtime.GC()
	runtime.ReadMemStats(&after)
	usage := Usage{
		Allocs:    after.Mallocs - before.Mallocs,
		HeapBytes: int64(after.HeapAlloc) - int64(before.HeapAlloc),
	}
	return v, usage, err
}

func Time(rounds int, f func() int) (time.Duration, int) {
	result := 0
	start := time.Now()
	for range rounds {
		result = f()
	}
	return time.Since(start) / time.Duration(max(rounds, 1)), result
}
