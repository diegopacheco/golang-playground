package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/logx"
	"github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/server"
	"github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/store"
)

func main() {
	addr := flag.String("addr", ":9096", "listen address")
	flag.Parse()

	logger := logx.New("binary-protocol-fun")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger, *addr); err != nil {
		logger.ErrorContext(ctx, "server failed", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger, addr string) error {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	logger.InfoContext(ctx, "listening", "addr", addr)
	if err := server.New(store.New(), logger).Serve(ctx, ln); err != nil {
		return err
	}
	logger.InfoContext(ctx, "stopped")
	return nil
}
