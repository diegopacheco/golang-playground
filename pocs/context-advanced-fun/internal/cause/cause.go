package cause

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	ErrReplicaDown  = errors.New("replica down")
	ErrUpstreamSlow = errors.New("upstream too slow")
)

type Task func(ctx context.Context) error

func FirstFailure(ctx context.Context, tasks ...Task) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var wg sync.WaitGroup
	for i, task := range tasks {
		wg.Go(func() {
			if err := task(ctx); err != nil {
				cancel(fmt.Errorf("task %d: %w", i, err))
			}
		})
	}
	wg.Wait()
	return context.Cause(ctx)
}

func WithBudget(ctx context.Context, budget time.Duration, call Task) error {
	ctx, cancel := context.WithTimeoutCause(ctx, budget, ErrUpstreamSlow)
	defer cancel()
	err := call(ctx)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%w: %w", err, context.Cause(ctx))
	}
	return err
}
