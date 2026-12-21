package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/profiling-trace-fun/internal/profile"
	"github.com/diegopacheco/golang-playground/pocs/profiling-trace-fun/internal/workload"
)

type config struct {
	items   int
	workers int
	fixed   bool
	prof    profile.Config
}

func main() {
	var cfg config
	flag.IntVar(&cfg.items, "items", 50000, "order lines to process")
	flag.IntVar(&cfg.workers, "workers", runtime.GOMAXPROCS(0), "goroutines that score items")
	flag.BoolVar(&cfg.fixed, "fixed", false, "run the optimized version")
	flag.StringVar(&cfg.prof.CPU, "cpuprofile", "", "write a CPU profile to this file, such as .run/cpu.pprof")
	flag.StringVar(&cfg.prof.Mem, "memprofile", "", "write an allocs profile to this file, such as .run/mem.pprof")
	flag.StringVar(&cfg.prof.Trace, "trace", "", "write an execution trace to this file, such as .run/trace.out")
	flag.Parse()

	if err := run(os.Stdout, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "profiling-trace-fun: %v\n", err)
		os.Exit(1)
	}
}

func run(out io.Writer, cfg config) error {
	if cfg.items < 0 || cfg.workers < 1 {
		return fmt.Errorf("want items >= 0 and workers >= 1, got %d and %d", cfg.items, cfg.workers)
	}
	mode, work := "slow", workload.Slow
	if cfg.fixed {
		mode, work = "fixed", workload.Fixed
	}

	stop, err := profile.Start(cfg.prof)
	if err != nil {
		return fmt.Errorf("start profiling: %w", err)
	}
	start := time.Now()
	res := work(cfg.items, cfg.workers)
	elapsed := time.Since(start)
	if err := stop(); err != nil {
		return fmt.Errorf("stop profiling: %w", err)
	}

	fmt.Fprintf(out, "mode:    %s (items=%d workers=%d)\n", mode, cfg.items, cfg.workers)
	fmt.Fprintf(out, "report:  %d lines, %d bytes, crc32 %08x\n", res.Lines, res.Bytes, res.Checksum)
	fmt.Fprintf(out, "totals:  %s\n", totals(res))
	fmt.Fprintf(out, "elapsed: %s\n", elapsed.Round(time.Millisecond))
	for _, f := range []struct{ name, path string }{{"cpu", cfg.prof.CPU}, {"mem", cfg.prof.Mem}, {"trace", cfg.prof.Trace}} {
		if f.path != "" {
			fmt.Fprintf(out, "%-8s %s\n", f.name+":", f.path)
		}
	}
	return nil
}

func totals(res workload.Result) string {
	parts := make([]string, len(workload.Categories))
	for i, c := range workload.Categories {
		parts[i] = fmt.Sprintf("%s=%d", c, res.Totals[i])
	}
	return strings.Join(parts, " ")
}
