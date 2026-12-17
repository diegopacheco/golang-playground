package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"text/tabwriter"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/io-streaming-fun/internal/csvgen"
	"github.com/diegopacheco/golang-playground/pocs/io-streaming-fun/internal/memwatch"
	"github.com/diegopacheco/golang-playground/pocs/io-streaming-fun/internal/pipeline"
)

type config struct {
	rows int
	seed uint64
	out  string
}

type result struct {
	wrote   pipeline.Summary
	read    pipeline.Summary
	mem     memwatch.Stats
	elapsed time.Duration
}

func main() {
	var cfg config
	flag.IntVar(&cfg.rows, "rows", 2_000_000, "csv rows to generate")
	flag.Uint64Var(&cfg.seed, "seed", 42, "random seed for the generated csv")
	flag.StringVar(&cfg.out, "out", ".run/orders.csv.gz", "gzip file to write")
	flag.Parse()

	res, err := run(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "io-streaming-fun: %v\n", err)
		os.Exit(1)
	}
	report(os.Stdout, cfg, res)
}

func run(cfg config) (result, error) {
	if err := os.MkdirAll(filepath.Dir(cfg.out), 0o755); err != nil {
		return result{}, fmt.Errorf("create output dir: %w", err)
	}
	start := time.Now()
	stop := memwatch.Start(5 * time.Millisecond)
	src := pipeline.Produce(func(w io.Writer) error { return csvgen.Write(w, cfg.rows, cfg.seed) })
	defer src.Close()
	wrote, err := pipeline.Compress(src, cfg.out)
	if err != nil {
		stop()
		return result{}, fmt.Errorf("compress: %w", err)
	}
	read, err := pipeline.Verify(cfg.out, wrote)
	mem := stop()
	if err != nil {
		return result{}, fmt.Errorf("verify: %w", err)
	}
	return result{wrote: wrote, read: read, mem: mem, elapsed: time.Since(start)}, nil
}

func report(out io.Writer, cfg config, res result) {
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "rows\t%d\n", res.wrote.Rows)
	fmt.Fprintf(tw, "output\t%s\n", cfg.out)
	fmt.Fprintf(tw, "csv bytes (transformed)\t%.1f MiB\n", mib(uint64(res.wrote.PlainBytes)))
	fmt.Fprintf(tw, "gzip bytes on disk\t%.1f MiB (%.0f%% of csv)\n", mib(uint64(res.wrote.GzipBytes)), 100*float64(res.wrote.GzipBytes)/float64(res.wrote.PlainBytes))
	fmt.Fprintf(tw, "sha256 while writing\t%s\n", res.wrote.SHA256)
	fmt.Fprintf(tw, "sha256 on read back\t%s\n", res.read.SHA256)
	fmt.Fprintf(tw, "verify\tok, %d rows and %d bytes match\n", res.read.Rows, res.read.PlainBytes)
	fmt.Fprintf(tw, "peak heap (MemStats.HeapAlloc)\t%.1f MiB over %d samples\n", mib(res.mem.PeakHeap), res.mem.Samples)
	fmt.Fprintf(tw, "total allocated\t%.1f MiB in %d GC cycles\n", mib(res.mem.TotalAlloc), res.mem.NumGC)
	fmt.Fprintf(tw, "elapsed\t%s\n", res.elapsed.Round(time.Millisecond))
	tw.Flush()
}

func mib(b uint64) float64 {
	return float64(b) / (1 << 20)
}
