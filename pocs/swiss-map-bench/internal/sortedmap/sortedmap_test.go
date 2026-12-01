package sortedmap

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestMatchesBuiltinMapSoBenchmarksMeasureACorrectMap(t *testing.T) {
	tests := []struct {
		name     string
		keySpace int
		ops      int
	}{
		{"small key space hits update and delete paths often", 20, 3000},
		{"wide key space mostly inserts in the middle", 1 << 30, 3000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := rand.New(rand.NewPCG(3, 4))
			m := New[int, int](cmp.Compare[int])
			want := map[int]int{}
			for i := range tt.ops {
				k := r.IntN(tt.keySpace)
				if r.IntN(3) == 2 {
					m.Delete(k)
					delete(want, k)
				} else {
					m.Put(k, i)
					want[k] = i
				}
			}
			if m.Len() != len(want) {
				t.Fatalf("Len=%d, want %d", m.Len(), len(want))
			}
			for k, v := range want {
				if got, ok := m.Get(k); !ok || got != v {
					t.Fatalf("Get(%d)=%d,%v, want %d,true", k, got, ok, v)
				}
			}
		})
	}
}

func TestAllYieldsAscendingKeysSoBinarySearchInvariantHolds(t *testing.T) {
	m := New[string, int](cmp.Compare[string])
	for i, k := range []string{"m", "c", "x", "a", "q"} {
		m.Put(k, i)
	}
	m.Delete("x")
	var got []string
	for k := range m.All() {
		got = append(got, k)
	}
	if want := []string{"a", "c", "m", "q"}; !slices.Equal(got, want) {
		t.Fatalf("All keys=%v, want %v", got, want)
	}
}

func TestFromEntriesKeepsLastDuplicateSoBulkLoadMatchesPutSemantics(t *testing.T) {
	m := FromEntries(cmp.Compare[int], []int{5, 1, 5, 3, 1}, []string{"a", "b", "c", "d", "e"})
	tests := []struct {
		key  int
		want string
	}{
		{1, "e"},
		{3, "d"},
		{5, "c"},
	}
	if m.Len() != len(tests) {
		t.Fatalf("Len=%d, want %d", m.Len(), len(tests))
	}
	for _, tt := range tests {
		if got, ok := m.Get(tt.key); !ok || got != tt.want {
			t.Fatalf("Get(%d)=%q,%v, want %q,true", tt.key, got, ok, tt.want)
		}
	}
}

func TestGetMissOnEmptyMapReturnsZeroSoCallersCanTrustOk(t *testing.T) {
	m := New[int, int](cmp.Compare[int])
	if v, ok := m.Get(42); ok || v != 0 {
		t.Fatalf("Get on empty=%d,%v, want 0,false", v, ok)
	}
}
