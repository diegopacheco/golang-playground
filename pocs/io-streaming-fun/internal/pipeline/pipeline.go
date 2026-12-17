package pipeline

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/diegopacheco/golang-playground/pocs/io-streaming-fun/internal/rowxform"
)

var ErrMismatch = errors.New("read back does not match what was written")

type Summary struct {
	Rows       int
	PlainBytes int64
	GzipBytes  int64
	SHA256     string
}

type Counter struct {
	N int64
}

func (c *Counter) Write(p []byte) (int, error) {
	c.N += int64(len(p))
	return len(p), nil
}

func Produce(write func(io.Writer) error) io.ReadCloser {
	pr, pw := io.Pipe()
	go func() {
		pw.CloseWithError(write(pw))
	}()
	return pr
}

func Compress(src io.Reader, path string) (Summary, error) {
	f, err := os.Create(path)
	if err != nil {
		return Summary{}, fmt.Errorf("create %s: %w", path, err)
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	hash := sha256.New()
	var plain Counter
	rows, err := rowxform.Copy(io.MultiWriter(gz, hash, &plain), src)
	if err != nil {
		return Summary{}, fmt.Errorf("transform: %w", err)
	}
	if err := gz.Close(); err != nil {
		return Summary{}, fmt.Errorf("close gzip: %w", err)
	}
	if err := f.Close(); err != nil {
		return Summary{}, fmt.Errorf("close %s: %w", path, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return Summary{}, fmt.Errorf("stat %s: %w", path, err)
	}
	return Summary{Rows: rows, PlainBytes: plain.N, GzipBytes: info.Size(), SHA256: hex.EncodeToString(hash.Sum(nil))}, nil
}

func Verify(path string, want Summary) (Summary, error) {
	f, err := os.Open(path)
	if err != nil {
		return Summary{}, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return Summary{}, fmt.Errorf("gzip header: %w", err)
	}
	defer gz.Close()
	hash := sha256.New()
	var plain Counter
	r := csv.NewReader(io.TeeReader(gz, io.MultiWriter(hash, &plain)))
	r.ReuseRecord = true
	records := 0
	for {
		_, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Summary{}, fmt.Errorf("read back record %d: %w", records+1, err)
		}
		records++
	}
	got := Summary{Rows: records - 1, PlainBytes: plain.N, GzipBytes: want.GzipBytes, SHA256: hex.EncodeToString(hash.Sum(nil))}
	if got != want {
		return got, fmt.Errorf("got %+v, want %+v: %w", got, want, ErrMismatch)
	}
	return got, nil
}
