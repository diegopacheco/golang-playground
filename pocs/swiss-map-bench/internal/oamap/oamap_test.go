package oamap

import (
	"math/rand/v2"
	"testing"
)

func checkSame(t *testing.T, m *Map[int, int], want map[int]int) {
	t.Helper()
	if m.Len() != len(want) {
		t.Fatalf("Len=%d, want %d", m.Len(), len(want))
	}
	for k, v := range want {
		if got, ok := m.Get(k); !ok || got != v {
			t.Fatalf("Get(%d)=%d,%v, want %d,true", k, got, ok, v)
		}
	}
	seen := map[int]bool{}
	for k, v := range m.All() {
		if seen[k] {
			t.Fatalf("All yielded %d twice", k)
		}
		seen[k] = true
		if want[k] != v {
			t.Fatalf("All yielded %d=%d, want %d", k, v, want[k])
		}
	}
	if len(seen) != len(want) {
		t.Fatalf("All yielded %d keys, want %d", len(seen), len(want))
	}
}

func TestMatchesBuiltinMapSoBenchmarksMeasureACorrectMap(t *testing.T) {
	tests := []struct {
		name     string
		keySpace int
		ops      int
	}{
		{"tiny key space forces long probe chains and wraparound", 12, 5000},
		{"medium key space mixes growth with deletes", 500, 50000},
		{"wide key space keeps growing the table", 1 << 30, 20000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := rand.New(rand.NewPCG(1, 2))
			m := New[int, int](0)
			want := map[int]int{}
			for i := range tt.ops {
				k := r.IntN(tt.keySpace)
				switch r.IntN(3) {
				case 0, 1:
					m.Put(k, i)
					want[k] = i
				case 2:
					m.Delete(k)
					delete(want, k)
				}
				wv, wok := want[k]
				if got, ok := m.Get(k); ok != wok || got != wv {
					t.Fatalf("op %d: Get(%d)=%d,%v, builtin has %d,%v", i, k, got, ok, wv, wok)
				}
			}
			checkSame(t, m, want)
		})
	}
}

func TestDeleteInDenseTableKeepsDisplacedKeysReachableSoBackwardShiftIsSafe(t *testing.T) {
	m := New[int, int](0)
	want := map[int]int{}
	for k := range 6 {
		m.Put(k*8, k)
		want[k*8] = k
	}
	if len(m.slots) != 8 {
		t.Fatalf("table has %d slots, want 8 so probe chains collide", len(m.slots))
	}
	for _, k := range []int{0, 16, 40, 8, 24, 32} {
		m.Delete(k)
		delete(want, k)
		checkSame(t, m, want)
	}
}

func TestDeleteMissingKeyIsNoopSoLenStaysTrue(t *testing.T) {
	m := New[string, int](4)
	m.Put("a", 1)
	m.Delete("missing")
	if m.Len() != 1 {
		t.Fatalf("Len=%d after deleting missing key, want 1", m.Len())
	}
	if v, ok := m.Get("a"); !ok || v != 1 {
		t.Fatalf("Get(a)=%d,%v, want 1,true", v, ok)
	}
}

func TestPresizedMapDoesNotGrowSoCapacityHintIsHonored(t *testing.T) {
	m := New[int, int](1000)
	before := len(m.slots)
	for k := range 1000 {
		m.Put(k, k)
	}
	if len(m.slots) != before {
		t.Fatalf("slots grew from %d to %d for 1000 keys with hint 1000", before, len(m.slots))
	}
}

func TestStructKeysCompareByValueSoCompositeKeysWork(t *testing.T) {
	type key struct {
		tenant uint32
		id     int64
	}
	m := New[key, string](0)
	m.Put(key{1, 7}, "x")
	m.Put(key{2, 7}, "y")
	if v, ok := m.Get(key{1, 7}); !ok || v != "x" {
		t.Fatalf("Get({1,7})=%q,%v, want x,true", v, ok)
	}
	if _, ok := m.Get(key{1, 8}); ok {
		t.Fatal("Get({1,8}) found a key that was never put")
	}
}
