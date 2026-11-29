package hitratio

import (
	"testing"

	"github.com/diegopacheco/golang-playground/pocs/ristretto-fun/internal/caches"
	"github.com/diegopacheco/golang-playground/pocs/ristretto-fun/internal/workload"
)

func zipfKeys(t *testing.T) []uint64 {
	t.Helper()
	keys, err := workload.Zipf{Ops: 100_000, Skew: 1.1, Keyspace: 50_000, Seed: 1}.Keys()
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func distinct(keys []uint64) int {
	seen := map[uint64]struct{}{}
	for _, key := range keys {
		seen[key] = struct{}{}
	}
	return len(seen)
}

func TestMeasureCountsOnlyCompulsoryMissesWhenEverythingFits(t *testing.T) {
	keys := zipfKeys(t)
	want := float64(len(keys)-distinct(keys)) / float64(len(keys))
	r, err := caches.NewRistretto(100_000)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	tests := []struct {
		name  string
		cache Cache
	}{
		{"imcache keeps every key below its entry limit so only first accesses miss", caches.NewImcache(100_000)},
		{"ristretto admits every key while cost is below MaxCost so only first accesses miss", r},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Measure(tt.cache, keys); got != want {
				t.Fatalf("hit ratio = %.4f, want %.4f", got, want)
			}
		})
	}
}

func TestLRUHitRatioNeverDropsWhenCapacityGrows(t *testing.T) {
	keys := zipfKeys(t)
	previous := -1.0
	for _, capacity := range []int{10, 100, 1000, 10_000} {
		got := Measure(caches.NewImcache(capacity), keys)
		if got < previous {
			t.Fatalf("capacity %d hit ratio %.4f < %.4f, LRU inclusion property broken so the entry limit is not applied as LRU", capacity, got, previous)
		}
		previous = got
	}
}

func TestSmallCacheMissesMoreThanCompulsory(t *testing.T) {
	keys := zipfKeys(t)
	ceiling := float64(len(keys)-distinct(keys)) / float64(len(keys))
	r, err := caches.NewRistretto(100)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	tests := []struct {
		name  string
		cache Cache
	}{
		{"imcache with 100 entries must evict so the capacity in the table is real", caches.NewImcache(100)},
		{"ristretto with MaxCost 100 must evict so the capacity in the table is real", r},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Measure(tt.cache, keys)
			if got >= ceiling-0.05 || got <= 0 {
				t.Fatalf("hit ratio = %.4f, want clearly below the unbounded %.4f and above zero", got, ceiling)
			}
		})
	}
}

func TestMeasureOfEmptyWorkloadIsZero(t *testing.T) {
	if got := Measure(caches.NewImcache(10), nil); got != 0 {
		t.Fatalf("hit ratio = %v, want 0 instead of NaN", got)
	}
}
