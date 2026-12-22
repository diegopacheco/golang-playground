package store

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"
)

var ErrNotFound = errors.New("key not found")

type Slow struct {
	delay time.Duration
	data  map[string]string
	hits  atomic.Int64
}

func NewSlow(delay time.Duration, data map[string]string) *Slow {
	return &Slow{delay: delay, data: data}
}

func (s *Slow) Get(ctx context.Context, key string) (string, error) {
	s.hits.Add(1)
	select {
	case <-ctx.Done():
		return "", fmt.Errorf("store get %s: %w", key, ctx.Err())
	case <-time.After(s.delay):
	}
	v, ok := s.data[key]
	if !ok {
		return "", fmt.Errorf("store get %s: %w", key, ErrNotFound)
	}
	return v, nil
}

func (s *Slow) Hits() int64 {
	return s.hits.Load()
}
