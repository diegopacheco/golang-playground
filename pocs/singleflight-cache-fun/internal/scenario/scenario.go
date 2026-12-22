package scenario

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/singleflight-cache-fun/internal/cache"
	"github.com/diegopacheco/golang-playground/pocs/singleflight-cache-fun/internal/store"
)

type Config struct {
	Callers int
	Delay   time.Duration
	Key     string
	Value   string
}

type Row struct {
	Mode     cache.Mode
	Key      string
	Callers  int
	Hits     int64
	Errors   int
	FirstErr error
	Took     time.Duration
}

type Wait struct {
	Err    error
	Waited time.Duration
	Value  string
	Hits   int64
}

func (cfg Config) newCache(mode cache.Mode) (*cache.Cache, *store.Slow) {
	st := store.NewSlow(cfg.Delay, map[string]string{cfg.Key: cfg.Value})
	return cache.New(st, mode), st
}

func Stampede(ctx context.Context, cfg Config, mode cache.Mode, key string) Row {
	c, st := cfg.newCache(mode)
	errs := make([]error, cfg.Callers)
	var wg sync.WaitGroup
	start := time.Now()
	for i := range cfg.Callers {
		wg.Go(func() { _, errs[i] = c.Get(ctx, key) })
	}
	wg.Wait()
	row := Row{Mode: mode, Key: key, Callers: cfg.Callers, Hits: st.Hits(), Took: time.Since(start)}
	for _, err := range errs {
		if err != nil {
			row.Errors++
		}
		if row.FirstErr == nil {
			row.FirstErr = err
		}
	}
	return row
}

func Forget(ctx context.Context, cfg Config, forget bool) (int64, error) {
	c, st := cfg.newCache(cache.Deduped)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	wg.Go(func() { _, errs[0] = c.Get(ctx, cfg.Key) })
	time.Sleep(cfg.Delay / 4)
	if forget {
		c.Forget(cfg.Key)
	}
	wg.Go(func() { _, errs[1] = c.Get(ctx, cfg.Key) })
	wg.Wait()
	return st.Hits(), errors.Join(errs...)
}

func Timeout(ctx context.Context, cfg Config, timeout time.Duration) (Wait, error) {
	c, st := cfg.newCache(cache.Deduped)
	wctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	_, waitErr := c.GetChan(wctx, cfg.Key)
	w := Wait{Err: waitErr, Waited: time.Since(start)}
	v, err := c.Get(ctx, cfg.Key)
	w.Value, w.Hits = v, st.Hits()
	return w, err
}
