package lazyconf

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func TestConfigIsReadOnceUnderConcurrency(t *testing.T) {
	var reads atomic.Int32
	l := New(func() ([]byte, error) {
		reads.Add(1)
		return []byte(`{"region":"sa-east-1","workers":8}`), nil
	})
	if reads.Load() != 0 {
		t.Fatal("New must not read: the point is to pay only on first use")
	}
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			c, err := l.Config()
			if err != nil || c.Workers != 8 {
				t.Errorf("got %+v %v", c, err)
			}
			if l.Summary() != "sa-east-1 with 8 workers" {
				t.Errorf("summary %q", l.Summary())
			}
		})
	}
	wg.Wait()
	if reads.Load() != 1 {
		t.Fatalf("read %d times, want 1", reads.Load())
	}
}

func TestErrorIsCachedToo(t *testing.T) {
	errDisk := errors.New("disk offline")
	var reads atomic.Int32
	l := New(func() ([]byte, error) {
		reads.Add(1)
		return nil, errDisk
	})
	for range 3 {
		if _, err := l.Config(); !errors.Is(err, errDisk) {
			t.Fatalf("got %v, want errDisk", err)
		}
	}
	if reads.Load() != 1 {
		t.Fatalf("read %d times, want 1: OnceValues caches the error and never retries", reads.Load())
	}
	if got := l.Summary(); got != "unavailable: read config: disk offline" {
		t.Fatalf("summary %q", got)
	}
}
