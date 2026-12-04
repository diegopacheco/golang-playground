package logsynth

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
)

type failingWriter struct{}

var errFull = errors.New("disk full")

func (failingWriter) Write([]byte) (int, error) { return 0, errFull }

func TestWriteProducesAReproducibleLowCardinalityLog(t *testing.T) {
	var a, b bytes.Buffer
	if err := Write(&a, 5000, 7); err != nil {
		t.Fatal(err)
	}
	if err := Write(&b, 5000, 7); err != nil {
		t.Fatal(err)
	}
	if a.String() != b.String() {
		t.Fatal("same seed must give the same log so benchmark runs are comparable")
	}
	lines := strings.Split(strings.TrimSuffix(a.String(), "\n"), "\n")
	if len(lines) != 5000 {
		t.Fatalf("got %d lines, want 5000", len(lines))
	}
	seenHosts := map[string]bool{}
	for _, l := range lines {
		f := strings.Fields(l)
		if !slices.Contains(hosts, f[0]) || !slices.Contains(levels, f[1]) {
			t.Fatalf("line %q uses a host or level outside the small fixed set that makes interning pay off", l)
		}
		seenHosts[f[0]] = true
	}
	if len(seenHosts) != len(hosts) {
		t.Fatalf("saw %d hosts, want all %d so every handle is exercised", len(seenHosts), len(hosts))
	}
}

func TestWriteReportsWriterFailure(t *testing.T) {
	if err := Write(failingWriter{}, 100000, 1); !errors.Is(err, errFull) {
		t.Fatalf("got %v, want wrapped %v", err, errFull)
	}
}

func TestHostsReturnsACopySoCallersCannotCorruptTheGenerator(t *testing.T) {
	h := Hosts()
	h[0] = "evil"
	if Hosts()[0] == "evil" {
		t.Fatal("mutating the returned slice changed the generator hosts")
	}
}
