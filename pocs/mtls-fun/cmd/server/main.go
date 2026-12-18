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
	"path/filepath"
	"syscall"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/api"
	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/logx"
	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/pki"
	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/tlsconf"
)

type config struct {
	addr  string
	certs string
}

func main() {
	var cfg config
	flag.StringVar(&cfg.addr, "addr", ":8443", "listen address")
	flag.StringVar(&cfg.certs, "certs", ".run/certs", "directory with ca.pem, server.pem and server-key.pem")
	flag.Parse()

	logger := logx.New("mtls-fun")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger, cfg); err != nil {
		logger.ErrorContext(ctx, "server failed", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger, cfg config) error {
	pair, err := pki.ReadPair(cfg.certs, "server")
	if err != nil {
		return err
	}
	cert, err := pair.TLS()
	if err != nil {
		return err
	}
	clientCAs, err := pki.ReadPool(filepath.Join(cfg.certs, "ca.pem"))
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              cfg.addr,
		Handler:           api.Routes(logger),
		TLSConfig:         tlsconf.Server(cert, clientCAs),
		ReadHeaderTimeout: 5 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServeTLS("", "") }()
	logger.InfoContext(ctx, "listening", "addr", cfg.addr, "client_auth", "RequireAndVerifyClientCert", "min_tls", "1.3")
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
