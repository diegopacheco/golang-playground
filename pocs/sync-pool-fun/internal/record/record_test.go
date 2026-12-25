package record

import "testing"

func TestGenerate(t *testing.T) {
	tests := []struct {
		name     string
		bigEvery int
		big      int
	}{
		{"one in 1000 is big so the oversized buffer path runs a known number of times", 1000, 3},
		{"bigEvery 0 turns big records off", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recs := Generate(3000, tt.bigEvery, 1<<17)
			big := 0
			for i, r := range recs {
				if r.ID != i || len(r.Tags) == 0 {
					t.Fatalf("record %d = %+v", i, r)
				}
				if len(r.Note) == 1<<17 {
					big++
				}
			}
			if big != tt.big {
				t.Fatalf("got %d big records, want %d", big, tt.big)
			}
		})
	}
}
