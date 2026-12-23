package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/sse-fun/internal/hub"
	"github.com/diegopacheco/golang-playground/pocs/sse-fun/internal/logx"
	"github.com/diegopacheco/golang-playground/pocs/sse-fun/internal/web"
)

type config struct {
	addr string
	tick time.Duration
}

func main() {
	var cfg config
	flag.StringVar(&cfg.addr, "addr", ":8095", "listen address")
	flag.DurationVar(&cfg.tick, "tick", 2*time.Second, "interval between tick events")
	flag.Parse()

	logger := logx.New("sse-fun")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger, cfg); err != nil {
		logger.ErrorContext(ctx, "server failed", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger, cfg config) error {
	h := hub.New(16)
	streams, closeStreams := context.WithCancel(context.Background())
	defer closeStreams()
	go h.Tick(ctx, cfg.tick)

	srv := &http.Server{
		Addr:              cfg.addr,
		Handler:           web.Routes(logger, h),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      10 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return streams },
	}
	srv.RegisterOnShutdown(closeStreams)
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	logger.InfoContext(ctx, "listening", "addr", cfg.addr, "tick", cfg.tick.String())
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
