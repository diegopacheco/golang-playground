package api_test

import (
	"crypto/tls"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/api"
	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/client"
	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/logx"
	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/pki"
	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/tlsconf"
)

type world struct {
	url   string
	ca    *pki.Authority
	hits  *atomic.Int64
	alice tls.Certificate
	rogue tls.Certificate
}

func issue(t *testing.T, ca *pki.Authority, cn string, usage pki.Usage) tls.Certificate {
	t.Helper()
	pair, err := ca.Issue(cn, usage)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := pair.TLS()
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

func start(t *testing.T) world {
	t.Helper()
	now := time.Now()
	ca, err := pki.NewAuthority("mtls-fun CA", now)
	if err != nil {
		t.Fatal(err)
	}
	other, err := pki.NewAuthority("rogue CA", now)
	if err != nil {
		t.Fatal(err)
	}
	hits := &atomic.Int64{}
	routes := api.Routes(slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		routes.ServeHTTP(w, r)
	}))
	srv.TLS = tlsconf.Server(issue(t, ca, "localhost", pki.Server), ca.Pool())
	srv.Config.ErrorLog = slog.NewLogLogger(slog.NewTextHandler(io.Discard, nil), slog.LevelError)
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return world{
		url:   srv.URL,
		ca:    ca,
		hits:  hits,
		alice: issue(t, ca, "alice", pki.Client),
		rogue: issue(t, other, "mallory", pki.Client),
	}
}

func call(t *testing.T, w world, cfg *tls.Config) (api.Greeting, error) {
	t.Helper()
	c := client.New(w.url, cfg, 5*time.Second)
	t.Cleanup(c.Close)
	ctx := logx.With(t.Context(), logx.Fields{CorrelationID: "test-correlation"})
	return c.Hello(ctx)
}

func TestTrustedClientCertIsAcceptedAndItsCNReachesTheHandler(t *testing.T) {
	w := start(t)
	g, err := call(t, w, tlsconf.Client(w.ca.Pool(), w.alice))
	if err != nil {
		t.Fatalf("trusted client rejected: %v", err)
	}
	if g.CN != "alice" || g.Message != "hello alice" {
		t.Fatalf("greeting = %+v, want the CN from the client cert", g)
	}
	if g.TLSVersion != "TLS 1.3" {
		t.Fatalf("TLS version = %s, want TLS 1.3", g.TLSVersion)
	}
	if g.CorrelationID != "test-correlation" {
		t.Fatalf("correlation id = %q, the client must forward it", g.CorrelationID)
	}
}

func TestUntrustedClientsNeverReachTheHandler(t *testing.T) {
	w := start(t)
	forced := tlsconf.Client(w.ca.Pool())
	forced.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
		return &w.rogue, nil
	}
	tests := []struct {
		name string
		cfg  *tls.Config
	}{
		{"client without a certificate", tlsconf.Client(w.ca.Pool())},
		{"client cert signed by another CA", forced},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, err := call(t, w, tt.cfg)
			if err == nil {
				t.Fatalf("untrusted client got %+v, want a handshake failure", g)
			}
		})
	}
	if n := w.hits.Load(); n != 0 {
		t.Fatalf("handler ran %d times for untrusted clients", n)
	}
}

func TestTLS12ClientIsRefusedEvenWithAValidCert(t *testing.T) {
	w := start(t)
	cfg := tlsconf.Client(w.ca.Pool(), w.alice)
	cfg.MinVersion = tls.VersionTLS12
	cfg.MaxVersion = tls.VersionTLS12
	if _, err := call(t, w, cfg); err == nil {
		t.Fatal("TLS 1.2 handshake succeeded, server must require TLS 1.3")
	}
	if n := w.hits.Load(); n != 0 {
		t.Fatalf("handler ran %d times for a TLS 1.2 client", n)
	}
}

func TestHandlerRefusesRequestsWithoutPeerCertificates(t *testing.T) {
	rec := httptest.NewRecorder()
	api.Routes(slog.New(slog.NewTextHandler(io.Discard, nil))).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/hello", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 when TLS did not provide a peer", rec.Code)
	}
}
