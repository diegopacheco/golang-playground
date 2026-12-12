package query

import (
	"errors"
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []Pair
	}{
		{"pairs keep their order because duplicates are allowed", "b=2&a=1&b=3", []Pair{{"b", "2"}, {"a", "1"}, {"b", "3"}}},
		{"a key with no equals sign has an empty value", "flag", []Pair{{"flag", ""}}},
		{"only the first equals sign splits, the rest belongs to the value", "expr=a=b", []Pair{{"expr", "a=b"}}},
		{"escapes decode in keys and values, any hex case", "a%26b=x%3dy%25", []Pair{{"a&b", "x=y%"}}},
		{"empty input is no pairs, not an error", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("Parse(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestParseRejectsInvalidInputWithATypedError(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want error
	}{
		{"a percent at the very end is the fuzzer crasher, it used to panic", "0%", ErrBadEscape},
		{"a percent with one hex digit is cut short", "k=%4", ErrBadEscape},
		{"a percent followed by non hex is not an escape", "k=%zz", ErrBadEscape},
		{"an empty pair between two ampersands has no key", "a=1&&b=2", ErrEmptyKey},
		{"a value without a key cannot be looked up", "=v", ErrEmptyKey},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Parse(tt.in); !errors.Is(err, tt.want) {
				t.Fatalf("Parse(%q) error = %v, want %v", tt.in, err, tt.want)
			}
		})
	}
}

func TestFormatEscapesOnlyTheBytesThatWouldChangeTheMeaning(t *testing.T) {
	got := Format([]Pair{{"q", "go&fun=100%"}, {"path", "/a b"}})
	want := "q=go%26fun%3D100%25&path=/a b"
	if got != want {
		t.Fatalf("Format = %q, want %q", got, want)
	}
}
