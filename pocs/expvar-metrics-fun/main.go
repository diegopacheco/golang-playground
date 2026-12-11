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

	"github.com/diegopacheco/golang-playground/pocs/expvar-metrics-fun/internal/httpapi"
	"github.com/diegopacheco/golang-playground/pocs/expvar-metrics-fun/internal/logx"
	"github.com/diegopacheco/golang-playground/pocs/expvar-metrics-fun/internal/metrics"
	"github.com/diegopacheco/golang-playground/pocs/expvar-metrics-fun/internal/order"
)

type Config struct {
	Port int
}

func main() {
	var cfg Config
	flag.IntVar(&cfg.Port, "port", 8091, "HTTP port")
	flag.Parse()

	logger := logx.New(os.Stdout, "expvar-metrics-fun")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, cfg, logger); err != nil {
		logger.ErrorContext(ctx, "server failed", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, cfg Config, logger *slog.Logger) error {
	m := metrics.New(time.Now)
	m.Publish()
	srv := &http.Server{
		Addr:              fmt.Sprintf("localhost:%d", cfg.Port),
		Handler:           httpapi.Router(order.NewStore(), logger, m),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errc := make(chan error, 1)
	go func() {
		errc <- srv.ListenAndServe()
	}()
	logger.InfoContext(ctx, "listening", "url", fmt.Sprintf("http://localhost:%d/debug/vars", cfg.Port))

	select {
	case err := <-errc:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	logger.InfoContext(ctx, "stopped")
	return nil
}
