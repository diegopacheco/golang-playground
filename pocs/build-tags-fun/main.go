package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/diegopacheco/golang-playground/pocs/build-tags-fun/internal/edition"
	"github.com/diegopacheco/golang-playground/pocs/build-tags-fun/internal/platform"
)

type config struct {
	projects int
	home     string
}

func main() {
	var cfg config
	flag.IntVar(&cfg.projects, "projects", 5, "projects to try to create")
	flag.Parse()

	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "build-tags-fun: home dir: %v\n", err)
		os.Exit(1)
	}
	cfg.home = home

	if err := run(os.Stdout, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "build-tags-fun: %v\n", err)
		os.Exit(1)
	}
}

func run(out io.Writer, cfg config) error {
	if cfg.projects < 0 {
		return fmt.Errorf("projects must be zero or more, got %d", cfg.projects)
	}
	plan := edition.Current()
	dir := "~" + strings.TrimPrefix(platform.ConfigDir(cfg.home), cfg.home)

	fmt.Fprintf(out, "platform: %s (%s/%s)\n", platform.Name(), runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(out, "config:   %s\n", dir)
	fmt.Fprintf(out, "edition:  %s\n", plan.Name)
	fmt.Fprintf(out, "features: %s\n", strings.Join(plan.Features, ", "))
	fmt.Fprintf(out, "projects: %d requested, %d allowed\n", cfg.projects, plan.Allowed(cfg.projects))
	return nil
}
