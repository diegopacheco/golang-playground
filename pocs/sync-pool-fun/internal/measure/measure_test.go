package measure

import (
	"errors"
	"testing"
)

var sink [][]byte

func TestRunCountsAllocationsAndBytes(t *testing.T) {
	u, err := Run(func() error {
		sink = make([][]byte, 1000)
		for i := range sink {
			sink[i] = make([]byte, 1024)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if u.Allocs < 1000 || u.Bytes < 1000*1024 {
		t.Fatalf("usage = %+v, want at least 1000 allocs and 1 MiB", u)
	}
}

func TestRunPassesErrorsThrough(t *testing.T) {
	errRender := errors.New("render failed")
	if _, err := Run(func() error { return errRender }); !errors.Is(err, errRender) {
		t.Fatalf("err = %v", err)
	}
}
