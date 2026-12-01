package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/diegopacheco/golang-playground/pocs/swiss-map-bench/internal/report"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "benchsum:", err)
		os.Exit(1)
	}
}

func run() error {
	results, err := report.Parse(os.Stdin)
	if err != nil {
		return err
	}
	if len(results) == 0 {
		return errors.New("no BenchmarkMaps results on stdin")
	}
	return report.Render(os.Stdout, results)
}
