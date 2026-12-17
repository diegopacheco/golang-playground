package pipeline

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/io-streaming-fun/internal/csvgen"
	"github.com/diegopacheco/golang-playground/pocs/io-streaming-fun/internal/memwatch"
	"github.com/diegopacheco/golang-playground/pocs/io-streaming-fun/internal/rowxform"
)

func generated(rows int) io.ReadCloser {
	return Produce(func(w io.Writer) error { return csvgen.Write(w, rows, 42) })
}

func compressTo(t *testing.T, rows int) (string, Summary) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "out.csv.gz")
	src := generated(rows)
	defer src.Close()
	sum, err := Compress(src, path)
	if err != nil {
		t.Fatal(err)
	}
	return path, sum
}

func TestRoundTripGivesBackTheTransformedRows(t *testing.T) {
	path, sum := compressTo(t, 5000)
	var raw, want bytes.Buffer
	if err := csvgen.Write(&raw, 5000, 42); err != nil {
		t.Fatal(err)
	}
	if _, err := rowxform.Copy(&want, &raw); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want.Bytes()) {
		t.Fatal("decompressed file differs from the in-memory transform: the streaming path lost or changed bytes")
	}
	if sum.Rows != 5000 || sum.PlainBytes != int64(want.Len()) || sum.GzipBytes >= sum.PlainBytes {
		t.Fatalf("summary %+v, want 5000 rows, %d plain bytes and a smaller gzip", sum, want.Len())
	}
}

func TestVerifyHashCatchesAnyChange(t *testing.T) {
	tests := []struct {
		name   string
		tamper func(t *testing.T, path string)
		want   error
	}{
		{"untouched file matches the hash taken while writing", func(*testing.T, string) {}, nil},
		{"other content with valid gzip fails the hash", func(t *testing.T, path string) {
			f, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			gz := gzip.NewWriter(f)
			if _, err := io.WriteString(gz, "id,customer,country,amount_usd\n1,eve,BR,0.01\n"); err != nil {
				t.Fatal(err)
			}
			if err := gz.Close(); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
		}, ErrMismatch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, sum := compressTo(t, 2000)
			tt.tamper(t, path)
			got, err := Verify(path, sum)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Verify err = %v, want %v", err, tt.want)
			}
			if tt.want == nil && got.SHA256 != sum.SHA256 {
				t.Fatalf("hash %s, want %s", got.SHA256, sum.SHA256)
			}
		})
	}
}

func TestVerifyFailsOnCorruptGzip(t *testing.T) {
	path, sum := compressTo(t, 2000)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)/2] ^= 0xff
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(path, sum); err == nil {
		t.Fatal("flipped byte in the compressed file must fail the read back")
	}
}

func TestProducerErrorPropagatesThroughThePipe(t *testing.T) {
	errSource := errors.New("source database went away")
	src := Produce(func(w io.Writer) error {
		if _, err := io.WriteString(w, "id,customer,country,amount_cents\n1,ana,br,100\n"); err != nil {
			return err
		}
		return errSource
	})
	defer src.Close()
	_, err := Compress(src, filepath.Join(t.TempDir(), "out.csv.gz"))
	if !errors.Is(err, errSource) {
		t.Fatalf("got %v, want the producer error: a half written file must never look like a clean EOF", err)
	}
}

func TestClosingTheReaderStopsTheProducer(t *testing.T) {
	stopped := make(chan error, 1)
	src := Produce(func(w io.Writer) error {
		err := csvgen.Write(w, 10_000_000, 1)
		stopped <- err
		return err
	})
	if _, err := io.CopyN(io.Discard, src, 1024); err != nil {
		t.Fatal(err)
	}
	src.Close()
	select {
	case err := <-stopped:
		if !errors.Is(err, io.ErrClosedPipe) {
			t.Fatalf("producer ended with %v, want io.ErrClosedPipe", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("producer goroutine leaked after the consumer closed the pipe")
	}
}

func TestMemoryStaysFlatWhileStreaming(t *testing.T) {
	stop := memwatch.Start(time.Millisecond)
	_, sum := compressTo(t, 500_000)
	s := stop()
	if s.PeakHeap > 12<<20 {
		t.Fatalf("peak heap %d MiB while streaming %d MiB: something buffers the whole file", s.PeakHeap>>20, sum.PlainBytes>>20)
	}
	t.Logf("peak heap %.1f MiB for %.1f MiB of csv", float64(s.PeakHeap)/(1<<20), float64(sum.PlainBytes)/(1<<20))
}
