package pipeline

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"maps"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/pipeline-patterns-fun/internal/words"
)

const text = "Every stage takes a context. Every stage closes what it owns, and every stage stops when the context is done. Fan out the work, fan in the results, count the words."

func TestPipelineMatchesSequentialForAnyWorkerCount(t *testing.T) {
	big := strings.Repeat(text+" ", 200)
	want := Sequential(words.Split(big))
	generators := map[string]func(context.Context) <-chan string{
		"channel generator": func(ctx context.Context) <-chan string {
			return Generate(ctx, slices.Collect(words.Split(big)))
		},
		"iter.Seq generator": func(ctx context.Context) <-chan string {
			return FromSeq(ctx, words.Split(big))
		},
	}
	for name, gen := range generators {
		for _, workers := range []int{1, 3, 16} {
			t.Run(fmt.Sprintf("%s with %d workers", name, workers), func(t *testing.T) {
				got, err := Run(t.Context(), gen(t.Context()), workers)
				if err != nil {
					t.Fatal(err)
				}
				if got.Words != want.Words || got.Total != want.Total {
					t.Fatalf("words=%d total=%d, want %d and %d: fan-out lost or duplicated work", got.Words, got.Total, want.Words, want.Total)
				}
				if !maps.Equal(got.Counts, want.Counts) {
					t.Fatalf("per word counts differ from the sequential run")
				}
			})
		}
	}
}

func TestMergeDeliversEveryValueWithoutAssumingOrder(t *testing.T) {
	ctx := t.Context()
	ins := []<-chan string{
		FromSeq(ctx, slices.Values([]string{"a", "b"})),
		FromSeq(ctx, slices.Values([]string{"c"})),
		FromSeq(ctx, slices.Values([]string{"d", "e", "f"})),
	}
	squared := make([]<-chan Scored, len(ins))
	for i, in := range ins {
		squared[i] = Square(ctx, in)
	}
	var got []string
	for s := range Merge(ctx, squared...) {
		got = append(got, s.Word)
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"a", "b", "c", "d", "e", "f"}) {
		t.Fatalf("merge returned %q, want every input value exactly once", got)
	}
}

func TestCancelMidStreamLeavesNoGoroutinesRunning(t *testing.T) {
	before := runtime.NumGoroutine()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sum, err := Run(ctx, FromSeq(ctx, endless(cancel, 1000)), 8)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if sum.Words == 0 || sum.Words > 1000 {
		t.Fatalf("processed %d words, want a partial result up to the cancel point", sum.Words)
	}
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > before {
		if time.Now().After(deadline) {
			t.Fatalf("goroutines before=%d after=%d: a stage ignored ctx.Done and leaked", before, runtime.NumGoroutine())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSquareStopsOnCancelEvenIfUpstreamNeverCloses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		in := make(chan string)
		out := Square(ctx, in)
		cancel()
		synctest.Wait()
		select {
		case _, ok := <-out:
			if ok {
				t.Fatal("Square emitted a value after cancel")
			}
		default:
			t.Fatal("Square is still blocked on its input after cancel")
		}
	})
}

func TestTopRanksByCountThenWord(t *testing.T) {
	sum := Sequential(words.Split("b a c b a b"))
	got := sum.Top(2)
	want := []WordCount{{Word: "b", Count: 3, Score: 12}, {Word: "a", Count: 2, Score: 2}}
	if !slices.Equal(got, want) {
		t.Fatalf("Top(2) = %+v, want %+v", got, want)
	}
}

func endless(cancel context.CancelFunc, cancelAt int) iter.Seq[string] {
	return func(yield func(string) bool) {
		for i := 0; ; i++ {
			if i == cancelAt {
				cancel()
			}
			if !yield("word") {
				return
			}
		}
	}
}
