package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/atomic-config-reload-fun/internal/config"
	"github.com/diegopacheco/golang-playground/pocs/atomic-config-reload-fun/internal/httpapi"
	"github.com/diegopacheco/golang-playground/pocs/atomic-config-reload-fun/internal/logx"
	"github.com/diegopacheco/golang-playground/pocs/atomic-config-reload-fun/internal/watcher"
)

type settings struct {
	port   int
	config string
	poll   time.Duration
}

func main() {
	var s settings
	flag.IntVar(&s.port, "port", 8097, "http port")
	flag.StringVar(&s.config, "config", ".run/config.json", "json config file to watch")
	flag.DurationVar(&s.poll, "poll", 500*time.Millisecond, "how often to check the config file mod time")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, s); err != nil {
		fmt.Fprintf(os.Stderr, "atomic-config-reload-fun: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, s settings) error {
	logger := logx.New(os.Stdout, "atomic-config-reload-fun")
	if err := os.MkdirAll(filepath.Dir(s.config), 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	if err := config.EnsureFile(s.config); err != nil {
		return err
	}
	var store config.Store
	w := watcher.New(s.config, s.poll, &store, logger)
	if _, err := w.Reload(); err != nil {
		return fmt.Errorf("initial config: %w", err)
	}
	go w.Run(ctx)

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", s.port),
		Handler:           logx.Middleware(httpapi.Routes(&store, logger)),
		ReadHeaderTimeout: 5 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	logger.InfoContext(ctx, "listening", "port", s.port, "config", s.config, "version", store.Load().Version)

	select {
	case err := <-errc:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("shutdown: %w", err)
	}
	logger.InfoContext(shutdownCtx, "stopped")
	return nil
}
