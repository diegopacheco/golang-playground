package workload

import (
	"slices"
	"testing"
)

func TestKeys(t *testing.T) {
	base := Zipf{Ops: 50_000, Skew: 1.2, Keyspace: 10_000, Seed: 7}
	keys, err := base.Keys()
	if err != nil {
		t.Fatal(err)
	}

	t.Run("same seed gives the same sequence so every cache sees the identical workload", func(t *testing.T) {
		again, err := base.Keys()
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(keys, again) {
			t.Fatal("sequences differ")
		}
	})

	t.Run("a few hot keys dominate so a small cache can still get hits", func(t *testing.T) {
		hot := 0
		for _, key := range keys {
			if key < 10 {
				hot++
			}
			if key >= base.Keyspace {
				t.Fatalf("key %d outside keyspace %d", key, base.Keyspace)
			}
		}
		if share := float64(hot) / float64(len(keys)); share < 0.3 {
			t.Fatalf("top 10 keys got %.2f of accesses, want a skewed workload", share)
		}
	})
}

func TestKeysRejectsInvalidParameters(t *testing.T) {
	tests := []struct {
		name string
		zipf Zipf
	}{
		{"skew of one or less is not a valid zipf for math/rand and would panic", Zipf{Ops: 1, Skew: 1, Keyspace: 10}},
		{"keyspace below two leaves no room for distinct keys", Zipf{Ops: 1, Skew: 1.1, Keyspace: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.zipf.Keys(); err == nil {
				t.Fatal("want error")
			}
		})
	}
}
