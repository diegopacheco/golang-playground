package queue

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

type queue interface {
	Put(v int) error
	Take() (int, error)
	Close()
}

var impls = []struct {
	name string
	make func(capacity int) queue
}{
	{"sync.Cond", func(c int) queue { return NewCond(c) }},
	{"channel", func(c int) queue { return NewChan(c) }},
}

func each(t *testing.T, f func(t *testing.T, newQueue func(int) queue)) {
	for _, impl := range impls {
		t.Run(impl.name, func(t *testing.T) { f(t, impl.make) })
	}
}

func TestFIFOOrderAcrossWrapAround(t *testing.T) {
	each(t, func(t *testing.T, newQueue func(int) queue) {
		q := newQueue(3)
		next := 0
		for v := range 10 {
			if err := q.Put(v); err != nil {
				t.Fatal(err)
			}
			if v%3 == 2 {
				for range 3 {
					got, err := q.Take()
					if err != nil || got != next {
						t.Fatalf("Take = %d, %v, want %d: items must leave in the order they came in", got, err, next)
					}
					next++
				}
			}
		}
	})
}

func TestPutBlocksWhenFullUntilATake(t *testing.T) {
	each(t, func(t *testing.T, newQueue func(int) queue) {
		synctest.Test(t, func(t *testing.T) {
			q := newQueue(2)
			q.Put(1)
			q.Put(2)
			var done atomic.Bool
			go func() {
				q.Put(3)
				done.Store(true)
			}()
			synctest.Wait()
			if done.Load() {
				t.Fatal("Put returned on a full queue, it must block so producers cannot outrun consumers")
			}
			if v, err := q.Take(); err != nil || v != 1 {
				t.Fatalf("Take = %d, %v", v, err)
			}
			synctest.Wait()
			if !done.Load() {
				t.Fatal("Put still blocked after a Take freed a slot")
			}
		})
	})
}

func TestTakeBlocksWhenEmptyUntilAPut(t *testing.T) {
	each(t, func(t *testing.T, newQueue func(int) queue) {
		synctest.Test(t, func(t *testing.T) {
			q := newQueue(2)
			var got atomic.Int64
			go func() {
				v, _ := q.Take()
				got.Store(int64(v))
			}()
			synctest.Wait()
			if got.Load() != 0 {
				t.Fatal("Take returned on an empty queue")
			}
			q.Put(7)
			synctest.Wait()
			if got.Load() != 7 {
				t.Fatalf("Take got %d after Put(7)", got.Load())
			}
		})
	})
}

func TestCondWaiterChecksAgainAfterAWakeupWithNoChange(t *testing.T) {
	tests := []struct {
		name  string
		fill  int
		wait  func(q *Cond) error
		wake  func(q *Cond)
		after func(q *Cond) error
	}{
		{"a taker woken on an empty queue waits again", 0,
			func(q *Cond) error { _, err := q.Take(); return err },
			func(q *Cond) { q.notEmpty.Broadcast() },
			func(q *Cond) error { return q.Put(5) }},
		{"a putter woken on a full queue waits again", 2,
			func(q *Cond) error { return q.Put(9) },
			func(q *Cond) { q.notFull.Broadcast() },
			func(q *Cond) error { _, err := q.Take(); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				q := NewCond(2)
				for i := range tt.fill {
					q.Put(i)
				}
				var returned atomic.Bool
				go func() {
					if err := tt.wait(q); err == nil {
						returned.Store(true)
					}
				}()
				synctest.Wait()
				tt.wake(q)
				synctest.Wait()
				if returned.Load() {
					t.Fatal("waiter returned after a wakeup that changed nothing, cond.Wait must sit in a for loop that checks the condition again")
				}
				if err := tt.after(q); err != nil {
					t.Fatal(err)
				}
				synctest.Wait()
				if !returned.Load() {
					t.Fatal("waiter still blocked after the queue really changed")
				}
			})
		})
	}
}

func TestCloseUnblocksEveryWaiterWithErrClosed(t *testing.T) {
	tests := []struct {
		name  string
		fill  int
		block func(q queue) error
	}{
		{"takers on an empty queue", 0, func(q queue) error { _, err := q.Take(); return err }},
		{"putters on a full queue", 1, func(q queue) error { return q.Put(9) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			each(t, func(t *testing.T, newQueue func(int) queue) {
				synctest.Test(t, func(t *testing.T) {
					q := newQueue(1)
					for range tt.fill {
						q.Put(1)
					}
					errs := make([]error, 5)
					var wg sync.WaitGroup
					for i := range errs {
						wg.Go(func() { errs[i] = tt.block(q) })
					}
					synctest.Wait()
					q.Close()
					wg.Wait()
					for i, err := range errs {
						if !errors.Is(err, ErrClosed) {
							t.Fatalf("waiter %d got %v, Close must wake every waiter with ErrClosed", i, err)
						}
					}
				})
			})
		})
	}
}

func TestClosedQueueRejectsPutButDrainsTake(t *testing.T) {
	each(t, func(t *testing.T, newQueue func(int) queue) {
		q := newQueue(4)
		q.Put(1)
		q.Put(2)
		q.Close()
		q.Close()
		if err := q.Put(3); !errors.Is(err, ErrClosed) {
			t.Fatalf("Put after Close = %v, want ErrClosed", err)
		}
		for _, want := range []int{1, 2} {
			if v, err := q.Take(); err != nil || v != want {
				t.Fatalf("Take = %d, %v, items put before Close must still be delivered", v, err)
			}
		}
		if _, err := q.Take(); !errors.Is(err, ErrClosed) {
			t.Fatalf("Take on a closed empty queue = %v, want ErrClosed", err)
		}
	})
}

func TestNoItemLostWithManyProducersAndConsumers(t *testing.T) {
	const producers, consumers, perProducer = 8, 8, 5000
	each(t, func(t *testing.T, newQueue func(int) queue) {
		q := newQueue(16)
		seen := make([]atomic.Int32, producers*perProducer)
		var pwg, cwg sync.WaitGroup
		for p := range producers {
			pwg.Go(func() {
				for i := range perProducer {
					if err := q.Put(p*perProducer + i); err != nil {
						t.Errorf("Put: %v", err)
						return
					}
				}
			})
		}
		for range consumers {
			cwg.Go(func() {
				for {
					v, err := q.Take()
					if err != nil {
						return
					}
					seen[v].Add(1)
				}
			})
		}
		pwg.Wait()
		q.Close()
		cwg.Wait()
		for v := range seen {
			if n := seen[v].Load(); n != 1 {
				t.Fatalf("item %d taken %d times, every item must be taken exactly once", v, n)
			}
		}
	})
}
