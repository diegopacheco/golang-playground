package entries

import (
	"bytes"
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/diegopacheco/golang-playground/pocs/unique-fun/internal/logsynth"
	"github.com/diegopacheco/golang-playground/pocs/unique-fun/internal/measure"
)

func synthetic(t testing.TB, n int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := logsynth.Write(&buf, n, 42); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestBothRepresentationsAnswerTheSameQuery(t *testing.T) {
	raw := synthetic(t, 20000)
	plain, err := ParsePlain(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	interned, err := ParseInterned(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	for i := range plain {
		if interned[i].Host.Value() != plain[i].Host || interned[i].Level.Value() != plain[i].Level {
			t.Fatalf("entry %d differs: %+v vs %s %s", i, plain[i], interned[i].Host.Value(), interned[i].Level.Value())
		}
	}
	for _, host := range logsynth.Hosts() {
		want := Plain{Host: host, Level: "WARN"}
		if p, h := CountPlain(plain, want), CountInterned(interned, Intern(want)); p != h || p == 0 {
			t.Fatalf("host %s: plain=%d interned=%d, interning must never change query results", host, p, h)
		}
	}
}

func TestEqualTextGivesEqualHandlesAcrossSeparateAllocations(t *testing.T) {
	a := strings.Repeat("node-", 3)
	b := strings.Clone(a)
	if Intern(Plain{Host: a, Level: "INFO"}) != Intern(Plain{Host: b, Level: "INFO"}) {
		t.Fatal("handles from distinct copies of the same text must be equal, otherwise pointer compare is wrong")
	}
	if Intern(Plain{Host: a, Level: "INFO"}) == Intern(Plain{Host: a, Level: "WARN"}) {
		t.Fatal("different levels must give different handles")
	}
}

func TestMalformedLinesAreRejectedWithTheirLineNumber(t *testing.T) {
	tests := []struct {
		name  string
		input string
		line  string
	}{
		{"missing level means the entry cannot be indexed", "hostA INFO ok\nhostB\n", "line 2"},
		{"leading space means an empty host", " INFO ok\n", "line 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, parse := range []func() error{
				func() error { _, err := ParsePlain(strings.NewReader(tt.input)); return err },
				func() error { _, err := ParseInterned(strings.NewReader(tt.input)); return err },
			} {
				err := parse()
				if !errors.Is(err, ErrMalformed) || !strings.Contains(err.Error(), tt.line) {
					t.Fatalf("got %v, want ErrMalformed at %s", err, tt.line)
				}
			}
		})
	}
}

func TestInterningRetainsFarLessHeapThanPlainStrings(t *testing.T) {
	raw := synthetic(t, 100000)
	plain, plainUsage, err := measure.Heap(func() ([]Plain, error) { return ParsePlain(bytes.NewReader(raw)) })
	if err != nil {
		t.Fatal(err)
	}
	interned, internedUsage, err := measure.Heap(func() ([]Interned, error) { return ParseInterned(bytes.NewReader(raw)) })
	if err != nil {
		t.Fatal(err)
	}
	runtime.KeepAlive(raw)
	if len(plain) != len(interned) {
		t.Fatalf("len mismatch %d vs %d", len(plain), len(interned))
	}
	if internedUsage.HeapBytes*2 > plainUsage.HeapBytes {
		t.Fatalf("interned retained %d bytes, plain %d; interning repeated hosts must at least halve memory", internedUsage.HeapBytes, plainUsage.HeapBytes)
	}
	if plainUsage.Allocs < uint64(len(plain)) {
		t.Fatalf("plain made %d allocs for %d entries; each parsed string should be its own allocation", plainUsage.Allocs, len(plain))
	}
}

func BenchmarkParse(b *testing.B) {
	raw := synthetic(b, 10000)
	b.Run("string", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := ParsePlain(bytes.NewReader(raw)); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("unique", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := ParseInterned(bytes.NewReader(raw)); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkCompare(b *testing.B) {
	raw := synthetic(b, 100000)
	plain, err := ParsePlain(bytes.NewReader(raw))
	if err != nil {
		b.Fatal(err)
	}
	interned, err := ParseInterned(bytes.NewReader(raw))
	if err != nil {
		b.Fatal(err)
	}
	want := Plain{Host: logsynth.Hosts()[6], Level: "ERROR"}
	handle := Intern(want)
	b.Run("string", func(b *testing.B) {
		for b.Loop() {
			CountPlain(plain, want)
		}
	})
	b.Run("unique", func(b *testing.B) {
		for b.Loop() {
			CountInterned(interned, handle)
		}
	})
}
