package fanout

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"
)

type getter interface {
	Get(ctx context.Context, path string) (string, error)
}

type Status int

const (
	Skipped Status = iota
	OK
	Failed
	Canceled
)

func (s Status) String() string {
	switch s {
	case OK:
		return "ok"
	case Failed:
		return "failed"
	case Canceled:
		return "canceled"
	default:
		return "skipped"
	}
}

type Result struct {
	Path   string
	Status Status
	Body   string
	Took   time.Duration
}

type Report struct {
	Results     []Result
	MaxInFlight int64
}

func (r Report) Count(s Status) int {
	n := 0
	for _, res := range r.Results {
		if res.Status == s {
			n++
		}
	}
	return n
}

func Run(ctx context.Context, client getter, paths []string, limit int) (Report, error) {
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(limit)
	results := make([]Result, len(paths))
	var flight gauge
	for i, path := range paths {
		results[i].Path = path
		g.Go(func() error {
			if ctx.Err() != nil {
				return nil
			}
			flight.inc()
			defer flight.dec()
			start := time.Now()
			body, err := client.Get(ctx, path)
			results[i].Took = time.Since(start)
			results[i].Body = body
			results[i].Status = classify(ctx, err)
			return err
		})
	}
	report := Report{Results: results}
	err := g.Wait()
	report.MaxInFlight = flight.max.Load()
	if err != nil {
		return report, fmt.Errorf("fan-out: %w", err)
	}
	return report, nil
}

func classify(ctx context.Context, err error) Status {
	switch {
	case err == nil:
		return OK
	case ctx.Err() != nil:
		return Canceled
	default:
		return Failed
	}
}

type gauge struct {
	cur atomic.Int64
	max atomic.Int64
}

func (g *gauge) inc() {
	n := g.cur.Add(1)
	for {
		m := g.max.Load()
		if n <= m || g.max.CompareAndSwap(m, n) {
			return
		}
	}
}

func (g *gauge) dec() {
	g.cur.Add(-1)
}
