package weakcache

import (
	"runtime"
	"sync"
	"weak"
)

type Cache[K comparable, V any] struct {
	mu      sync.Mutex
	entries map[K]weak.Pointer[V]
}

type entry[K comparable, V any] struct {
	key K
	ptr weak.Pointer[V]
}

func New[K comparable, V any]() *Cache[K, V] {
	return &Cache[K, V]{entries: make(map[K]weak.Pointer[V])}
}

func (c *Cache[K, V]) Put(key K, value *V) {
	ptr := weak.Make(value)
	c.mu.Lock()
	c.entries[key] = ptr
	c.mu.Unlock()
	runtime.AddCleanup(value, c.evict, entry[K, V]{key: key, ptr: ptr})
}

func (c *Cache[K, V]) Get(key K) (*V, bool) {
	c.mu.Lock()
	ptr, ok := c.entries[key]
	c.mu.Unlock()
	if !ok {
		return nil, false
	}
	v := ptr.Value()
	return v, v != nil
}

func (c *Cache[K, V]) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

func (c *Cache[K, V]) evict(e entry[K, V]) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries[e.key] == e.ptr {
		delete(c.entries, e.key)
	}
}
