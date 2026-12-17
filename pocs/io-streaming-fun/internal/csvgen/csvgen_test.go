package csvgen

import (
	"bytes"
	"encoding/csv"
	"errors"
	"slices"
	"testing"
)

type failingWriter struct{}

var errFull = errors.New("disk full")

func (failingWriter) Write([]byte) (int, error) { return 0, errFull }

func TestWriteIsReproducibleValidCSV(t *testing.T) {
	var a, b bytes.Buffer
	if err := Write(&a, 1000, 7); err != nil {
		t.Fatal(err)
	}
	if err := Write(&b, 1000, 7); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Fatal("same seed must give the same file so runs and hashes are comparable")
	}
	records, err := csv.NewReader(&a).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1001 || !slices.Equal(records[0], Header) {
		t.Fatalf("got %d records with header %v, want 1001 with %v", len(records), records[0], Header)
	}
}

func TestWriteReportsWriterFailure(t *testing.T) {
	if err := Write(failingWriter{}, 100000, 1); !errors.Is(err, errFull) {
		t.Fatalf("got %v, want wrapped %v so the pipe producer can forward it", err, errFull)
	}
}
