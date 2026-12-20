package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/pipeline-patterns-fun/internal/pipeline"
	"github.com/diegopacheco/golang-playground/pocs/pipeline-patterns-fun/internal/words"
)

//go:embed corpus.txt
var corpus string

type config struct {
	file    string
	workers int
	top     int
	repeat  int
	iter    bool
	timeout time.Duration
}

type result struct {
	cfg        config
	generator  string
	summary    pipeline.Summary
	sequential pipeline.Summary
	err        error
	elapsed    time.Duration
	before     int
	after      int
}

func main() {
	var cfg config
	flag.StringVar(&cfg.file, "file", "", "text file to process (default: built-in corpus)")
	flag.IntVar(&cfg.workers, "workers", 4, "square stage workers to fan out to")
	flag.IntVar(&cfg.top, "top", 10, "most frequent words to print")
	flag.IntVar(&cfg.repeat, "repeat", 1000, "times to repeat the text")
	flag.BoolVar(&cfg.iter, "iter", false, "use the iter.Seq generator instead of the slice generator")
	flag.DurationVar(&cfg.timeout, "timeout", 0, "cancel the pipeline after this long (0 means never)")
	flag.Parse()

	if err := run(os.Stdout, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "pipeline-patterns-fun: %v\n", err)
		os.Exit(1)
	}
}

func run(out io.Writer, cfg config) error {
	text, err := load(cfg.file)
	if err != nil {
		return err
	}
	text = strings.Repeat(text+"\n", max(cfg.repeat, 1))

	var list []string
	if !cfg.iter {
		list = slices.Collect(words.Split(text))
	}

	res := result{cfg: cfg, generator: "slice", before: runtime.NumGoroutine()}
	ctx, cancel := withTimeout(cfg.timeout)
	defer cancel()
	start := time.Now()
	src := pipeline.Generate(ctx, list)
	if cfg.iter {
		res.generator = "iter.Seq"
		src = pipeline.FromSeq(ctx, words.Split(text))
	}
	res.summary, res.err = pipeline.Run(ctx, src, cfg.workers)
	res.elapsed = time.Since(start)
	res.after = settle(res.before)
	res.sequential = pipeline.Sequential(words.Split(text))
	report(out, res)
	return nil
}

func withTimeout(d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		return context.WithCancel(context.Background())
	}
	return context.WithTimeout(context.Background(), d)
}

func load(path string) (string, error) {
	if path == "" {
		return corpus, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	return string(b), nil
}

func settle(target int) int {
	for range 100 {
		if n := runtime.NumGoroutine(); n <= target {
			return n
		}
		time.Sleep(time.Millisecond)
	}
	return runtime.NumGoroutine()
}

func report(out io.Writer, r result) {
	fmt.Fprintf(out, "generator: %s, workers: %d, text repeated %d times\n", r.generator, r.cfg.workers, r.cfg.repeat)
	if r.err != nil {
		fmt.Fprintf(out, "pipeline stopped early: %v\n", r.err)
	}
	fmt.Fprintf(out, "pipeline:   %d words, %d distinct, total score %d, %s\n", r.summary.Words, len(r.summary.Counts), r.summary.Total, r.elapsed.Round(time.Microsecond))
	fmt.Fprintf(out, "sequential: %d words, %d distinct, total score %d\n", r.sequential.Words, len(r.sequential.Counts), r.sequential.Total)
	fmt.Fprintf(out, "match: %t\n", r.err == nil && r.summary.Total == r.sequential.Total && r.summary.Words == r.sequential.Words)
	fmt.Fprintf(out, "goroutines before: %d, after: %d\n\n", r.before, r.after)
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(tw, "word\tcount\tscore\t")
	for _, wc := range r.summary.Top(r.cfg.top) {
		fmt.Fprintf(tw, "%s\t%d\t%d\t\n", wc.Word, wc.Count, wc.Score)
	}
	tw.Flush()
}
