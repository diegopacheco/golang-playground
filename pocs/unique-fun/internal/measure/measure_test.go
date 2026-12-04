package measure

import (
	"errors"
	"testing"
	"time"
)

var sink [][]byte

func TestHeapCountsWhatTheBuildKeepsAlive(t *testing.T) {
	got, usage, err := Heap(func() ([][]byte, error) {
		out := make([][]byte, 1000)
		for i := range out {
			out[i] = make([]byte, 1024)
		}
		return out, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sink = got
	if usage.Allocs < 1000 {
		t.Fatalf("Allocs = %d, want at least 1000", usage.Allocs)
	}
	if usage.HeapBytes < 1000*1024 {
		t.Fatalf("HeapBytes = %d, want at least %d because the result is still referenced", usage.HeapBytes, 1000*1024)
	}
}

func TestHeapPassesBuildErrorsThrough(t *testing.T) {
	errBuild := errors.New("parse failed")
	_, _, err := Heap(func() (int, error) { return 0, errBuild })
	if !errors.Is(err, errBuild) {
		t.Fatalf("got %v, want %v", err, errBuild)
	}
}

func TestTimeAveragesOverRoundsAndKeepsTheResult(t *testing.T) {
	calls := 0
	avg, result := Time(4, func() int {
		calls++
		time.Sleep(2 * time.Millisecond)
		return calls * 10
	})
	if calls != 4 || result != 40 {
		t.Fatalf("calls=%d result=%d, want 4 and 40", calls, result)
	}
	if avg < 2*time.Millisecond || avg > 50*time.Millisecond {
		t.Fatalf("avg %s is not a per-round average", avg)
	}
}
