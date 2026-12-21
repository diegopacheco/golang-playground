package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestSlowAndFixedPrintTheSameReportAndTotals(t *testing.T) {
	lines := map[bool][]string{}
	for _, fixed := range []bool{false, true} {
		var out bytes.Buffer
		if err := run(&out, config{items: 3000, workers: 4, fixed: fixed}); err != nil {
			t.Fatal(err)
		}
		for _, l := range strings.Split(out.String(), "\n") {
			if strings.HasPrefix(l, "report:") || strings.HasPrefix(l, "totals:") {
				lines[fixed] = append(lines[fixed], l)
			}
		}
	}
	if len(lines[false]) != 2 || strings.Join(lines[false], "|") != strings.Join(lines[true], "|") {
		t.Fatalf("slow %q and fixed %q differ", lines[false], lines[true])
	}
}

func TestRunWritesProfilesWhenAsked(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	cfg := config{items: 500, workers: 2, fixed: true}
	cfg.prof.CPU = filepath.Join(dir, "cpu.pprof")
	if err := run(&out, cfg); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "cpu:     "+cfg.prof.CPU) {
		t.Fatalf("output does not name the cpu profile:\n%s", out.String())
	}
}

func TestRunRejectsBadFlags(t *testing.T) {
	for _, cfg := range []config{{items: -1, workers: 1}, {items: 10, workers: 0}} {
		if err := run(&bytes.Buffer{}, cfg); err == nil {
			t.Errorf("run(%+v) = nil, want an error", cfg)
		}
	}
}
