package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

var ErrUnexpectedOutput = errors.New("unexpected git output")

type Runner interface {
	Run(ctx context.Context, dir string, args ...string) (string, error)
}

type Status struct {
	Branch     string
	Detached   bool
	Dirty      int
	Upstream   string
	Ahead      int
	Behind     int
	HasCommits bool
	Subject    string
	CommitTime time.Time
}

type Client struct {
	runner Runner
}

func NewClient(r Runner) Client {
	return Client{runner: r}
}

func (c Client) Inspect(ctx context.Context, dir string) (Status, error) {
	out, err := c.runner.Run(ctx, dir, "status", "--porcelain=v2", "--branch")
	if err != nil {
		return Status{}, err
	}
	st, err := ParseStatus(out)
	if err != nil {
		return Status{}, err
	}
	if !st.HasCommits {
		return st, nil
	}
	out, err = c.runner.Run(ctx, dir, "log", "-1", "--format=%ct%x1f%s")
	if err != nil {
		return Status{}, err
	}
	st.CommitTime, st.Subject, err = ParseLog(out)
	if err != nil {
		return Status{}, err
	}
	return st, nil
}

func ParseStatus(out string) (Status, error) {
	var st Status
	var oid string
	for line := range strings.Lines(out) {
		line = strings.TrimRight(line, "\n")
		if line == "" {
			continue
		}
		header, ok := strings.CutPrefix(line, "# ")
		if !ok {
			st.Dirty++
			continue
		}
		key, value, _ := strings.Cut(header, " ")
		switch key {
		case "branch.oid":
			oid = value
		case "branch.head":
			st.Branch = value
		case "branch.upstream":
			st.Upstream = value
		case "branch.ab":
			if _, err := fmt.Sscanf(value, "+%d -%d", &st.Ahead, &st.Behind); err != nil {
				return Status{}, fmt.Errorf("%w: branch.ab %q: %w", ErrUnexpectedOutput, value, err)
			}
		}
	}
	if oid == "" || st.Branch == "" {
		return Status{}, fmt.Errorf("%w: missing branch headers", ErrUnexpectedOutput)
	}
	st.HasCommits = oid != "(initial)"
	if st.Branch == "(detached)" {
		st.Detached = true
		st.Branch = "detached@" + oid[:min(7, len(oid))]
	}
	return st, nil
}

func ParseLog(out string) (time.Time, string, error) {
	stamp, subject, ok := strings.Cut(strings.TrimRight(out, "\n"), "\x1f")
	if !ok {
		return time.Time{}, "", fmt.Errorf("%w: log %q", ErrUnexpectedOutput, out)
	}
	secs, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil {
		return time.Time{}, "", fmt.Errorf("%w: commit time %q: %w", ErrUnexpectedOutput, stamp, err)
	}
	return time.Unix(secs, 0), subject, nil
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %s: %w", args[0], strings.TrimSpace(stderr.String()), err)
	}
	return string(out), nil
}
