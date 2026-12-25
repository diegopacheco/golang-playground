package render

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"testing"

	"github.com/diegopacheco/golang-playground/pocs/sync-pool-fun/internal/bufpool"
	"github.com/diegopacheco/golang-playground/pocs/sync-pool-fun/internal/record"
)

func TestPooledOutputIsIdenticalToPlain(t *testing.T) {
	tests := []struct {
		name string
		recs []record.Record
	}{
		{"regular records", record.Generate(2000, 0, 0)},
		{"records where some buffers get dropped as oversized", record.Generate(2000, 100, 1<<17)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var plain, pooled bytes.Buffer
			if err := Plain(&plain, tt.recs); err != nil {
				t.Fatal(err)
			}
			if err := Pooled(&pooled, tt.recs, bufpool.New(64<<10)); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(plain.Bytes(), pooled.Bytes()) {
				t.Fatal("pooled output differs from plain, a reused buffer leaked old bytes")
			}
		})
	}
}

func TestEveryLineIsValidJSON(t *testing.T) {
	var out bytes.Buffer
	if err := Pooled(&out, record.Generate(500, 0, 0), bufpool.New(64<<10)); err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(&out)
	lines := 0
	for sc.Scan() {
		lines++
		var v struct {
			ID   int      `json:"id"`
			Note string   `json:"note"`
			Tags []string `json:"tags"`
		}
		if err := json.Unmarshal(sc.Bytes(), &v); err != nil || v.ID != lines-1 || v.Note != "regular \"quoted\" note" {
			t.Fatalf("line %d: %v %+v %s", lines, err, v, sc.Bytes())
		}
	}
	if lines != 500 {
		t.Fatalf("lines = %d", lines)
	}
}

func TestPooledAllocatesLessThanPlain(t *testing.T) {
	recs := record.Generate(200, 0, 0)
	pool := bufpool.New(64 << 10)
	plain := testing.AllocsPerRun(20, func() { Plain(io.Discard, recs) })
	pooled := testing.AllocsPerRun(20, func() { Pooled(io.Discard, recs, pool) })
	if plain < float64(len(recs)) {
		t.Fatalf("plain made %.0f allocs for %d records, want at least one buffer per record", plain, len(recs))
	}
	if pooled*2 > plain {
		t.Fatalf("pooled %.0f allocs vs plain %.0f, reusing buffers must at least halve allocations even when -race drops pooled items", pooled, plain)
	}
}

func TestWriteErrorStopsRendering(t *testing.T) {
	recs := record.Generate(10, 0, 0)
	for name, render := range map[string]func(io.Writer) error{
		"plain":  func(w io.Writer) error { return Plain(w, recs) },
		"pooled": func(w io.Writer) error { return Pooled(w, recs, bufpool.New(64<<10)) },
	} {
		t.Run(name, func(t *testing.T) {
			w := &failWriter{after: 3}
			if err := render(w); err == nil || w.calls != 4 {
				t.Fatalf("err = %v after %d writes, want the 4th write error returned right away", err, w.calls)
			}
		})
	}
}

type failWriter struct {
	after int
	calls int
}

func (f *failWriter) Write(p []byte) (int, error) {
	f.calls++
	if f.calls > f.after {
		return 0, io.ErrShortWrite
	}
	return len(p), nil
}

func BenchmarkRender(b *testing.B) {
	recs := record.Generate(1000, 0, 0)
	b.Run("plain", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if err := Plain(io.Discard, recs); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("pooled", func(b *testing.B) {
		b.ReportAllocs()
		pool := bufpool.New(64 << 10)
		for b.Loop() {
			if err := Pooled(io.Discard, recs, pool); err != nil {
				b.Fatal(err)
			}
		}
	})
}
