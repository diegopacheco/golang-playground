package main

import (
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/diegopacheco/golang-playground/pocs/fuzz-testing-fun/internal/query"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: fuzz-testing-fun 'key=value&key2=value2' [more inputs]")
		os.Exit(2)
	}
	failed := false
	for _, in := range os.Args[1:] {
		pairs, err := query.Parse(in)
		report(os.Stdout, in, pairs, err)
		failed = failed || err != nil
	}
	if failed {
		os.Exit(1)
	}
}

func report(out io.Writer, in string, pairs []query.Pair, err error) {
	fmt.Fprintf(out, "input:     %q\n", in)
	if err != nil {
		fmt.Fprintf(out, "error:     %v\n\n", err)
		return
	}
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "  #\tkey\tvalue")
	for i, p := range pairs {
		fmt.Fprintf(tw, "  %d\t%q\t%q\n", i+1, p.Key, p.Value)
	}
	tw.Flush()
	fmt.Fprintf(out, "canonical: %q\n\n", query.Format(pairs))
}
