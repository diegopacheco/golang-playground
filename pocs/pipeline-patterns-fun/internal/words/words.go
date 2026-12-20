package words

import (
	"iter"
	"strings"
	"unicode"
)

func Split(text string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for f := range strings.FieldsFuncSeq(text, notLetter) {
			if !yield(strings.ToLower(f)) {
				return
			}
		}
	}
}

func Score(word string) int {
	s := 0
	for _, r := range word {
		if r >= 'a' && r <= 'z' {
			s += int(r-'a') + 1
		}
	}
	return s
}

func notLetter(r rune) bool {
	return !unicode.IsLetter(r)
}
