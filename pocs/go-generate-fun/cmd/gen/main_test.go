package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunWritesValidateCodeFromTheSpec(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join(dir, "item.spec")
	out := filepath.Join(dir, "item_gen.go")
	if err := os.WriteFile(specPath, []byte("type Item\n  SKU string required\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run(specPath, out, "item"); err != nil {
		t.Fatal(err)
	}
	code, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"package item", "func (v Item) Validate() error", "SKU is required"} {
		if !strings.Contains(string(code), want) {
			t.Errorf("generated file misses %q", want)
		}
	}
}

func TestRunFailsWithoutWritingOnABadSpec(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join(dir, "bad.spec")
	out := filepath.Join(dir, "bad_gen.go")
	if err := os.WriteFile(specPath, []byte("type Item\n  SKU float\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run(specPath, out, "item"); err == nil {
		t.Fatal("want an error for an unknown kind")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("a bad spec must not leave a generated file behind")
	}
}

func TestRunRequiresEveryFlag(t *testing.T) {
	if err := run("", "out.go", "p"); err == nil {
		t.Fatal("want an error without -spec")
	}
}
