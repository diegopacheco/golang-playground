package scenario

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/singleflight-cache-fun/internal/cache"
	"github.com/diegopacheco/golang-playground/pocs/singleflight-cache-fun/internal/store"
)

var cfg = Config{Callers: 1000, Delay: 100 * time.Millisecond, Key: "user:42", Value: "ana"}

func TestStampedeRows(t *testing.T) {
	tests := []struct {
		name   string
		mode   cache.Mode
		key    string
		hits   int64
		errors int
	}{
		{"direct mode hits the store once per caller", cache.Direct, cfg.Key, 1000, 0},
		{"singleflight hits the store once", cache.Deduped, cfg.Key, 1, 0},
		{"a missing key fails every caller with one store hit", cache.Deduped, "missing", 1, 1000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				row := Stampede(t.Context(), cfg, tt.mode, tt.key)
				if row.Hits != tt.hits || row.Errors != tt.errors || row.Took != cfg.Delay {
					t.Fatalf("row = %+v, want %d hits and %d errors after one store delay", row, tt.hits, tt.errors)
				}
				if tt.errors > 0 && !errors.Is(row.FirstErr, store.ErrNotFound) {
					t.Fatalf("FirstErr = %v, want ErrNotFound", row.FirstErr)
				}
			})
		})
	}
}

func TestForgetStartsASecondFlight(t *testing.T) {
	tests := []struct {
		name   string
		forget bool
		hits   int64
	}{
		{"a caller that arrives during the flight joins it", false, 1},
		{"after Forget the next caller starts its own load", true, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				hits, err := Forget(t.Context(), cfg, tt.forget)
				if err != nil || hits != tt.hits {
					t.Fatalf("hits = %d, err = %v, want %d", hits, err, tt.hits)
				}
			})
		})
	}
}

func TestTimeoutCallerGivesUpButTheFlightFinishes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, err := Timeout(t.Context(), cfg, 30*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		if !errors.Is(w.Err, context.DeadlineExceeded) || w.Waited != 30*time.Millisecond {
			t.Fatalf("wait = %+v, the DoChan caller must stop at its 30ms deadline", w)
		}
		if w.Value != cfg.Value || w.Hits != 1 {
			t.Fatalf("wait = %+v, the later Get must get the value from the same single load", w)
		}
	})
}
