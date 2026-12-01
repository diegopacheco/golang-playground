package report

import (
	"errors"
	"strings"
	"testing"
)

const sample = `goos: darwin
BenchmarkMaps/hit/int64/1024/swiss-10   	 1000	  10.00 ns/op	  10.00 ns/key
BenchmarkMaps/hit/int64/1024/oamap-10   	 1000	  8.00 ns/op	  8.00 ns/key
BenchmarkMaps/hit/int64/1024/sorted-10  	 1000	  40.00 ns/op	  40.00 ns/key
BenchmarkMaps/insert/string/1048576/swiss	 3	  9 ns/op	  95.50 ns/key
PASS
`

func TestParseReadsNsPerKeySoTableUsesTheNormalizedMetric(t *testing.T) {
	got, err := Parse(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	want := []Result{
		{"hit", "int64", 1024, "swiss", 10},
		{"hit", "int64", 1024, "oamap", 8},
		{"hit", "int64", 1024, "sorted", 40},
		{"insert", "string", 1048576, "swiss", 95.5},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d results, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("result %d=%+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestParseRejectsBrokenLinesSoBadDataIsNeverSummarized(t *testing.T) {
	tests := []struct {
		name string
		line string
	}{
		{"missing ns/key metric", "BenchmarkMaps/hit/int64/8/swiss-10 100 5 ns/op"},
		{"size is not a number", "BenchmarkMaps/hit/int64/big/swiss-10 100 5 ns/op 5 ns/key"},
		{"wrong name depth", "BenchmarkMaps/hit/int64-10 100 5 ns/op 5 ns/key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tt.line))
			if !errors.Is(err, ErrMalformed) {
				t.Fatalf("err=%v, want ErrMalformed", err)
			}
		})
	}
}

func TestRenderPicksLowestAsBestSoWinnerColumnIsTrustworthy(t *testing.T) {
	rs, err := Parse(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	if err := Render(&b, rs); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(b.String(), "\n")
	hit := strings.Fields(lines[1])
	if hit[6] != "oamap" || hit[7] != "1.25x" {
		t.Fatalf("hit row=%v, want best oamap and swiss/oamap 1.25x", hit)
	}
	ins := strings.Fields(lines[2])
	if ins[2] != "1M" || ins[4] != "-" || ins[6] != "swiss" {
		t.Fatalf("insert row=%v, want 1M size, missing oamap, best swiss", ins)
	}
}

func TestHumanSizeOnlyAbbreviatesExactPowersSoSizesStayExact(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{
		{8, "8"},
		{1024, "1K"},
		{65536, "64K"},
		{1048576, "1M"},
		{1000, "1000"},
	}
	for _, tt := range tests {
		if got := HumanSize(tt.n); got != tt.want {
			t.Fatalf("HumanSize(%d)=%q, want %q", tt.n, got, tt.want)
		}
	}
}
