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

	"github.com/diegopacheco/golang-playground/pocs/singleflight-cache-fun/internal/cache"
	"github.com/diegopacheco/golang-playground/pocs/singleflight-cache-fun/internal/scenario"
)

type config struct {
	scenario scenario.Config
	timeout  time.Duration
}

func main() {
	cfg := config{scenario: scenario.Config{Key: "user:42", Value: "ana"}}
	flag.IntVar(&cfg.scenario.Callers, "callers", 1000, "goroutines asking for the same key")
	flag.DurationVar(&cfg.scenario.Delay, "delay", 100*time.Millisecond, "latency of one store read")
	flag.DurationVar(&cfg.timeout, "timeout", 30*time.Millisecond, "how long the DoChan caller waits")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Stdout, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "singleflight-cache-fun: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out io.Writer, cfg config) error {
	sc := cfg.scenario
	if sc.Callers < 1 {
		return errors.New("-callers must be at least 1")
	}
	rows := []scenario.Row{
		scenario.Stampede(ctx, sc, cache.Direct, sc.Key),
		scenario.Stampede(ctx, sc, cache.Deduped, sc.Key),
		scenario.Stampede(ctx, sc, cache.Deduped, "missing"),
	}
	joined, err := scenario.Forget(ctx, sc, false)
	if err != nil {
		return fmt.Errorf("forget scenario: %w", err)
	}
	forgot, err := scenario.Forget(ctx, sc, true)
	if err != nil {
		return fmt.Errorf("forget scenario: %w", err)
	}
	wait, err := scenario.Timeout(ctx, sc, cfg.timeout)
	if err != nil {
		return fmt.Errorf("timeout scenario: %w", err)
	}
	printReport(out, cfg, rows, joined, forgot, wait)
	return nil
}

func printReport(out io.Writer, cfg config, rows []scenario.Row, joined, forgot int64, wait scenario.Wait) {
	sc := cfg.scenario
	fmt.Fprintf(out, "cold cache stampede: %d goroutines, store delay %s\n\n", sc.Callers, sc.Delay)
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(tw, "mode\tkey\tcallers\tstore hits\terrors\ttook\t")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%d\t%s\t\n", r.Mode, r.Key, r.Callers, r.Hits, r.Errors, r.Took.Round(time.Millisecond))
	}
	tw.Flush()
	if rows[2].FirstErr != nil {
		fmt.Fprintf(out, "\nshared error: %v\n", rows[2].FirstErr)
	}
	fmt.Fprintf(out, "\nForget: second caller arrives %s into a %s load\n", sc.Delay/4, sc.Delay)
	fmt.Fprintf(out, "  without Forget: store hits %d (joins the flight)\n", joined)
	fmt.Fprintf(out, "  with Forget:    store hits %d (starts a new flight)\n", forgot)
	fmt.Fprintf(out, "\nDoChan: caller waits at most %s for a %s load\n", cfg.timeout, sc.Delay)
	fmt.Fprintf(out, "  caller result: %v after %s\n", wait.Err, wait.Waited.Round(time.Millisecond))
	fmt.Fprintf(out, "  next Get joins the same flight: value %q, store hits %d\n", wait.Value, wait.Hits)
}
