package scan

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/diegopacheco/golang-playground/pocs/tui-git-dashboard/internal/git"
)

type Inspector interface {
	Inspect(ctx context.Context, dir string) (git.Status, error)
}

type Repo struct {
	Path   string
	Status git.Status
	Err    error
}

func Scan(ctx context.Context, insp Inspector, root string, paths []string, workers int) ([]Repo, error) {
	workers = max(1, min(workers, len(paths)))
	repos := make([]Repo, len(paths))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := range jobs {
				if ctx.Err() != nil {
					continue
				}
				st, err := insp.Inspect(ctx, filepath.Join(root, paths[i]))
				repos[i] = Repo{Path: paths[i], Status: st, Err: err}
			}
		})
	}
feed:
	for i := range paths {
		select {
		case jobs <- i:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("scan cancelled: %w", err)
	}
	return repos, nil
}
