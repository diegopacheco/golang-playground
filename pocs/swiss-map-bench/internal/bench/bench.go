package bench

import (
	"iter"
	"maps"
	"strconv"
	"sync"

	"github.com/diegopacheco/golang-playground/pocs/swiss-map-bench/internal/oamap"
	"github.com/diegopacheco/golang-playground/pocs/swiss-map-bench/internal/sortedmap"
)

type Store[K any] interface {
	Get(k K) (int, bool)
	Delete(k K)
	Len() int
	All() iter.Seq2[K, int]
}

type Impl[K any] struct {
	Name  string
	Build func(keys []K) Store[K]
}

type builtin[K comparable] map[K]int

func (m builtin[K]) Get(k K) (int, bool) {
	v, ok := m[k]
	return v, ok
}

func (m builtin[K]) Delete(k K) {
	delete(m, k)
}

func (m builtin[K]) Len() int {
	return len(m)
}

func (m builtin[K]) All() iter.Seq2[K, int] {
	return maps.All(m)
}

func Impls[K comparable](cmp func(a, b K) int) []Impl[K] {
	return []Impl[K]{
		{Name: "swiss", Build: func(keys []K) Store[K] {
			m := builtin[K]{}
			for i, k := range keys {
				m[k] = i
			}
			return m
		}},
		{Name: "oamap", Build: func(keys []K) Store[K] {
			m := oamap.New[K, int](0)
			for i, k := range keys {
				m.Put(k, i)
			}
			return m
		}},
		{Name: "sorted", Build: func(keys []K) Store[K] {
			vals := make([]int, len(keys))
			for i := range vals {
				vals[i] = i
			}
			return sortedmap.FromEntries(cmp, keys, vals)
		}},
	}
}

type Dataset[K any] struct {
	Hits   []K
	Misses []K
}

var (
	mu    sync.Mutex
	cache = map[string]any{}
)

func Load[K any](name string, n int, gen func(n int, seed uint64) []K) Dataset[K] {
	id := name + "/" + strconv.Itoa(n)
	mu.Lock()
	defer mu.Unlock()
	if d, ok := cache[id]; ok {
		return d.(Dataset[K])
	}
	all := gen(2*n, uint64(n)+1)
	d := Dataset[K]{Hits: all[:n:n], Misses: all[n:]}
	cache[id] = d
	return d
}
