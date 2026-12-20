package pipeline

import (
	"cmp"
	"context"
	"iter"
	"slices"
	"sync"

	"github.com/diegopacheco/golang-playground/pocs/pipeline-patterns-fun/internal/words"
)

type Scored struct {
	Word  string
	Value int
}

type WordCount struct {
	Word  string
	Count int
	Score int
}

type Summary struct {
	Words  int
	Total  int
	Counts map[string]int
}

func Generate(ctx context.Context, list []string) <-chan string {
	out := make(chan string)
	go func() {
		defer close(out)
		for _, w := range list {
			if !send(ctx, out, w) {
				return
			}
		}
	}()
	return out
}

func FromSeq(ctx context.Context, seq iter.Seq[string]) <-chan string {
	out := make(chan string)
	go func() {
		defer close(out)
		for w := range seq {
			if !send(ctx, out, w) {
				return
			}
		}
	}()
	return out
}

func Square(ctx context.Context, in <-chan string) <-chan Scored {
	out := make(chan Scored)
	go func() {
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case w, ok := <-in:
				if !ok {
					return
				}
				s := words.Score(w)
				if !send(ctx, out, Scored{Word: w, Value: s * s}) {
					return
				}
			}
		}
	}()
	return out
}

func FanOut(ctx context.Context, in <-chan string, workers int) []<-chan Scored {
	outs := make([]<-chan Scored, max(workers, 1))
	for i := range outs {
		outs[i] = Square(ctx, in)
	}
	return outs
}

func Merge(ctx context.Context, ins ...<-chan Scored) <-chan Scored {
	out := make(chan Scored)
	var wg sync.WaitGroup
	for _, in := range ins {
		wg.Go(func() {
			for s := range in {
				if !send(ctx, out, s) {
					return
				}
			}
		})
	}
	go func() {
		wg.Wait()
		close(out)
	}()
	return out
}

func Sink(ctx context.Context, in <-chan Scored) (Summary, error) {
	sum := Summary{Counts: map[string]int{}}
	for {
		select {
		case <-ctx.Done():
			return sum, ctx.Err()
		case s, ok := <-in:
			if !ok {
				return sum, ctx.Err()
			}
			sum.add(s)
		}
	}
}

func Run(ctx context.Context, src <-chan string, workers int) (Summary, error) {
	return Sink(ctx, Merge(ctx, FanOut(ctx, src, workers)...))
}

func Sequential(seq iter.Seq[string]) Summary {
	sum := Summary{Counts: map[string]int{}}
	for w := range seq {
		s := words.Score(w)
		sum.add(Scored{Word: w, Value: s * s})
	}
	return sum
}

func (s Summary) Top(n int) []WordCount {
	out := make([]WordCount, 0, len(s.Counts))
	for w, c := range s.Counts {
		v := words.Score(w)
		out = append(out, WordCount{Word: w, Count: c, Score: c * v * v})
	}
	slices.SortFunc(out, func(a, b WordCount) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Word, b.Word))
	})
	return out[:min(n, len(out))]
}

func (s *Summary) add(v Scored) {
	s.Words++
	s.Total += v.Value
	s.Counts[v.Word]++
}

func send[T any](ctx context.Context, out chan<- T, v T) bool {
	select {
	case out <- v:
		return true
	case <-ctx.Done():
		return false
	}
}
