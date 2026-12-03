package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/diegopacheco/golang-playground/pocs/tui-git-dashboard/internal/ansihtml"
	"github.com/diegopacheco/golang-playground/pocs/tui-git-dashboard/internal/dashboard"
	"github.com/diegopacheco/golang-playground/pocs/tui-git-dashboard/internal/discover"
	"github.com/diegopacheco/golang-playground/pocs/tui-git-dashboard/internal/git"
	"github.com/diegopacheco/golang-playground/pocs/tui-git-dashboard/internal/scan"
)

type options struct {
	root    string
	depth   int
	workers int
	timeout time.Duration
	once    bool
	capture string
}

func main() {
	var o options
	flag.StringVar(&o.root, "root", ".", "folder to scan for git repositories")
	flag.IntVar(&o.depth, "depth", 3, "how many folder levels below root to search")
	flag.IntVar(&o.workers, "workers", 8, "max concurrent git processes")
	flag.DurationVar(&o.timeout, "timeout", 30*time.Second, "max time for one full scan")
	flag.BoolVar(&o.once, "once", false, "print the table once and exit, no TUI")
	flag.StringVar(&o.capture, "capture", "", "write every screen as HTML into this folder and exit")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := run(ctx, o); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, o options) error {
	abs, err := filepath.Abs(o.root)
	if err != nil {
		return fmt.Errorf("resolve root: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf("root: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("root %q is not a folder", o.root)
	}
	load := loader(abs, o)
	name := filepath.Base(abs)
	switch {
	case o.capture != "":
		return capture(ctx, o.capture, name, load)
	case o.once:
		return once(ctx, name, load)
	}
	_, err = tea.NewProgram(dashboard.New(ctx, name, load, time.Now), tea.WithContext(ctx)).Run()
	if err != nil && !errors.Is(err, tea.ErrProgramKilled) {
		return fmt.Errorf("run dashboard: %w", err)
	}
	return nil
}

func loader(root string, o options) dashboard.Loader {
	client := git.NewClient(git.ExecRunner{})
	return func(ctx context.Context) ([]scan.Repo, error) {
		ctx, cancel := context.WithTimeout(ctx, o.timeout)
		defer cancel()
		paths, err := discover.Repos(ctx, root, o.depth)
		if err != nil {
			return nil, err
		}
		return scan.Scan(ctx, client, root, paths, o.workers)
	}
}

func once(ctx context.Context, name string, load dashboard.Loader) error {
	var m tea.Model = dashboard.New(ctx, name, load, time.Now)
	m, _ = m.Update(m.Init()())
	lipgloss.Println(m.(dashboard.Model).Render())
	return m.(dashboard.Model).Err()
}

func capture(ctx context.Context, dir, name string, load dashboard.Loader) error {
	shots, err := dashboard.Capture(ctx, name, load, time.Now)
	if err != nil {
		return fmt.Errorf("capture screens: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create capture dir: %w", err)
	}
	for _, s := range shots {
		page := ansihtml.Page(s.Title, s.Content, ansihtml.Dark)
		if err := os.WriteFile(filepath.Join(dir, s.Name+".html"), []byte(page), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", s.Name, err)
		}
	}
	return nil
}
