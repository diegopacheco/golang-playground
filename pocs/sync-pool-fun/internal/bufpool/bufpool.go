package bufpool

import (
	"bytes"
	"sync"
	"sync/atomic"
)

type Pool struct {
	pool    sync.Pool
	maxCap  int
	dropped atomic.Int64
}

func New(maxCap int) *Pool {
	p := &Pool{maxCap: maxCap}
	p.pool.New = func() any { return new(bytes.Buffer) }
	return p
}

func (p *Pool) Get() *bytes.Buffer {
	return p.pool.Get().(*bytes.Buffer)
}

func (p *Pool) Put(b *bytes.Buffer) bool {
	if b.Cap() > p.maxCap {
		p.dropped.Add(1)
		return false
	}
	b.Reset()
	p.pool.Put(b)
	return true
}

func (p *Pool) Dropped() int64 {
	return p.dropped.Load()
}
