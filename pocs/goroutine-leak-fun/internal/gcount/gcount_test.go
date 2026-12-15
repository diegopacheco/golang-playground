package gcount

import "testing"

func TestMeasureCountsGoroutinesThatNeverExit(t *testing.T) {
	block := make(chan struct{})
	defer close(block)
	c := Measure(func() {
		for range 3 {
			go func() { <-block }()
		}
	})
	if c.Leaked() != 3 {
		t.Fatalf("Leaked() = %d (before=%d after=%d), want 3 blocked goroutines", c.Leaked(), c.Before, c.After)
	}
}

func TestMeasureWaitsForGoroutinesThatExitSoon(t *testing.T) {
	c := Measure(func() {
		for range 3 {
			go func() {}()
		}
	})
	if c.Leaked() != 0 {
		t.Fatalf("Leaked() = %d, goroutines that finish on their own are not leaks", c.Leaked())
	}
}
