package queue

import "sync"

type Chan struct {
	ch   chan int
	done chan struct{}
	once sync.Once
}

func NewChan(capacity int) *Chan {
	return &Chan{ch: make(chan int, capacity), done: make(chan struct{})}
}

func (q *Chan) Put(v int) error {
	select {
	case <-q.done:
		return ErrClosed
	default:
	}
	select {
	case q.ch <- v:
		return nil
	case <-q.done:
		return ErrClosed
	}
}

func (q *Chan) Take() (int, error) {
	select {
	case v := <-q.ch:
		return v, nil
	case <-q.done:
		select {
		case v := <-q.ch:
			return v, nil
		default:
			return 0, ErrClosed
		}
	}
}

func (q *Chan) Close() {
	q.once.Do(func() { close(q.done) })
}
