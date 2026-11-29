package caches

import (
	"fmt"

	"github.com/dgraph-io/ristretto/v2"
	"github.com/erni27/imcache"
)

type Ristretto struct {
	cache *ristretto.Cache[uint64, struct{}]
}

func NewRistretto(capacity int) (*Ristretto, error) {
	cache, err := ristretto.NewCache(&ristretto.Config[uint64, struct{}]{
		NumCounters:        int64(capacity) * 10,
		MaxCost:            int64(capacity),
		BufferItems:        64,
		IgnoreInternalCost: true,
	})
	if err != nil {
		return nil, fmt.Errorf("ristretto with capacity %d: %w", capacity, err)
	}
	return &Ristretto{cache: cache}, nil
}

func (r *Ristretto) Get(key uint64) bool {
	_, ok := r.cache.Get(key)
	return ok
}

func (r *Ristretto) Set(key uint64) {
	r.cache.Set(key, struct{}{}, 1)
	r.cache.Wait()
}

func (r *Ristretto) Close() {
	r.cache.Close()
}

type Imcache struct {
	cache *imcache.Cache[uint64, struct{}]
}

func NewImcache(capacity int) *Imcache {
	return &Imcache{cache: imcache.New(imcache.WithMaxEntriesOption[uint64, struct{}](capacity))}
}

func (c *Imcache) Get(key uint64) bool {
	_, ok := c.cache.Get(key)
	return ok
}

func (c *Imcache) Set(key uint64) {
	c.cache.Set(key, struct{}{}, imcache.WithNoExpiration())
}
