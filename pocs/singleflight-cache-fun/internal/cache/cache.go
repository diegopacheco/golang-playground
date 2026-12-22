package cache

import (
	"context"
	"fmt"
	"sync"

	"golang.org/x/sync/singleflight"
)

type source interface {
	Get(ctx context.Context, key string) (string, error)
}

type Mode int

const (
	Direct Mode = iota
	Deduped
)

func (m Mode) String() string {
	if m == Deduped {
		return "singleflight"
	}
	return "direct"
}

type Cache struct {
	store source
	mode  Mode
	group singleflight.Group
	mu    sync.RWMutex
	data  map[string]string
}

func New(s source, mode Mode) *Cache {
	return &Cache{store: s, mode: mode, data: map[string]string{}}
}

func (c *Cache) Get(ctx context.Context, key string) (string, error) {
	if v, ok := c.lookup(key); ok {
		return v, nil
	}
	if c.mode == Direct {
		return c.load(ctx, key)
	}
	v, err, _ := c.group.Do(key, c.flight(ctx, key))
	if err != nil {
		return "", err
	}
	return v.(string), nil
}

func (c *Cache) GetChan(ctx context.Context, key string) (string, error) {
	if v, ok := c.lookup(key); ok {
		return v, nil
	}
	select {
	case res := <-c.group.DoChan(key, c.flight(ctx, key)):
		if res.Err != nil {
			return "", res.Err
		}
		return res.Val.(string), nil
	case <-ctx.Done():
		return "", fmt.Errorf("wait %s: %w", key, ctx.Err())
	}
}

func (c *Cache) Forget(key string) {
	c.group.Forget(key)
}

func (c *Cache) flight(ctx context.Context, key string) func() (any, error) {
	return func() (any, error) {
		if v, ok := c.lookup(key); ok {
			return v, nil
		}
		return c.load(context.WithoutCancel(ctx), key)
	}
}

func (c *Cache) lookup(key string) (string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	v, ok := c.data[key]
	return v, ok
}

func (c *Cache) load(ctx context.Context, key string) (string, error) {
	v, err := c.store.Get(ctx, key)
	if err != nil {
		return "", fmt.Errorf("load %s: %w", key, err)
	}
	c.mu.Lock()
	c.data[key] = v
	c.mu.Unlock()
	return v, nil
}
