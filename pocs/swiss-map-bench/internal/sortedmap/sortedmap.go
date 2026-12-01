package sortedmap

import (
	"iter"
	"slices"
)

type entry[K, V any] struct {
	key K
	val V
}

type Map[K, V any] struct {
	cmp     func(a, b K) int
	entries []entry[K, V]
}

func New[K, V any](cmp func(a, b K) int) *Map[K, V] {
	return &Map[K, V]{cmp: cmp}
}

func FromEntries[K, V any](cmp func(a, b K) int, keys []K, vals []V) *Map[K, V] {
	entries := make([]entry[K, V], len(keys))
	for i, k := range keys {
		entries[i] = entry[K, V]{key: k, val: vals[i]}
	}
	slices.SortStableFunc(entries, func(a, b entry[K, V]) int { return cmp(a.key, b.key) })
	out := entries[:0]
	for _, e := range entries {
		if n := len(out); n > 0 && cmp(out[n-1].key, e.key) == 0 {
			out[n-1] = e
			continue
		}
		out = append(out, e)
	}
	return &Map[K, V]{cmp: cmp, entries: slices.Clip(out)}
}

func (m *Map[K, V]) Len() int {
	return len(m.entries)
}

func (m *Map[K, V]) find(k K) (int, bool) {
	return slices.BinarySearchFunc(m.entries, k, func(e entry[K, V], t K) int { return m.cmp(e.key, t) })
}

func (m *Map[K, V]) Get(k K) (V, bool) {
	i, ok := m.find(k)
	if !ok {
		var zero V
		return zero, false
	}
	return m.entries[i].val, true
}

func (m *Map[K, V]) Put(k K, v V) {
	i, ok := m.find(k)
	if ok {
		m.entries[i].val = v
		return
	}
	m.entries = slices.Insert(m.entries, i, entry[K, V]{key: k, val: v})
}

func (m *Map[K, V]) Delete(k K) {
	if i, ok := m.find(k); ok {
		m.entries = slices.Delete(m.entries, i, i+1)
	}
}

func (m *Map[K, V]) All() iter.Seq2[K, V] {
	return func(yield func(K, V) bool) {
		for _, e := range m.entries {
			if !yield(e.key, e.val) {
				return
			}
		}
	}
}
