package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/diegopacheco/golang-playground/pocs/golden-files-fun/internal/render"
	"github.com/diegopacheco/golang-playground/pocs/golden-files-fun/internal/sales"
)

type config struct {
	in     string
	format string
}

func main() {
	var cfg config
	flag.StringVar(&cfg.in, "in", "testdata/sales.json", "sales JSON file to render")
	flag.StringVar(&cfg.format, "format", "text", "report format: text or md")
	flag.Parse()

	if err := run(os.Stdout, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "golden-files-fun: %v\n", err)
		os.Exit(1)
	}
}

func run(out io.Writer, cfg config) error {
	format, err := render.ParseFormat(cfg.format)
	if err != nil {
		return err
	}
	f, err := os.Open(cfg.in)
	if err != nil {
		return fmt.Errorf("open input: %w", err)
	}
	defer f.Close()
	rep, err := sales.Load(f)
	if err != nil {
		return fmt.Errorf("%s: %w", cfg.in, err)
	}
	return render.Write(out, format, rep)
}
