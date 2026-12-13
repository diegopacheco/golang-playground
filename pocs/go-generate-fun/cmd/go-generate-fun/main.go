package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/diegopacheco/golang-playground/pocs/go-generate-fun/internal/customer"
	"github.com/diegopacheco/golang-playground/pocs/go-generate-fun/internal/order"
)

func main() {
	var c customer.Customer
	flag.StringVar(&c.Name, "name", "Ada Lovelace", "customer name")
	flag.StringVar(&c.Email, "email", "ada@mail.test", "customer email")
	flag.IntVar(&c.Age, "age", 36, "customer age")
	flag.Parse()

	if err := run(os.Stdout, c); err != nil {
		fmt.Fprintf(os.Stderr, "go-generate-fun: %v\n", err)
		os.Exit(1)
	}
}

func run(out io.Writer, c customer.Customer) error {
	fmt.Fprintln(out, "order statuses (String() from stringer):")
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for _, s := range order.All() {
		fmt.Fprintf(tw, "  %d\t%s\tnext: %s\n", int(s), s, names(s.Next()))
	}
	if err := tw.Flush(); err != nil {
		return fmt.Errorf("write table: %w", err)
	}

	fmt.Fprintf(out, "\ncustomer (Validate() from cmd/gen): name=%q email=%q age=%d\n", c.Name, c.Email, c.Age)
	err := c.Validate()
	if err == nil {
		fmt.Fprintln(out, "  valid")
		return nil
	}
	for _, line := range strings.Split(err.Error(), "\n") {
		fmt.Fprintf(out, "  %s\n", line)
	}
	return nil
}

func names(ss []order.Status) string {
	if len(ss) == 0 {
		return "-"
	}
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = s.String()
	}
	return strings.Join(out, ", ")
}
