package main

import (
	"bytes"
	"errors"
	"flag"
	"path/filepath"
	"testing"

	"github.com/diegopacheco/golang-playground/pocs/golden-files-fun/internal/golden"
	"github.com/diegopacheco/golang-playground/pocs/golden-files-fun/internal/render"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata with the current output")

func TestReportMatchesGoldenFile(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		format string
		ext    string
	}{
		{"text table ranks rows by revenue and totals them", "sales", "text", "txt"},
		{"markdown escapes pipes so the table keeps 5 columns", "sales", "md", "md"},
		{"text with one row still prints the total line", "single", "text", "txt"},
		{"markdown with one row", "single", "md", "md"},
		{"text with no rows prints headers and a zero total", "empty", "text", "txt"},
		{"markdown with no rows prints headers and a zero total", "empty", "md", "md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			cfg := config{in: filepath.Join("testdata", tt.input+".json"), format: tt.format}
			if err := run(&out, cfg); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join("testdata", tt.input+"."+tt.ext+".golden")
			if err := golden.Compare(path, out.Bytes(), *update); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestUnknownFormatIsRejectedBeforeReadingInput(t *testing.T) {
	err := run(&bytes.Buffer{}, config{in: "testdata/missing.json", format: "html"})
	if !errors.Is(err, render.ErrUnknownFormat) {
		t.Fatalf("err = %v, want ErrUnknownFormat", err)
	}
}
