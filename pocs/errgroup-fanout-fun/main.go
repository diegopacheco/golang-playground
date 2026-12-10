package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"text/tabwriter"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/errgroup-fanout-fun/internal/fanout"
	"github.com/diegopacheco/golang-playground/pocs/errgroup-fanout-fun/internal/httpc"
	"github.com/diegopacheco/golang-playground/pocs/errgroup-fanout-fun/internal/server"
)

type config struct {
	items     int
	limit     int
	fail      int
	slowEvery int
	fast      time.Duration
	slow      time.Duration
	timeout   time.Duration
}

func main() {
	var cfg config
	flag.IntVar(&cfg.items, "n", 12, "number of URLs to fetch")
	flag.IntVar(&cfg.limit, "limit", 4, "max requests in flight (errgroup SetLimit)")
	flag.IntVar(&cfg.fail, "fail", -1, "item id that answers 500, -1 for none")
	flag.IntVar(&cfg.slowEvery, "slow-every", 3, "every Nth item is slow")
	flag.DurationVar(&cfg.fast, "fast", 20*time.Millisecond, "delay of a fast item")
	flag.DurationVar(&cfg.slow, "slow", 400*time.Millisecond, "delay of a slow item")
	flag.DurationVar(&cfg.timeout, "timeout", 5*time.Second, "http client timeout")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Stdout, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "errgroup-fanout-fun: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out io.Writer, cfg config) (err error) {
	if cfg.items < 1 || cfg.limit < 1 {
		return errors.New("-n and -limit must be at least 1")
	}
	srv, err := server.Start(server.Handler(server.Config{
		FastDelay: cfg.fast,
		SlowDelay: cfg.slow,
		SlowEvery: cfg.slowEvery,
		FailID:    cfg.fail,
	}))
	if err != nil {
		return fmt.Errorf("start server: %w", err)
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err = errors.Join(err, srv.Close(closeCtx))
	}()

	paths := make([]string, cfg.items)
	for i := range paths {
		paths[i] = fmt.Sprintf("/items/%d", i)
	}
	start := time.Now()
	report, fanErr := fanout.Run(ctx, httpc.New(srv.URL, cfg.timeout), paths, cfg.limit)
	printReport(out, cfg, report, fanErr, time.Since(start))
	return nil
}

func printReport(out io.Writer, cfg config, report fanout.Report, fanErr error, took time.Duration) {
	fmt.Fprintf(out, "server: in-process on 127.0.0.1:0, 1 in every %d items is slow (%s), fast %s, fail item %d\n", cfg.slowEvery, cfg.slow, cfg.fast, cfg.fail)
	fmt.Fprintf(out, "fan-out: %d requests, errgroup limit %d\n\n", cfg.items, cfg.limit)
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "path\tstatus\ttook\tbody")
	for _, r := range report.Results {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", r.Path, r.Status, r.Took.Round(time.Millisecond), r.Body)
	}
	tw.Flush()
	fmt.Fprintf(out, "\nmax in flight: %d (limit %d)\n", report.MaxInFlight, cfg.limit)
	fmt.Fprintf(out, "ok %d, failed %d, canceled %d, skipped %d\n",
		report.Count(fanout.OK), report.Count(fanout.Failed), report.Count(fanout.Canceled), report.Count(fanout.Skipped))
	if fanErr != nil {
		fmt.Fprintf(out, "first error: %v\n", fanErr)
	}
	fmt.Fprintf(out, "elapsed: %s\n", took.Round(time.Millisecond))
}
