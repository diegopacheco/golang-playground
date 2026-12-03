package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

const commitDate = "2026-01-02T03:04:05Z"

func isolateGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("git is required for the integration test: %v", err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "dev")
	t.Setenv("GIT_AUTHOR_EMAIL", "dev@localhost")
	t.Setenv("GIT_COMMITTER_NAME", "dev")
	t.Setenv("GIT_COMMITTER_EMAIL", "dev@localhost")
	t.Setenv("GIT_AUTHOR_DATE", commitDate)
	t.Setenv("GIT_COMMITTER_DATE", commitDate)
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func commit(t *testing.T, dir, file, msg string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(msg+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", file)
	gitIn(t, dir, "commit", "-q", "-m", msg)
}

func TestInspectAgainstRealRepositories(t *testing.T) {
	isolateGit(t)
	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	work := filepath.Join(root, "billing-api")
	other := filepath.Join(root, "other")

	gitIn(t, root, "init", "-q", "--bare", "-b", "main", remote)
	gitIn(t, root, "clone", "-q", remote, work)
	commit(t, work, "README.md", "initial")
	gitIn(t, work, "push", "-q", "-u", "origin", "main")

	gitIn(t, root, "clone", "-q", remote, other)
	commit(t, other, "upstream.txt", "upstream change")
	gitIn(t, other, "push", "-q")

	commit(t, work, "a.txt", "local change 1")
	commit(t, work, "b.txt", "local change 2")
	gitIn(t, work, "fetch", "-q")
	if err := os.WriteFile(filepath.Join(work, "README.md"), []byte("edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "scratch.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	empty := filepath.Join(root, "alpha-service")
	gitIn(t, root, "init", "-q", "-b", "main", empty)

	detached := filepath.Join(root, "detached")
	gitIn(t, root, "clone", "-q", remote, detached)
	gitIn(t, detached, "checkout", "-q", "--detach")

	plain := filepath.Join(root, "plain")
	if err := os.Mkdir(plain, 0o755); err != nil {
		t.Fatal(err)
	}

	client := NewClient(ExecRunner{})
	ctx := context.Background()

	t.Run("diverged clone reports real ahead behind dirty and last commit", func(t *testing.T) {
		got, err := client.Inspect(ctx, work)
		if err != nil {
			t.Fatal(err)
		}
		want := Status{Branch: "main", Upstream: "origin/main", Ahead: 2, Behind: 1, Dirty: 2, HasCommits: true, Subject: "local change 2", CommitTime: mustTime(t, commitDate)}
		if got.Branch != want.Branch || got.Upstream != want.Upstream || got.Ahead != want.Ahead || got.Behind != want.Behind || got.Dirty != want.Dirty || got.Subject != want.Subject || !got.CommitTime.Equal(want.CommitTime) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("a repo with no commits is shown instead of failing the scan", func(t *testing.T) {
		got, err := client.Inspect(ctx, empty)
		if err != nil {
			t.Fatal(err)
		}
		if got.HasCommits || got.Branch != "main" {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("detached head is flagged", func(t *testing.T) {
		got, err := client.Inspect(ctx, detached)
		if err != nil {
			t.Fatal(err)
		}
		if !got.Detached {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("a folder that is not a repo surfaces the git exit error", func(t *testing.T) {
		_, err := client.Inspect(ctx, plain)
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("error = %v, want *exec.ExitError", err)
		}
	})

	t.Run("a cancelled context stops git instead of hanging the dashboard", func(t *testing.T) {
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := client.Inspect(cancelled, work); !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", err)
		}
	})
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
