package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/wazero-fun/internal/guest"
	"github.com/diegopacheco/golang-playground/pocs/wazero-fun/internal/host"
	"github.com/diegopacheco/golang-playground/pocs/wazero-fun/internal/startup"
)

func main() {
	name := flag.String("name", "gopher", "name passed to the guest greet function")
	runs := flag.Int("runs", 5, "startup measurements per engine, the median is printed")
	calls := flag.Int("calls", 100000, "calls to add per measurement")
	flag.Parse()

	if err := run(context.Background(), *name, *runs, *calls); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, name string, runs, calls int) error {
	fmt.Printf("== Guest module: %d bytes, built with GOOS=wasip1 GOARCH=wasm\n", len(guest.Wasm))
	m, err := host.Load(ctx, host.Compiler, guest.Wasm, os.Stdout)
	if err != nil {
		return err
	}
	defer m.Close(ctx)

	sum, err := m.Add(ctx, 5, 37)
	if err != nil {
		return err
	}
	fmt.Printf("add(5, 37) = %d\n", sum)
	greeting, err := m.Greet(ctx, name)
	if err != nil {
		return err
	}
	fmt.Printf("greet(%q) = %q\n", name, greeting)

	fmt.Printf("== Startup, median of %d runs, %d calls each\n", runs, calls)
	fmt.Printf("  %-22s %-12s %-14s %s\n", "module", "engine", "load", "per call")
	targets := []startup.Target{
		{Name: fmt.Sprintf("go guest (%d KiB)", len(guest.Wasm)>>10), Wasm: guest.Wasm, Function: "add"},
		{Name: fmt.Sprintf("rust sum (%d B)", len(guest.Sum)), Wasm: guest.Sum, Function: "sum"},
	}
	for _, target := range targets {
		for _, engine := range []host.Engine{host.Compiler, host.Interpreter} {
			report, err := startup.Measure(ctx, target, engine, runs, calls)
			if err != nil {
				return err
			}
			fmt.Printf("  %-22s %-12s %-14s %s\n", report.Target, report.Engine, report.Load.Round(time.Microsecond), report.PerCall)
		}
	}
	return nil
}
