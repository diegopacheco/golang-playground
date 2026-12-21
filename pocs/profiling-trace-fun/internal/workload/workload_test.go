package workload

import "testing"

func TestFixedGivesTheSameResultAsSlow(t *testing.T) {
	tests := []struct {
		name           string
		items, workers int
	}{
		{"no items", 0, 4},
		{"one worker has no contention", 500, 1},
		{"more workers than items", 3, 16},
		{"items not divisible by workers", 1001, 7},
		{"zero workers falls back to one", 50, 0},
		{"larger run", 4000, 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			slow := Slow(tt.items, tt.workers)
			fixed := Fixed(tt.items, tt.workers)
			if slow != fixed {
				t.Fatalf("results differ, the optimization changed the output:\nslow  %+v\nfixed %+v", slow, fixed)
			}
			if slow.Lines != tt.items {
				t.Fatalf("Lines = %d, want %d", slow.Lines, tt.items)
			}
		})
	}
}

func TestTotalsDoNotDependOnWorkerCount(t *testing.T) {
	want := Fixed(2000, 1)
	for _, w := range []int{2, 3, 8, 32} {
		if got := Fixed(2000, w); got != want {
			t.Fatalf("workers=%d gave %+v, want %+v: per worker totals were lost in the merge", w, got, want)
		}
	}
}

func TestFixedAllocatesFarLess(t *testing.T) {
	slow := testing.AllocsPerRun(3, func() { Slow(2000, 4) })
	fixed := testing.AllocsPerRun(3, func() { Fixed(2000, 4) })
	if fixed*20 > slow {
		t.Fatalf("fixed allocs %.0f, slow allocs %.0f: want fixed at least 20x lower", fixed, slow)
	}
}

func BenchmarkWorkload(b *testing.B) {
	for _, tt := range []struct {
		name string
		run  func(int, int) Result
	}{{"slow", Slow}, {"fixed", Fixed}} {
		b.Run(tt.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				tt.run(5000, 8)
			}
		})
	}
}
