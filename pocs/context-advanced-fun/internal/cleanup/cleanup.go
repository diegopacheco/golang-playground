package cleanup

import (
	"context"
	"sync/atomic"
)

type Pool struct {
	inUse atomic.Int64
}

type Conn struct {
	pool *Pool
	stop func() bool
}

func (p *Pool) Acquire(ctx context.Context) *Conn {
	p.inUse.Add(1)
	c := &Conn{pool: p}
	c.stop = context.AfterFunc(ctx, p.release)
	return c
}

func (p *Pool) InUse() int64 {
	return p.inUse.Load()
}

func (p *Pool) release() {
	p.inUse.Add(-1)
}

func (c *Conn) Close() bool {
	if c.stop() {
		c.pool.release()
		return true
	}
	return false
}
