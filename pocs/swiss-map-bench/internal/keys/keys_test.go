package keys

import (
	"slices"
	"testing"
)

func TestSameSeedGivesSameKeysSoRunsAreReproducible(t *testing.T) {
	if !slices.Equal(Strings(100, 7), Strings(100, 7)) {
		t.Fatal("Strings with same seed differ")
	}
	if slices.Equal(Int64s(100, 7), Int64s(100, 8)) {
		t.Fatal("Int64s with different seeds are equal")
	}
}

func TestComparePairOrdersByTenantThenIDSoSortedSliceIsTotal(t *testing.T) {
	tests := []struct {
		a, b Pair
		want int
	}{
		{Pair{1, 9}, Pair{2, 0}, -1},
		{Pair{2, 0}, Pair{1, 9}, 1},
		{Pair{1, 3}, Pair{1, 4}, -1},
		{Pair{1, 4}, Pair{1, 4}, 0},
	}
	for _, tt := range tests {
		if got := ComparePair(tt.a, tt.b); got != tt.want {
			t.Fatalf("ComparePair(%v,%v)=%d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestPairsAreUniqueSoMapSizeEqualsRequestedSize(t *testing.T) {
	ps := Pairs(5000, 1)
	seen := make(map[Pair]bool, len(ps))
	for _, p := range ps {
		if seen[p] {
			t.Fatalf("duplicate pair %v", p)
		}
		seen[p] = true
	}
}
