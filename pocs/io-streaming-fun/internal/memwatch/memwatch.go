package memwatch

import (
	"runtime"
	"time"
)

type Stats struct {
	PeakHeap   uint64
	TotalAlloc uint64
	NumGC      uint32
	Samples    int
}

func Start(every time.Duration) func() Stats {
	var base runtime.MemStats
	runtime.ReadMemStats(&base)
	stop := make(chan struct{})
	done := make(chan Stats)
	go func() {
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		s := Stats{}
		var m runtime.MemStats
		for {
			runtime.ReadMemStats(&m)
			s.PeakHeap = max(s.PeakHeap, m.HeapAlloc)
			s.Samples++
			select {
			case <-stop:
				s.TotalAlloc = m.TotalAlloc - base.TotalAlloc
				s.NumGC = m.NumGC - base.NumGC
				done <- s
				return
			case <-ticker.C:
			}
		}
	}()
	return func() Stats {
		close(stop)
		return <-done
	}
}
