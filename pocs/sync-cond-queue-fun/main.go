package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/sync-cond-queue-fun/internal/load"
	"github.com/diegopacheco/golang-playground/pocs/sync-cond-queue-fun/internal/queue"
)

type blockingQueue interface {
	Put(v int) error
	Take() (int, error)
	Close()
}

var impls = []struct {
	name string
	make func(capacity int) blockingQueue
}{
	{"sync.Cond", func(c int) blockingQueue { return queue.NewCond(c) }},
	{"channel", func(c int) blockingQueue { return queue.NewChan(c) }},
}

type config struct {
	producers int
	consumers int
	items     int
	capacity  int
}

type row struct {
	name     string
	capacity int
	result   load.Result
}

func main() {
	var cfg config
	flag.IntVar(&cfg.producers, "producers", 4, "producer goroutines")
	flag.IntVar(&cfg.consumers, "consumers", 4, "consumer goroutines")
	flag.IntVar(&cfg.items, "items", 1_000_000, "items to move through each queue")
	flag.IntVar(&cfg.capacity, "capacity", 64, "queue capacity, also compared with capacity 1")
	flag.Parse()

	if err := run(os.Stdout, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "sync-cond-queue-fun: %v\n", err)
		os.Exit(1)
	}
}

func run(out io.Writer, cfg config) error {
	if cfg.producers < 1 || cfg.consumers < 1 || cfg.items < 1 || cfg.capacity < 1 {
		return errors.New("-producers, -consumers, -items and -capacity must be at least 1")
	}
	capacities := []int{1}
	if cfg.capacity > 1 {
		capacities = append(capacities, cfg.capacity)
	}
	var rows []row
	for _, capacity := range capacities {
		for _, impl := range impls {
			res, err := load.Run(impl.make(capacity), cfg.producers, cfg.consumers, cfg.items)
			if err != nil {
				return fmt.Errorf("%s capacity %d: %w", impl.name, capacity, err)
			}
			rows = append(rows, row{name: impl.name, capacity: capacity, result: res})
		}
	}
	printReport(out, cfg, rows)
	return nil
}

func printReport(out io.Writer, cfg config, rows []row) {
	fmt.Fprintf(out, "%d producers, %d consumers, %d items per run, every item checked (count and sum)\n\n", cfg.producers, cfg.consumers, cfg.items)
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(tw, "queue\tcapacity\ttaken\ttook\titems/s\t")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%d\t%d\t%s\t%.0f\t\n", r.name, r.capacity, r.result.Taken, r.result.Took.Round(time.Millisecond), r.result.PerSecond())
	}
	tw.Flush()
}
