package memwatch

import (
	"testing"
	"time"
)

var sink []byte

func TestPeakSeesMemoryHeldWhileWatching(t *testing.T) {
	stop := Start(time.Millisecond)
	sink = make([]byte, 32<<20)
	time.Sleep(20 * time.Millisecond)
	s := stop()
	if s.PeakHeap < 32<<20 {
		t.Fatalf("PeakHeap = %d, want at least 32 MiB because the buffer was alive during sampling", s.PeakHeap)
	}
	if s.TotalAlloc < 32<<20 || s.Samples < 2 {
		t.Fatalf("TotalAlloc=%d Samples=%d, want the allocation counted and more than one sample", s.TotalAlloc, s.Samples)
	}
	sink = nil
}
