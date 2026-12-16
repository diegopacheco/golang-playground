package scheduler

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/heap-scheduler-fun/internal/jobqueue"
)

type run struct {
	name string
	at   time.Time
}

type recorder struct {
	mu   sync.Mutex
	runs []run
}

func (r *recorder) record(j jobqueue.Job, at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.runs = append(r.runs, run{j.Name, at})
}

func (r *recorder) names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, x := range r.runs {
		out = append(out, x.name)
	}
	return out
}

func (r *recorder) at(name string) time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, x := range r.runs {
		if x.name == name {
			return x.at
		}
	}
	return time.Time{}
}

func TestJobsRunInRunAtOrderAtTheirExactTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var rec recorder
		s := Start(t.Context(), SystemClock{}, rec.record)
		start := time.Now()
		for _, j := range []jobqueue.Job{
			{Name: "c", RunAt: start.Add(3 * time.Second)},
			{Name: "a", RunAt: start.Add(1 * time.Second)},
			{Name: "b", RunAt: start.Add(2 * time.Second)},
		} {
			if err := s.Schedule(j); err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(1500 * time.Millisecond)
		synctest.Wait()
		if got := rec.names(); !slices.Equal(got, []string{"a"}) {
			t.Fatalf("after 1.5s got %v, want only a: jobs must not run before runAt", got)
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if got := rec.names(); !slices.Equal(got, []string{"a", "b", "c"}) {
			t.Fatalf("got %v, want a b c", got)
		}
		if d := rec.at("c").Sub(start); d != 3*time.Second {
			t.Fatalf("c ran at +%s, want +3s", d)
		}
		s.Stop()
	})
}

func TestEarlierJobInsertedLaterResetsTheTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var rec recorder
		s := Start(t.Context(), SystemClock{}, rec.record)
		start := time.Now()
		if err := s.Schedule(jobqueue.Job{Name: "late", RunAt: start.Add(10 * time.Second)}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		if err := s.Schedule(jobqueue.Job{Name: "early", RunAt: start.Add(2 * time.Second)}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(1500 * time.Millisecond)
		synctest.Wait()
		if got := rec.names(); !slices.Equal(got, []string{"early"}) {
			t.Fatalf("at +2.5s got %v, want early: the sleeping timer must be re-armed for the new head", got)
		}
		if d := rec.at("early").Sub(start); d != 2*time.Second {
			t.Fatalf("early ran at +%s, want +2s", d)
		}
		time.Sleep(8 * time.Second)
		synctest.Wait()
		if got := rec.names(); !slices.Equal(got, []string{"early", "late"}) {
			t.Fatalf("got %v, want early late", got)
		}
		s.Stop()
	})
}

func TestTiesAreBrokenByPriority(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var rec recorder
		s := Start(t.Context(), SystemClock{}, rec.record)
		at := time.Now().Add(time.Second)
		for _, j := range []jobqueue.Job{
			{Name: "low", RunAt: at, Priority: 1},
			{Name: "high", RunAt: at, Priority: 9},
			{Name: "mid", RunAt: at, Priority: 5},
		} {
			if err := s.Schedule(j); err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if got := rec.names(); !slices.Equal(got, []string{"high", "mid", "low"}) {
			t.Fatalf("got %v, want high mid low", got)
		}
		s.Stop()
	})
}

func TestStopExitsCleanly(t *testing.T) {
	tests := []struct {
		name string
		stop func(s *Scheduler, cancel context.CancelFunc) int
	}{
		{"Stop returns the jobs it dropped", func(s *Scheduler, _ context.CancelFunc) int { return s.Stop() }},
		{"cancelling the parent ctx stops the loop too", func(s *Scheduler, cancel context.CancelFunc) int {
			cancel()
			return s.Stop()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var rec recorder
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				s := Start(ctx, SystemClock{}, rec.record)
				if err := s.Schedule(jobqueue.Job{Name: "far", RunAt: time.Now().Add(time.Hour)}); err != nil {
					t.Fatal(err)
				}
				if pending := tt.stop(s, cancel); pending != 1 {
					t.Fatalf("pending = %d, want 1", pending)
				}
				if err := s.Schedule(jobqueue.Job{Name: "after"}); !errors.Is(err, ErrStopped) {
					t.Fatalf("Schedule after stop = %v, want ErrStopped so callers never block forever", err)
				}
				time.Sleep(2 * time.Hour)
				synctest.Wait()
				if got := rec.names(); len(got) != 0 {
					t.Fatalf("stopped scheduler ran %v", got)
				}
			})
		})
	}
}

type aheadClock struct{ by time.Duration }

func (c aheadClock) Now() time.Time { return time.Now().Add(c.by) }

func TestDueTimeComesFromTheInjectedClock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var rec recorder
		s := Start(t.Context(), aheadClock{by: time.Hour}, rec.record)
		if err := s.Schedule(jobqueue.Job{Name: "due-by-clock", RunAt: time.Now().Add(30 * time.Minute)}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if got := rec.names(); !slices.Equal(got, []string{"due-by-clock"}) {
			t.Fatalf("got %v, want the job to run at once because the injected clock says it is due", got)
		}
		s.Stop()
	})
}
