package load

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

var ErrLost = errors.New("items lost")

type blockingQueue interface {
	Put(v int) error
	Take() (int, error)
	Close()
}

type Result struct {
	Items int
	Taken int64
	Sum   int64
	Took  time.Duration
}

func (r Result) PerSecond() float64 {
	return float64(r.Taken) / r.Took.Seconds()
}

func Run(q blockingQueue, producers, consumers, items int) (Result, error) {
	var pwg, cwg sync.WaitGroup
	var taken, sum atomic.Int64
	errs := make([]error, producers)
	start := time.Now()
	for p := range producers {
		pwg.Go(func() {
			for v := p; v < items; v += producers {
				if err := q.Put(v); err != nil {
					errs[p] = fmt.Errorf("producer %d: %w", p, err)
					return
				}
			}
		})
	}
	for range consumers {
		cwg.Go(func() {
			var n, s int64
			for {
				v, err := q.Take()
				if err != nil {
					break
				}
				n++
				s += int64(v)
			}
			taken.Add(n)
			sum.Add(s)
		})
	}
	pwg.Wait()
	q.Close()
	cwg.Wait()
	res := Result{Items: items, Taken: taken.Load(), Sum: sum.Load(), Took: time.Since(start)}
	if err := errors.Join(errs...); err != nil {
		return res, err
	}
	if want := int64(items) * int64(items-1) / 2; res.Taken != int64(items) || res.Sum != want {
		return res, fmt.Errorf("%w: took %d of %d items, sum %d want %d", ErrLost, res.Taken, items, res.Sum, want)
	}
	return res, nil
}
