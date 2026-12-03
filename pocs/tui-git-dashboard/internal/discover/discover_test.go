package discover

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func mkdirs(t *testing.T, root string, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRepos(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root,
		"alpha-service/.git",
		"alpha-service/vendored/.git",
		"team/billing-api/.git",
		"team/deep/a/b/c/.git",
		".cache/hidden-repo/.git",
		"notes",
	)
	if err := os.WriteFile(filepath.Join(root, "team", "worktree-link"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	mkdirs(t, root, "worktree")
	if err := os.WriteFile(filepath.Join(root, "worktree", ".git"), []byte("gitdir: elsewhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		maxDepth int
		want     []string
	}{
		{"nested repos inside a repo are skipped and hidden folders are ignored, worktrees with a .git file count", 3, []string{"alpha-service", "team/billing-api", "worktree"}},
		{"depth limits the walk so huge trees stay fast", 1, []string{"alpha-service", "worktree"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Repos(context.Background(), root, tt.maxDepth)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestReposReturnsTheRootWhenItIsItselfARepo(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, ".git", "sub/.git")
	got, err := Repos(context.Background(), root, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"."}) {
		t.Fatalf("got %v, want [.]", got)
	}
}

func TestReposStopsWhenCancelled(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "a/.git")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Repos(ctx, root, 3); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

func TestReposFailsLoudlyForAMissingRoot(t *testing.T) {
	if _, err := Repos(context.Background(), filepath.Join(t.TempDir(), "missing"), 3); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("error = %v, want os.ErrNotExist", err)
	}
}
