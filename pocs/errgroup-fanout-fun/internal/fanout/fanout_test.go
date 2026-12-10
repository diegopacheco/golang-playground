package fanout

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

var errBoom = errors.New("boom")

type fakeStore struct {
	delays map[string]time.Duration
	fail   string
	cur    atomic.Int64
	max    atomic.Int64
	calls  atomic.Int64
}

func (f *fakeStore) Get(ctx context.Context, path string) (string, error) {
	f.calls.Add(1)
	n := f.cur.Add(1)
	defer f.cur.Add(-1)
	for m := f.max.Load(); n > m && !f.max.CompareAndSwap(m, n); m = f.max.Load() {
	}
	select {
	case <-ctx.Done():
		return "", context.Cause(ctx)
	case <-time.After(f.delays[path]):
	}
	if path == f.fail {
		return "", errBoom
	}
	return "body-" + path, nil
}

func TestFirstErrorCancelsTheRest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeStore{
			delays: map[string]time.Duration{"a": time.Hour, "b": time.Hour, "boom": 10 * time.Millisecond, "c": time.Hour, "d": time.Hour, "e": time.Hour},
			fail:   "boom",
		}
		start := time.Now()
		rep, err := Run(t.Context(), f, []string{"a", "b", "boom", "c", "d", "e"}, 4)
		if !errors.Is(err, errBoom) {
			t.Fatalf("err = %v, want the first error from the failing request", err)
		}
		if took := time.Since(start); took != 10*time.Millisecond {
			t.Fatalf("Run took %s, the slow requests must be canceled at the first error, not run for an hour", took)
		}
		want := []Status{Canceled, Canceled, Failed, Canceled, Skipped, Skipped}
		for i, res := range rep.Results {
			if res.Status != want[i] {
				t.Errorf("%s: status %s, want %s", res.Path, res.Status, want[i])
			}
		}
		if f.calls.Load() != 4 {
			t.Fatalf("store got %d calls, requests queued behind the limit must never be sent after the error", f.calls.Load())
		}
	})
}

func TestLimitIsNeverExceeded(t *testing.T) {
	for _, limit := range []int{1, 3, 8} {
		t.Run(fmt.Sprintf("limit %d", limit), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := &fakeStore{delays: map[string]time.Duration{}}
				paths := make([]string, 20)
				for i := range paths {
					paths[i] = fmt.Sprintf("p%d", i)
					f.delays[paths[i]] = 100 * time.Millisecond
				}
				start := time.Now()
				rep, err := Run(t.Context(), f, paths, limit)
				if err != nil {
					t.Fatal(err)
				}
				if f.max.Load() != int64(limit) || rep.MaxInFlight != int64(limit) {
					t.Fatalf("store saw %d in flight, report says %d, want exactly %d", f.max.Load(), rep.MaxInFlight, limit)
				}
				waves := (len(paths) + limit - 1) / limit
				if took := time.Since(start); took != time.Duration(waves)*100*time.Millisecond {
					t.Fatalf("took %s, want %d waves of 100ms because only %d run at once", took, waves, limit)
				}
			})
		})
	}
}

func TestResultsKeepInputOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		paths := []string{"first", "second", "third", "fourth", "fifth"}
		f := &fakeStore{delays: map[string]time.Duration{}}
		for i, p := range paths {
			f.delays[p] = time.Duration(len(paths)-i) * 10 * time.Millisecond
		}
		rep, err := Run(t.Context(), f, paths, len(paths))
		if err != nil {
			t.Fatal(err)
		}
		for i, res := range rep.Results {
			if res.Path != paths[i] || res.Body != "body-"+paths[i] || res.Status != OK {
				t.Fatalf("result %d = %+v, the last request finished first but results must follow input order", i, res)
			}
		}
		if rep.Count(OK) != len(paths) {
			t.Fatalf("Count(OK) = %d", rep.Count(OK))
		}
	})
}
