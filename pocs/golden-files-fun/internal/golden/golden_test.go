package golden

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiffMarksOnlyTheChangedLines(t *testing.T) {
	got := Diff("a\nb\nc", "a\nB\nc")
	want := "  a\n- b\n+ B\n  c\n"
	if got != want {
		t.Fatalf("Diff =\n%s\nwant\n%s", got, want)
	}
}

func TestUpdateWritesTheFileThatTheNextRunComparesAgainst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.golden")
	if err := Compare(path, []byte("v1\n"), false); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing golden: err = %v, want a not exist error", err)
	}
	if err := Compare(path, []byte("v1\n"), true); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "v1\n" {
		t.Fatalf("golden file holds %q after update, want v1", b)
	}
	if err := Compare(path, []byte("v1\n"), false); err != nil {
		t.Fatalf("same output must match the updated golden: %v", err)
	}
	err := Compare(path, []byte("v2\n"), false)
	if !errors.Is(err, ErrMismatch) {
		t.Fatalf("err = %v, want ErrMismatch", err)
	}
	if !strings.Contains(err.Error(), "- v1") || !strings.Contains(err.Error(), "+ v2") {
		t.Fatalf("mismatch message has no readable diff:\n%v", err)
	}
}
