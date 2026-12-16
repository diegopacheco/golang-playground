package scheduler

import (
	"context"
	"errors"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/heap-scheduler-fun/internal/jobqueue"
)

var ErrStopped = errors.New("scheduler stopped")

type Clock interface {
	Now() time.Time
}

type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now() }

type Runner func(job jobqueue.Job, at time.Time)

type Scheduler struct {
	clock   Clock
	run     Runner
	add     chan jobqueue.Job
	cancel  context.CancelFunc
	done    chan struct{}
	pending int
}

func Start(ctx context.Context, clock Clock, run Runner) *Scheduler {
	ctx, cancel := context.WithCancel(ctx)
	s := &Scheduler{
		clock:  clock,
		run:    run,
		add:    make(chan jobqueue.Job),
		cancel: cancel,
		done:   make(chan struct{}),
	}
	go s.loop(ctx)
	return s
}

func (s *Scheduler) Schedule(j jobqueue.Job) error {
	select {
	case s.add <- j:
		return nil
	case <-s.done:
		return ErrStopped
	}
}

func (s *Scheduler) Stop() int {
	s.cancel()
	<-s.done
	return s.pending
}

func (s *Scheduler) loop(ctx context.Context) {
	defer close(s.done)
	var q jobqueue.Queue
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()
	var armed time.Time
	for {
		if next, ok := q.Peek(); ok && !next.RunAt.Equal(armed) {
			timer.Reset(next.RunAt.Sub(s.clock.Now()))
			armed = next.RunAt
		}
		select {
		case <-ctx.Done():
			s.pending = q.Len()
			return
		case j := <-s.add:
			q.Push(j)
		case <-timer.C:
			armed = time.Time{}
			s.runDue(&q)
		}
	}
}

func (s *Scheduler) runDue(q *jobqueue.Queue) {
	now := s.clock.Now()
	for {
		next, ok := q.Peek()
		if !ok || next.RunAt.After(now) {
			return
		}
		q.Pop()
		s.run(next, now)
	}
}
