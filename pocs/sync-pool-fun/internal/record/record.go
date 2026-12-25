package record

import (
	"fmt"
	"strings"
)

type Record struct {
	ID     int
	Name   string
	Email  string
	Tags   []string
	Score  float64
	Active bool
	Note   string
}

var tags = []string{"go", "pool", "json", "cache", "gc"}

func Generate(n, bigEvery, bigSize int) []Record {
	big := strings.Repeat("x", bigSize)
	out := make([]Record, n)
	for i := range out {
		out[i] = Record{
			ID:     i,
			Name:   fmt.Sprintf("user %d", i),
			Email:  fmt.Sprintf("user%d@mail.test", i),
			Tags:   tags[:1+i%len(tags)],
			Score:  float64(i%1000) / 10,
			Active: i%2 == 0,
			Note:   "regular \"quoted\" note",
		}
		if bigEvery > 0 && i%bigEvery == bigEvery-1 {
			out[i].Note = big
		}
	}
	return out
}
