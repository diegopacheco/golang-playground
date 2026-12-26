package collect

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"time"
)

var ErrNotReached = errors.New("condition not reached")

func Until(ctx context.Context, attempts int, cond func() bool) (int, error) {
	for i := 1; i <= attempts; i++ {
		runtime.GC()
		if cond() {
			return i, nil
		}
		select {
		case <-ctx.Done():
			return i, fmt.Errorf("wait for GC: %w", ctx.Err())
		case <-time.After(5 * time.Millisecond):
		}
	}
	return attempts, fmt.Errorf("after %d GC cycles: %w", attempts, ErrNotReached)
}
