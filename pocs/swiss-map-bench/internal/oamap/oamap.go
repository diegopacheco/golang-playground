package oamap

import (
	"hash/maphash"
	"iter"
)

type slot[K comparable, V any] struct {
	key  K
	val  V
	used bool
}

type Map[K comparable, V any] struct {
	seed  maphash.Seed
	slots []slot[K, V]
	mask  uint64
	count int
}

func New[K comparable, V any](capacity int) *Map[K, V] {
	size := 8
	for size*3 < capacity*4 {
		size <<= 1
	}
	return &Map[K, V]{
		seed:  maphash.MakeSeed(),
		slots: make([]slot[K, V], size),
		mask:  uint64(size - 1),
	}
}

func (m *Map[K, V]) Len() int {
	return m.count
}

func (m *Map[K, V]) home(k K) uint64 {
	return maphash.Comparable(m.seed, k) & m.mask
}

func (m *Map[K, V]) Get(k K) (V, bool) {
	for i := m.home(k); ; i = (i + 1) & m.mask {
		s := &m.slots[i]
		if !s.used {
			var zero V
			return zero, false
		}
		if s.key == k {
			return s.val, true
		}
	}
}

func (m *Map[K, V]) Put(k K, v V) {
	if (m.count+1)*4 > len(m.slots)*3 {
		m.grow()
	}
	for i := m.home(k); ; i = (i + 1) & m.mask {
		s := &m.slots[i]
		if !s.used {
			*s = slot[K, V]{key: k, val: v, used: true}
			m.count++
			return
		}
		if s.key == k {
			s.val = v
			return
		}
	}
}

func (m *Map[K, V]) grow() {
	old := m.slots
	m.slots = make([]slot[K, V], len(old)*2)
	m.mask = uint64(len(m.slots) - 1)
	m.count = 0
	for _, s := range old {
		if s.used {
			m.Put(s.key, s.val)
		}
	}
}

func (m *Map[K, V]) Delete(k K) {
	i := m.home(k)
	for {
		s := &m.slots[i]
		if !s.used {
			return
		}
		if s.key == k {
			break
		}
		i = (i + 1) & m.mask
	}
	for j := (i + 1) & m.mask; m.slots[j].used; j = (j + 1) & m.mask {
		h := m.home(m.slots[j].key)
		if (j-h)&m.mask >= (j-i)&m.mask {
			m.slots[i] = m.slots[j]
			i = j
		}
	}
	m.slots[i] = slot[K, V]{}
	m.count--
}

func (m *Map[K, V]) All() iter.Seq2[K, V] {
	return func(yield func(K, V) bool) {
		for _, s := range m.slots {
			if s.used && !yield(s.key, s.val) {
				return
			}
		}
	}
}
