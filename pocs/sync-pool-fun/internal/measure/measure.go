package measure

import (
	"runtime"
	"time"
)

type Usage struct {
	Allocs uint64
	Bytes  uint64
	Took   time.Duration
}

func Run(f func() error) (Usage, error) {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	start := time.Now()
	err := f()
	took := time.Since(start)
	runtime.ReadMemStats(&after)
	return Usage{
		Allocs: after.Mallocs - before.Mallocs,
		Bytes:  after.TotalAlloc - before.TotalAlloc,
		Took:   took,
	}, err
}
