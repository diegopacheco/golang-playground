package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/heap-scheduler-fun/internal/jobqueue"
	"github.com/diegopacheco/golang-playground/pocs/heap-scheduler-fun/internal/scheduler"
)

type plan struct {
	name     string
	insert   float64
	due      float64
	priority int
}

type ran struct {
	plan plan
	at   time.Duration
}

var plans = []plan{
	{"nightly-report", 0, 5, 1},
	{"cache-warmup", 0, 3, 1},
	{"email-digest", 0, 2, 1},
	{"fraud-alert", 0, 2, 9},
	{"weekly-cleanup", 0, 60, 1},
	{"hotfix-deploy", 1, 1.5, 5},
}

func main() {
	unit := flag.Duration("unit", 100*time.Millisecond, "time unit that plan offsets are multiplied by")
	window := flag.Float64("window", 6, "units to run before stopping the scheduler")
	flag.Parse()

	if err := run(context.Background(), os.Stdout, *unit, *window); err != nil {
		fmt.Fprintf(os.Stderr, "heap-scheduler-fun: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out io.Writer, unit time.Duration, window float64) error {
	clock := scheduler.SystemClock{}
	start := clock.Now()
	offset := func(units float64) time.Duration { return time.Duration(units * float64(unit)) }
	byName := map[string]plan{}
	var runs []ran
	s := scheduler.Start(ctx, clock, func(j jobqueue.Job, at time.Time) {
		runs = append(runs, ran{byName[j.Name], at.Sub(start)})
	})
	for _, p := range plans {
		byName[p.name] = p
		time.Sleep(time.Until(start.Add(offset(p.insert))))
		job := jobqueue.Job{Name: p.name, RunAt: start.Add(offset(p.due)), Priority: p.priority}
		if err := s.Schedule(job); err != nil {
			return fmt.Errorf("schedule %s: %w", p.name, err)
		}
	}
	time.Sleep(time.Until(start.Add(offset(window))))
	pending := s.Stop()
	report(out, unit, runs, pending, offset)
	return nil
}

func report(out io.Writer, unit time.Duration, runs []ran, pending int, offset func(float64) time.Duration) {
	fmt.Fprintf(out, "unit %s, %d jobs planned\n\n", unit, len(plans))
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "#	job	priority	inserted	due	ran	late by")
	for i, r := range runs {
		due := offset(r.plan.due)
		fmt.Fprintf(tw, "%d	%s	%d	+%s	+%s	+%s	%s\n", i+1, r.plan.name, r.plan.priority,
			offset(r.plan.insert), due, r.at.Round(time.Millisecond), (r.at - due).Round(100*time.Microsecond))
	}
	tw.Flush()
	fmt.Fprintf(out, "\nstopped with %d pending job(s) still in the heap\n", pending)
}
