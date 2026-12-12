package query

import (
	"errors"
	"slices"
	"testing"
)

func FuzzParse(f *testing.F) {
	for _, seed := range []string{"a=1&b=2", "name=go%26fun", "k=v%3Dw", "flag", "x=%41%42", ""} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		pairs, err := Parse(s)
		if err != nil {
			if !errors.Is(err, ErrEmptyKey) && !errors.Is(err, ErrBadEscape) {
				t.Fatalf("Parse(%q) returned an untyped error: %v", s, err)
			}
			return
		}
		canonical := Format(pairs)
		again, err := Parse(canonical)
		if err != nil {
			t.Fatalf("Parse(Format(Parse(%q))) = %v, Format must always produce parsable text", s, err)
		}
		if !slices.Equal(pairs, again) {
			t.Fatalf("round trip changed the pairs: %q gave %q then %q", s, pairs, again)
		}
		if got := Format(again); got != canonical {
			t.Fatalf("Format is not stable: %q then %q", canonical, got)
		}
	})
}
