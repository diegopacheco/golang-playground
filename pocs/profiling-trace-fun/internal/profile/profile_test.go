package profile

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var sink []string

func TestStartWritesEveryRequestedFile(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		CPU:   filepath.Join(dir, "nested", "cpu.pprof"),
		Mem:   filepath.Join(dir, "mem.pprof"),
		Trace: filepath.Join(dir, "trace.out"),
	}
	stop, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 20000 {
		sink = append(sink, strings.Repeat("x", i%64))
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, path string
		magic      []byte
	}{
		{"cpu profile is gzipped pprof", cfg.CPU, []byte{0x1f, 0x8b}},
		{"allocs profile is gzipped pprof", cfg.Mem, []byte{0x1f, 0x8b}},
		{"trace has the go trace header", cfg.Trace, []byte("go 1.")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, err := os.ReadFile(tt.path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(b, tt.magic) {
				t.Fatalf("%s starts with %q, want %q", tt.path, b[:min(len(b), 8)], tt.magic)
			}
		})
	}
}

func TestStartFailureStopsWhatAlreadyStarted(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Start(Config{CPU: filepath.Join(dir, "cpu.pprof"), Trace: filepath.Join(blocker, "trace.out")})
	if err == nil {
		t.Fatal("want an error when the trace path is under a file")
	}
	stop, err := Start(Config{CPU: filepath.Join(dir, "cpu2.pprof")})
	if err != nil {
		t.Fatalf("cpu profiling still running after a failed Start: %v", err)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

func TestStartWithNothingRequestedIsANoOp(t *testing.T) {
	stop, err := Start(Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}
