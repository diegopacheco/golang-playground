package words

import (
	"slices"
	"testing"
)

func TestSplitNormalizesSoTheSameWordIsCountedOnce(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"case is folded so Go and go are one word", "Go go GO", []string{"go", "go", "go"}},
		{"punctuation and digits never become part of a word", "ctx, done! 42 times.", []string{"ctx", "done", "times"}},
		{"empty text yields nothing", "  \n\t ", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := slices.Collect(Split(tt.in)); !slices.Equal(got, tt.want) {
				t.Fatalf("Split(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestSplitStopsWhenTheConsumerStops(t *testing.T) {
	var got []string
	for w := range Split("one two three four") {
		got = append(got, w)
		if len(got) == 2 {
			break
		}
	}
	if !slices.Equal(got, []string{"one", "two"}) {
		t.Fatalf("got %q, the iterator must honor break", got)
	}
}

func TestScoreSumsLetterPositions(t *testing.T) {
	tests := []struct {
		word string
		want int
	}{
		{"a", 1},
		{"abc", 6},
		{"go", 22},
		{"", 0},
	}
	for _, tt := range tests {
		if got := Score(tt.word); got != tt.want {
			t.Errorf("Score(%q) = %d, want %d", tt.word, got, tt.want)
		}
	}
}
