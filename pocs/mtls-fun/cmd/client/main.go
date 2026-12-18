package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/api"
	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/client"
	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/logx"
	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/pki"
	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/tlsconf"
)

type config struct {
	url      string
	certs    string
	identity string
}

func main() {
	var cfg config
	flag.StringVar(&cfg.url, "url", "https://localhost:8443", "server base URL")
	flag.StringVar(&cfg.certs, "certs", ".run/certs", "directory with the PEM files")
	flag.StringVar(&cfg.identity, "identity", "client", "cert to present: client, intruder or none")
	flag.Parse()

	ctx := logx.With(context.Background(), logx.Fields{CorrelationID: rand.Text()})
	g, err := run(ctx, cfg)
	report(os.Stdout, cfg, g, err)
	if err != nil {
		os.Exit(1)
	}
}

func run(ctx context.Context, cfg config) (api.Greeting, error) {
	roots, err := pki.ReadPool(filepath.Join(cfg.certs, "ca.pem"))
	if err != nil {
		return api.Greeting{}, err
	}
	tlsConfig := tlsconf.Client(roots)
	if cfg.identity != "none" {
		pair, err := pki.ReadPair(cfg.certs, cfg.identity)
		if err != nil {
			return api.Greeting{}, err
		}
		cert, err := pair.TLS()
		if err != nil {
			return api.Greeting{}, err
		}
		tlsConfig.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			return &cert, nil
		}
	}
	c := client.New(cfg.url, tlsConfig, 5*time.Second)
	defer c.Close()
	return c.Hello(ctx)
}

func report(out io.Writer, cfg config, g api.Greeting, err error) {
	fmt.Fprintf(out, "identity: %s\n", cfg.identity)
	if err != nil {
		fmt.Fprintf(out, "rejected: %v\n", err)
		return
	}
	fmt.Fprintf(out, "accepted: %s (cn=%s, %s, correlation_id=%s)\n", g.Message, g.CN, g.TLSVersion, g.CorrelationID)
}
