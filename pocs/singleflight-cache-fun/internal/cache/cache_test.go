package cache

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/singleflight-cache-fun/internal/store"
)

const callers = 1000

func stampede(c *Cache, ctx context.Context, key string) ([]string, []error) {
	vals := make([]string, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Go(func() { vals[i], errs[i] = c.Get(ctx, key) })
	}
	wg.Wait()
	return vals, errs
}

func TestColdStampedeStoreHits(t *testing.T) {
	tests := []struct {
		name string
		mode Mode
		hits int64
	}{
		{"without singleflight every caller hits the store", Direct, callers},
		{"with singleflight one load serves every caller", Deduped, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				st := store.NewSlow(100*time.Millisecond, map[string]string{"user:42": "ana"})
				c := New(st, tt.mode)
				vals, errs := stampede(c, t.Context(), "user:42")
				for i := range callers {
					if errs[i] != nil || vals[i] != "ana" {
						t.Fatalf("caller %d got %q, %v", i, vals[i], errs[i])
					}
				}
				if st.Hits() != tt.hits {
					t.Fatalf("store hits = %d, want %d", st.Hits(), tt.hits)
				}
			})
		})
	}
}

func TestErrorIsSharedByAllWaitersAndNotCached(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := store.NewSlow(100*time.Millisecond, map[string]string{})
		c := New(st, Deduped)
		_, errs := stampede(c, t.Context(), "missing")
		for i, err := range errs {
			if !errors.Is(err, store.ErrNotFound) || err != errs[0] {
				t.Fatalf("caller %d got %v, every waiter must get the same error from the one load", i, err)
			}
		}
		if st.Hits() != 1 {
			t.Fatalf("store hits = %d, want 1 for %d callers", st.Hits(), callers)
		}
		if _, err := c.Get(t.Context(), "missing"); !errors.Is(err, store.ErrNotFound) || st.Hits() != 2 {
			t.Fatalf("got %v with %d hits, a failed load must not be cached so the next call retries", err, st.Hits())
		}
	})
}

func TestCacheStoresTheResult(t *testing.T) {
	for _, mode := range []Mode{Direct, Deduped} {
		t.Run(mode.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				st := store.NewSlow(100*time.Millisecond, map[string]string{"k": "v"})
				c := New(st, mode)
				if _, err := c.Get(t.Context(), "k"); err != nil {
					t.Fatal(err)
				}
				start := time.Now()
				for range 10 {
					if v, err := c.Get(t.Context(), "k"); err != nil || v != "v" {
						t.Fatalf("got %q, %v", v, err)
					}
				}
				if st.Hits() != 1 || time.Since(start) != 0 {
					t.Fatalf("hits = %d, took %s: later reads must come from the cache, not the store", st.Hits(), time.Since(start))
				}
			})
		})
	}
}

func TestLateCallerThatMissedTheCacheDoesNotReload(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := store.NewSlow(100*time.Millisecond, map[string]string{"k": "v"})
		c := New(st, Deduped)
		if _, err := c.Get(t.Context(), "k"); err != nil {
			t.Fatal(err)
		}
		v, err, _ := c.group.Do("k", c.flight(t.Context(), "k"))
		if err != nil || v != "v" || st.Hits() != 1 {
			t.Fatalf("got %v, %v, %d hits: a caller that read the cache just before the flight ended must not start a second load", v, err, st.Hits())
		}
	})
}

func TestFirstCallerCancelDoesNotFailTheOthers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := store.NewSlow(100*time.Millisecond, map[string]string{"k": "v"})
		c := New(st, Deduped)
		ctx, cancel := context.WithCancel(t.Context())
		var wg sync.WaitGroup
		wg.Go(func() { c.Get(ctx, "k") })
		time.Sleep(10 * time.Millisecond)
		cancel()
		v, err := c.Get(t.Context(), "k")
		wg.Wait()
		if err != nil || v != "v" || st.Hits() != 1 {
			t.Fatalf("got %q, %v, %d hits: the shared load must not use the first caller's cancel", v, err, st.Hits())
		}
	})
}

func TestGetChanStopsWaitingAtTheDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := store.NewSlow(100*time.Millisecond, map[string]string{"k": "v"})
		c := New(st, Deduped)
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
		defer cancel()
		start := time.Now()
		if _, err := c.GetChan(ctx, "k"); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != 30*time.Millisecond {
			t.Fatalf("got %v after %s, want DeadlineExceeded after 30ms", err, time.Since(start))
		}
		v, err := c.Get(t.Context(), "k")
		if err != nil || v != "v" || st.Hits() != 1 || time.Since(start) != 100*time.Millisecond {
			t.Fatalf("got %q, %v, %d hits after %s: Get must join the flight DoChan started", v, err, st.Hits(), time.Since(start))
		}
	})
}
