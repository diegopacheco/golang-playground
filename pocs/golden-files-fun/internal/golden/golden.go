package golden

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
)

var ErrMismatch = errors.New("output differs from golden file")

func Compare(path string, got []byte, update bool) error {
	if update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			return fmt.Errorf("update golden %s: %w", path, err)
		}
		return nil
	}
	want, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read golden %s (run go test -update to create it): %w", path, err)
	}
	if bytes.Equal(want, got) {
		return nil
	}
	return fmt.Errorf("%s: %w (run go test -update to accept)\n--- want\n+++ got\n%s", path, ErrMismatch, Diff(string(want), string(got)))
}

func Diff(want, got string) string {
	a, b := lines(want), lines(got)
	lcs := make([][]int, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var out strings.Builder
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			fmt.Fprintf(&out, "  %s\n", a[i])
			i++
			j++
		case i < len(a) && (j == len(b) || lcs[i+1][j] >= lcs[i][j+1]):
			fmt.Fprintf(&out, "- %s\n", a[i])
			i++
		default:
			fmt.Fprintf(&out, "+ %s\n", b[j])
			j++
		}
	}
	return out.String()
}

func lines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}
