package scan

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/tui-git-dashboard/internal/git"
)

type fakeInspector struct {
	delay   time.Duration
	fail    map[string]error
	active  atomic.Int32
	peak    atomic.Int32
	mu      sync.Mutex
	visited []string
}

func (f *fakeInspector) Inspect(ctx context.Context, dir string) (git.Status, error) {
	n := f.active.Add(1)
	defer f.active.Add(-1)
	for {
		p := f.peak.Load()
		if n <= p || f.peak.CompareAndSwap(p, n) {
			break
		}
	}
	f.mu.Lock()
	f.visited = append(f.visited, dir)
	f.mu.Unlock()
	select {
	case <-time.After(f.delay):
	case <-ctx.Done():
		return git.Status{}, ctx.Err()
	}
	if err := f.fail[filepath.Base(dir)]; err != nil {
		return git.Status{}, err
	}
	return git.Status{Branch: "main-" + filepath.Base(dir)}, nil
}

func paths(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("repo-%02d", i)
	}
	return out
}

func TestScanKeepsInputOrderSoTheTableIsStableBetweenRefreshes(t *testing.T) {
	insp := &fakeInspector{delay: time.Millisecond}
	in := paths(20)
	got, err := Scan(context.Background(), insp, "root", in, 4)
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range got {
		if r.Path != in[i] || r.Status.Branch != "main-"+in[i] {
			t.Fatalf("row %d = %+v, want path %s", i, r, in[i])
		}
	}
}

func TestScanWorkerBound(t *testing.T) {
	tests := []struct {
		name     string
		workers  int
		repos    int
		wantPeak int32
	}{
		{"never more git processes than workers so big folders do not fork bomb", 3, 30, 3},
		{"workers are capped by the repo count", 8, 2, 2},
		{"a zero worker setting still scans sequentially instead of hanging", 0, 5, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			insp := &fakeInspector{delay: 5 * time.Millisecond}
			if _, err := Scan(context.Background(), insp, "root", paths(tt.repos), tt.workers); err != nil {
				t.Fatal(err)
			}
			if got := insp.peak.Load(); got != tt.wantPeak {
				t.Fatalf("peak concurrency = %d, want %d", got, tt.wantPeak)
			}
		})
	}
}

func TestScanRecordsPerRepoErrorsWithoutDroppingTheOthers(t *testing.T) {
	broken := errors.New("broken repo")
	insp := &fakeInspector{fail: map[string]error{"repo-01": broken}}
	got, err := Scan(context.Background(), insp, "root", paths(3), 2)
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(got[1].Err, broken) || got[0].Err != nil || got[2].Err != nil {
		t.Fatalf("errors = %v %v %v", got[0].Err, got[1].Err, got[2].Err)
	}
}

func TestScanStopsFeedingWorkWhenCancelled(t *testing.T) {
	insp := &fakeInspector{delay: time.Hour}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := Scan(ctx, insp, "root", paths(50), 2)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context.DeadlineExceeded", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("scan did not return promptly after cancel")
	}
	insp.mu.Lock()
	defer insp.mu.Unlock()
	if len(insp.visited) > 2 {
		t.Fatalf("visited %d repos after cancel, want at most the 2 in flight", len(insp.visited))
	}
}
