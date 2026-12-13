package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/diegopacheco/golang-playground/pocs/go-generate-fun/internal/codegen"
	"github.com/diegopacheco/golang-playground/pocs/go-generate-fun/internal/spec"
)

func main() {
	specPath := flag.String("spec", "", "spec file to read")
	out := flag.String("out", "", "Go file to write")
	pkg := flag.String("pkg", "", "package name of the generated file")
	flag.Parse()

	if err := run(*specPath, *out, *pkg); err != nil {
		fmt.Fprintf(os.Stderr, "gen: %v\n", err)
		os.Exit(1)
	}
}

func run(specPath, out, pkg string) error {
	if specPath == "" || out == "" || pkg == "" {
		return fmt.Errorf("-spec, -out and -pkg are required")
	}
	f, err := os.Open(specPath)
	if err != nil {
		return fmt.Errorf("open spec: %w", err)
	}
	defer f.Close()
	types, err := spec.Parse(f)
	if err != nil {
		return fmt.Errorf("parse %s: %w", specPath, err)
	}
	code, err := codegen.Render(pkg, filepath.Base(specPath), types)
	if err != nil {
		return fmt.Errorf("render %s: %w", specPath, err)
	}
	if err := os.WriteFile(out, code, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", out, err)
	}
	return nil
}
