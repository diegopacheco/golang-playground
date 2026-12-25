package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/sync-pool-fun/internal/bufpool"
	"github.com/diegopacheco/golang-playground/pocs/sync-pool-fun/internal/measure"
	"github.com/diegopacheco/golang-playground/pocs/sync-pool-fun/internal/record"
	"github.com/diegopacheco/golang-playground/pocs/sync-pool-fun/internal/render"
)

type config struct {
	records  int
	bigEvery int
	bigSize  int
	maxCap   int
}

type row struct {
	name   string
	usage  measure.Usage
	digest [sha256.Size]byte
}

func main() {
	var cfg config
	flag.IntVar(&cfg.records, "records", 200000, "records to render")
	flag.IntVar(&cfg.bigEvery, "big-every", 1000, "one record in N has a big note, 0 for none")
	flag.IntVar(&cfg.bigSize, "big-size", 128<<10, "bytes in a big note")
	flag.IntVar(&cfg.maxCap, "max-cap", 64<<10, "largest buffer capacity the pool keeps")
	flag.Parse()

	if err := run(os.Stdout, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "sync-pool-fun: %v\n", err)
		os.Exit(1)
	}
}

func run(out io.Writer, cfg config) error {
	if cfg.records < 1 {
		return errors.New("-records must be at least 1")
	}
	recs := record.Generate(cfg.records, cfg.bigEvery, cfg.bigSize)
	pool := bufpool.New(cfg.maxCap)

	plain, err := measureRender(func(w io.Writer) error { return render.Plain(w, recs) })
	if err != nil {
		return fmt.Errorf("plain: %w", err)
	}
	pooled, err := measureRender(func(w io.Writer) error { return render.Pooled(w, recs, pool) })
	if err != nil {
		return fmt.Errorf("pooled: %w", err)
	}
	plain.name, pooled.name = "plain", "sync.Pool"
	withReset, withoutReset := resetRule(recs[:2])
	printReport(out, cfg, []row{plain, pooled}, pool.Dropped(), withReset, withoutReset)
	return nil
}

func measureRender(f func(io.Writer) error) (row, error) {
	h := sha256.New()
	usage, err := measure.Run(func() error { return f(h) })
	var r row
	r.usage = usage
	copy(r.digest[:], h.Sum(nil))
	return r, err
}

func resetRule(recs []record.Record) (string, string) {
	good := bufpool.New(64 << 10)
	b := good.Get()
	render.Write(b, recs[0])
	good.Put(b)
	b = good.Get()
	render.Write(b, recs[1])
	withReset := b.String()

	bad := sync.Pool{New: func() any { return new(bytes.Buffer) }}
	b = bad.Get().(*bytes.Buffer)
	render.Write(b, recs[0])
	bad.Put(b)
	b = bad.Get().(*bytes.Buffer)
	render.Write(b, recs[1])
	return withReset, b.String()
}

func printReport(out io.Writer, cfg config, rows []row, dropped int64, withReset, withoutReset string) {
	fmt.Fprintf(out, "rendering %d records, 1 in %d with a %d KiB note, pool keeps buffers up to %d KiB\n\n", cfg.records, cfg.bigEvery, cfg.bigSize>>10, cfg.maxCap>>10)
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(tw, "mode\tallocs\tallocs/record\tbytes allocated\ttime\tsha256\t")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%d\t%.2f\t%.1f MiB\t%s\t%x\t\n", r.name, r.usage.Allocs, float64(r.usage.Allocs)/float64(cfg.records), float64(r.usage.Bytes)/(1<<20), r.usage.Took.Round(time.Millisecond), r.digest[:6])
	}
	tw.Flush()
	plain, pooled := rows[0].usage, rows[1].usage
	fmt.Fprintf(out, "\nsame output: %v\n", rows[0].digest == rows[1].digest)
	fmt.Fprintf(out, "allocs saved: %.1f%%, bytes saved: %.1f%%\n", saved(plain.Allocs, pooled.Allocs), saved(plain.Bytes, pooled.Bytes))
	fmt.Fprintf(out, "oversized buffers dropped by Put: %d\n", dropped)
	fmt.Fprintf(out, "\nReset before Put, render record 0, put the buffer back, then render record 1:\n")
	fmt.Fprintf(out, "  with Reset:    %s\n", indent(withReset))
	fmt.Fprintf(out, "  without Reset: %s\n", indent(withoutReset))
}

func indent(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(s), "\n", "\n                 ")
}

func saved(before, after uint64) float64 {
	return 100 * (1 - float64(after)/float64(before))
}
