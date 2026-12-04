package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"text/tabwriter"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/unique-fun/internal/entries"
	"github.com/diegopacheco/golang-playground/pocs/unique-fun/internal/logsynth"
	"github.com/diegopacheco/golang-playground/pocs/unique-fun/internal/measure"
)

type config struct {
	lines  int
	rounds int
	seed   uint64
}

type row struct {
	name    string
	usage   measure.Usage
	compare time.Duration
	matches int
}

func main() {
	var cfg config
	flag.IntVar(&cfg.lines, "lines", 1_000_000, "synthetic log lines to generate")
	flag.IntVar(&cfg.rounds, "rounds", 20, "compare passes to average")
	flag.Uint64Var(&cfg.seed, "seed", 42, "random seed for the synthetic log")
	flag.Parse()

	if err := run(os.Stdout, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "unique-fun: %v\n", err)
		os.Exit(1)
	}
}

func run(out io.Writer, cfg config) error {
	var log bytes.Buffer
	if err := logsynth.Write(&log, cfg.lines, cfg.seed); err != nil {
		return fmt.Errorf("generate log: %w", err)
	}
	raw := log.Bytes()
	target := entries.Plain{Host: logsynth.Hosts()[6], Level: "ERROR"}

	plain, plainUsage, err := measure.Heap(func() ([]entries.Plain, error) {
		return entries.ParsePlain(bytes.NewReader(raw))
	})
	if err != nil {
		return fmt.Errorf("parse plain: %w", err)
	}
	interned, internedUsage, err := measure.Heap(func() ([]entries.Interned, error) {
		return entries.ParseInterned(bytes.NewReader(raw))
	})
	if err != nil {
		return fmt.Errorf("parse interned: %w", err)
	}
	runtime.KeepAlive(raw)

	plainTime, plainMatches := measure.Time(cfg.rounds, func() int { return entries.CountPlain(plain, target) })
	handle := entries.Intern(target)
	internedTime, internedMatches := measure.Time(cfg.rounds, func() int { return entries.CountInterned(interned, handle) })
	if plainMatches != internedMatches {
		return fmt.Errorf("match counts differ: plain=%d interned=%d", plainMatches, internedMatches)
	}

	fmt.Fprintf(out, "log: %d lines, %.1f MiB, %d hosts x %d levels\n", cfg.lines, mib(int64(len(raw))), len(logsynth.Hosts()), len(logsynth.Levels()))
	fmt.Fprintf(out, "query: host=%s level=%s, %d compare passes\n\n", target.Host, target.Level, cfg.rounds)
	printTable(out, []row{
		{"string", plainUsage, plainTime, plainMatches},
		{"unique.Handle[string]", internedUsage, internedTime, internedMatches},
	})
	fmt.Fprintf(out, "\nretained heap saved: %.0f%%\n", 100*(1-float64(internedUsage.HeapBytes)/float64(plainUsage.HeapBytes)))
	fmt.Fprintf(out, "compare speedup: %.1fx\n", float64(plainTime)/float64(internedTime))
	return nil
}

func printTable(out io.Writer, rows []row) {
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(tw, "representation\tallocs\tretained heap\tcompare pass\tmatches\t")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%d\t%.1f MiB\t%s\t%d\t\n", r.name, r.usage.Allocs, mib(r.usage.HeapBytes), r.compare.Round(time.Microsecond), r.matches)
	}
	tw.Flush()
}

func mib(b int64) float64 {
	return float64(b) / (1 << 20)
}
