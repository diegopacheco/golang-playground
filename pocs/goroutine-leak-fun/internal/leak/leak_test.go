package leak

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.uber.org/goleak"

	"github.com/diegopacheco/golang-playground/pocs/goroutine-leak-fun/internal/gcount"
)

func backends(n int) []func() string {
	out := make([]func() string, n)
	for i := range out {
		out[i] = func() string { return "reply" }
	}
	return out
}

func TestLeakyVersionsReallyLeak(t *testing.T) {
	tests := []struct {
		name string
		run  func()
		want int
	}{
		{"first reply wins, the other senders block on an unbuffered channel", func() { FirstLeaky(backends(5)...) }, 4},
		{"a ticker loop with no stop path runs forever", func() { PollLeaky(time.Hour, func() {}) }, 1},
		{"a worker whose jobs channel is never closed waits forever", func() { StartLeakyWorker(func(string) {}).Submit("job") }, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gcount.Measure(tt.run).Leaked(); got != tt.want {
				t.Fatalf("leaked %d goroutines, want %d: the leak this POC shows is gone", got, tt.want)
			}
		})
	}
}

func TestFirstFixedReturnsAReplyAndLeavesNoSenderBlocked(t *testing.T) {
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	if got := FirstFixed(backends(5)...); got != "reply" {
		t.Fatalf("FirstFixed = %q, want reply", got)
	}
}

func TestPollFixedPollsOnEveryTickAndStopsOnCancel(t *testing.T) {
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		var polls atomic.Int32
		PollFixed(ctx, time.Second, func() { polls.Add(1) })
		time.Sleep(3500 * time.Millisecond)
		cancel()
		synctest.Wait()
		if got := polls.Load(); got != 3 {
			t.Fatalf("polls = %d after 3.5s at 1s interval, want 3", got)
		}
		time.Sleep(5 * time.Second)
		if got := polls.Load(); got != 3 {
			t.Fatalf("polls = %d after cancel, the poller must stop", got)
		}
	})
}

func TestWorkerStopHandlesEveryJobThenExits(t *testing.T) {
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	var handled []string
	w := StartWorker(func(j string) { handled = append(handled, j) })
	for _, j := range []string{"a", "b", "c"} {
		w.Submit(j)
	}
	w.Stop()
	if !slices.Equal(handled, []string{"a", "b", "c"}) {
		t.Fatalf("handled %q, Stop must wait until every submitted job is done", handled)
	}
}
