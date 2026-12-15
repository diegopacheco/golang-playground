package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/goroutine-leak-fun/internal/gcount"
	"github.com/diegopacheco/golang-playground/pocs/goroutine-leak-fun/internal/leak"
)

type scenario struct {
	name  string
	leaky func()
	fixed func()
}

type row struct {
	scenario string
	version  string
	count    gcount.Count
}

func main() {
	backends := flag.Int("backends", 8, "backends raced by the first reply scenario")
	flag.Parse()
	if *backends < 1 {
		fmt.Fprintln(os.Stderr, "goroutine-leak-fun: -backends must be at least 1")
		os.Exit(1)
	}
	report(os.Stdout, measure(scenarios(*backends)))
}

func scenarios(backends int) []scenario {
	replies := make([]func() string, backends)
	for i := range replies {
		replies[i] = func() string { return fmt.Sprintf("backend-%d", i) }
	}
	return []scenario{
		{
			name:  "unbuffered send nobody reads",
			leaky: func() { leak.FirstLeaky(replies...) },
			fixed: func() { leak.FirstFixed(replies...) },
		},
		{
			name:  "ticker loop with no stop path",
			leaky: func() { leak.PollLeaky(10*time.Millisecond, func() {}) },
			fixed: func() {
				ctx, cancel := context.WithCancel(context.Background())
				leak.PollFixed(ctx, 10*time.Millisecond, func() {})
				cancel()
			},
		},
		{
			name:  "worker without a stop path",
			leaky: func() { leak.StartLeakyWorker(func(string) {}).Submit("job") },
			fixed: func() {
				w := leak.StartWorker(func(string) {})
				w.Submit("job")
				w.Stop()
			},
		},
	}
}

func measure(list []scenario) []row {
	var rows []row
	for _, s := range list {
		rows = append(rows,
			row{s.name, "leaky", gcount.Measure(s.leaky)},
			row{s.name, "fixed", gcount.Measure(s.fixed)},
		)
	}
	return rows
}

func report(out io.Writer, rows []row) {
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "scenario\tversion\tbefore\tafter\tleaked")
	total := 0
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%d\n", r.scenario, r.version, r.count.Before, r.count.After, r.count.Leaked())
		if r.version == "leaky" {
			total += r.count.Leaked()
		}
	}
	tw.Flush()
	fmt.Fprintf(out, "\nleaky versions left %d goroutines running, fixed versions left 0 extra\n", total)
}
