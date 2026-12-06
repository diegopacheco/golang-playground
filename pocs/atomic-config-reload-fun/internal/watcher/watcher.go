package watcher

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/atomic-config-reload-fun/internal/config"
)

type store interface {
	Load() *config.Config
	Store(c *config.Config)
}

type Watcher struct {
	path   string
	every  time.Duration
	store  store
	logger *slog.Logger
	seen   time.Time
}

func New(path string, every time.Duration, s store, logger *slog.Logger) *Watcher {
	return &Watcher{path: path, every: every, store: s, logger: logger}
}

func (w *Watcher) Reload() (bool, error) {
	info, err := os.Stat(w.path)
	if err != nil {
		return false, fmt.Errorf("stat %s: %w", w.path, err)
	}
	if info.ModTime().Equal(w.seen) {
		return false, nil
	}
	w.seen = info.ModTime()
	data, err := os.ReadFile(w.path)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", w.path, err)
	}
	c, err := config.Parse(data)
	if err != nil {
		return false, fmt.Errorf("parse %s: %w", w.path, err)
	}
	w.store.Store(c)
	return true, nil
}

func (w *Watcher) Run(ctx context.Context) {
	ticker := time.NewTicker(w.every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			w.logger.InfoContext(ctx, "config watcher stopped")
			return
		case <-ticker.C:
			w.tick(ctx)
		}
	}
}

func (w *Watcher) tick(ctx context.Context) {
	before := w.store.Load()
	changed, err := w.Reload()
	if err != nil {
		w.logger.WarnContext(ctx, "config rejected, keeping current", "version", before.Version, "err", err)
		return
	}
	if changed {
		w.logger.InfoContext(ctx, "config reloaded", "from", before.Version, "to", w.store.Load().Version)
	}
}
