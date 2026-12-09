package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/context-advanced-fun/internal/audit"
	"github.com/diegopacheco/golang-playground/pocs/context-advanced-fun/internal/cause"
	"github.com/diegopacheco/golang-playground/pocs/context-advanced-fun/internal/cleanup"
	"github.com/diegopacheco/golang-playground/pocs/context-advanced-fun/internal/lazyconf"
)

type section struct {
	title string
	lines []string
}

type scenario struct {
	name string
	run  func(ctx context.Context) section
}

var scenarios = []scenario{
	{"cancel-cause", cancelCause},
	{"timeout-cause", timeoutCause},
	{"after-func", afterFunc},
	{"without-cancel", withoutCancel},
	{"once-values", onceValues},
}

func main() {
	only := flag.String("only", "", "run one scenario: cancel-cause, timeout-cause, after-func, without-cancel, once-values")
	flag.Parse()

	if err := run(context.Background(), os.Stdout, *only); err != nil {
		fmt.Fprintf(os.Stderr, "context-advanced-fun: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out io.Writer, only string) error {
	ran := 0
	for _, s := range scenarios {
		if only != "" && only != s.name {
			continue
		}
		report(out, s.run(ctx))
		ran++
	}
	if ran == 0 {
		return fmt.Errorf("unknown scenario %q", only)
	}
	return nil
}

func report(out io.Writer, s section) {
	fmt.Fprintf(out, "== %s\n", s.title)
	for _, l := range s.lines {
		fmt.Fprintf(out, "   %s\n", l)
	}
	fmt.Fprintln(out)
}

func cancelCause(ctx context.Context) section {
	var observed string
	sibling := func(ctx context.Context) error {
		<-ctx.Done()
		observed = fmt.Sprintf("sibling saw ctx.Err() = %v, context.Cause = %v", ctx.Err(), context.Cause(ctx))
		return ctx.Err()
	}
	failing := func(ctx context.Context) error {
		time.Sleep(20 * time.Millisecond)
		return cause.ErrReplicaDown
	}
	err := cause.FirstFailure(ctx, sibling, failing)
	return section{"context.WithCancelCause + context.Cause", []string{
		"2 replica queries, replica 1 fails after 20ms",
		observed,
		fmt.Sprintf("FirstFailure returned: %v", err),
		fmt.Sprintf("errors.Is(err, ErrReplicaDown) = %v", errors.Is(err, cause.ErrReplicaDown)),
	}}
}

func timeoutCause(ctx context.Context) section {
	call := func(takes time.Duration) cause.Task {
		return func(ctx context.Context) error {
			select {
			case <-time.After(takes):
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	slow := cause.WithBudget(ctx, 50*time.Millisecond, call(200*time.Millisecond))
	fast := cause.WithBudget(ctx, 50*time.Millisecond, call(5*time.Millisecond))
	return section{"context.WithTimeoutCause", []string{
		"budget 50ms, slow call takes 200ms, fast call takes 5ms",
		fmt.Sprintf("slow call error: %v", slow),
		fmt.Sprintf("errors.Is(err, DeadlineExceeded) = %v, errors.Is(err, ErrUpstreamSlow) = %v",
			errors.Is(slow, context.DeadlineExceeded), errors.Is(slow, cause.ErrUpstreamSlow)),
		fmt.Sprintf("fast call error: %v", fast),
	}}
}

func afterFunc(ctx context.Context) section {
	var pool cleanup.Pool
	abandonedCtx, cancelAbandoned := context.WithCancel(ctx)
	finishedCtx, cancelFinished := context.WithCancel(ctx)
	abandoned := pool.Acquire(abandonedCtx)
	finished := pool.Acquire(finishedCtx)
	lines := []string{fmt.Sprintf("acquired 2 connections, in use = %d", pool.InUse())}
	cancelAbandoned()
	waitFor(func() bool { return pool.InUse() == 1 })
	lines = append(lines, fmt.Sprintf("request A cancelled, AfterFunc released its conn, in use = %d", pool.InUse()))
	lines = append(lines, fmt.Sprintf("request A Close() released again = %v", abandoned.Close()))
	lines = append(lines, fmt.Sprintf("request B finished, Close() stopped the AfterFunc and released = %v", finished.Close()))
	cancelFinished()
	time.Sleep(10 * time.Millisecond)
	lines = append(lines, fmt.Sprintf("request B cancelled later, in use = %d (no double release)", pool.InUse()))
	return section{"context.AfterFunc and its stop func", lines}
}

func withoutCancel(ctx context.Context) section {
	log := audit.NewLog(30 * time.Millisecond)
	reqCtx, cancel := context.WithCancel(audit.WithRequestID(ctx, "req-42"))
	time.AfterFunc(10*time.Millisecond, cancel)
	err := audit.Handle(reqCtx, log, "refund", time.Second, func(ctx context.Context) error {
		select {
		case <-time.After(time.Second):
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	lines := []string{
		"request req-42 is cancelled after 10ms, the audit write takes 30ms",
		fmt.Sprintf("request error: %v", err),
	}
	for _, e := range log.Entries() {
		lines = append(lines, fmt.Sprintf("audit entry written: request=%s action=%s outcome=%q", e.RequestID, e.Action, e.Outcome))
	}
	return section{"context.WithoutCancel", lines}
}

func onceValues(context.Context) section {
	var reads atomic.Int32
	lazy := lazyconf.New(func() ([]byte, error) {
		reads.Add(1)
		time.Sleep(20 * time.Millisecond)
		return []byte(`{"region":"sa-east-1","workers":8}`), nil
	})
	before := reads.Load()
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { _, _ = lazy.Config() })
	}
	wg.Wait()
	cfg, err := lazy.Config()
	broken := lazyconf.New(func() ([]byte, error) { return nil, errors.New("disk offline") })
	_, err1 := broken.Config()
	_, err2 := broken.Config()
	return section{"sync.OnceValue + sync.OnceValues", []string{
		fmt.Sprintf("reads after New = %d (nothing loaded yet)", before),
		fmt.Sprintf("11 calls from 10 goroutines, reads = %d", reads.Load()),
		fmt.Sprintf("config = %+v, err = %v", cfg, err),
		fmt.Sprintf("summary (OnceValue) = %s", lazy.Summary()),
		fmt.Sprintf("failing source, call 1: %v", err1),
		fmt.Sprintf("failing source, call 2: %v (same cached error)", err2),
	}}
}

func waitFor(cond func() bool) {
	for range 100 {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
}
