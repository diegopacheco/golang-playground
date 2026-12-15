package leak

import (
	"context"
	"time"
)

func PollLeaky(interval time.Duration, poll func()) {
	go func() {
		t := time.NewTicker(interval)
		for range t.C {
			poll()
		}
	}()
}

func PollFixed(ctx context.Context, interval time.Duration, poll func()) {
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				poll()
			}
		}
	}()
}
