package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/os-root-fun/internal/files"
	"github.com/diegopacheco/golang-playground/pocs/os-root-fun/internal/logx"
	"github.com/diegopacheco/golang-playground/pocs/os-root-fun/internal/web"
)

type config struct {
	addr string
	dir  string
}

func main() {
	var cfg config
	flag.StringVar(&cfg.addr, "addr", ":8094", "listen address")
	flag.StringVar(&cfg.dir, "dir", ".run/www", "directory to serve")
	flag.Parse()

	logger := logx.New("os-root-fun")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger, cfg); err != nil {
		logger.ErrorContext(ctx, "server failed", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger, cfg config) error {
	rooted, err := files.OpenRooted(cfg.dir)
	if err != nil {
		return err
	}
	defer rooted.Close()
	srv := &http.Server{
		Addr:              cfg.addr,
		Handler:           web.Routes(logger, files.Naive{Dir: cfg.dir}, rooted),
		ReadHeaderTimeout: 5 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	logger.InfoContext(ctx, "listening", "addr", cfg.addr, "dir", cfg.dir)
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("listen %s: %w", cfg.addr, err)
		}
		return nil
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	logger.InfoContext(shutdown, "stopped")
	return nil
}
