package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/diegopacheco/golang-playground/pocs/build-tags-fun/internal/edition"
)

func TestRunReportsTheCompiledEdition(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, config{projects: 7, home: "/home/someone"}); err != nil {
		t.Fatal(err)
	}
	plan := edition.Current()
	want := []string{
		"edition:  " + plan.Name,
		fmt.Sprintf("projects: 7 requested, %d allowed", plan.Allowed(7)),
		"config:   ~/",
	}
	for _, w := range want {
		if !strings.Contains(out.String(), w) {
			t.Errorf("output misses %q:\n%s", w, out.String())
		}
	}
	if strings.Contains(out.String(), "/home/someone") {
		t.Errorf("output leaks the home dir:\n%s", out.String())
	}
}

func TestRunRejectsNegativeProjects(t *testing.T) {
	if err := run(&bytes.Buffer{}, config{projects: -1}); err == nil {
		t.Fatal("want an error for -1 projects")
	}
}
