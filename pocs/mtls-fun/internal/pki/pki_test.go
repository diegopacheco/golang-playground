package pki

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"testing"
	"time"
)

func parse(t *testing.T, p Pair) *x509.Certificate {
	t.Helper()
	block, _ := pem.Decode(p.CertPEM)
	if block == nil {
		t.Fatal("issued cert is not PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

func TestIssuedCertsChainOnlyToTheirOwnCAForTheirOwnRole(t *testing.T) {
	now := time.Now()
	ca, err := NewAuthority("test CA", now)
	if err != nil {
		t.Fatal(err)
	}
	other, err := NewAuthority("other CA", now)
	if err != nil {
		t.Fatal(err)
	}
	server, err := ca.Issue("localhost", Server)
	if err != nil {
		t.Fatal(err)
	}
	client, err := ca.Issue("alice", Client)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		cert  *x509.Certificate
		pool  *x509.CertPool
		usage x509.ExtKeyUsage
		dns   string
		ok    bool
	}{
		{"server cert is trusted for localhost by its CA", parse(t, server), ca.Pool(), x509.ExtKeyUsageServerAuth, "localhost", true},
		{"client cert is trusted for client auth by its CA", parse(t, client), ca.Pool(), x509.ExtKeyUsageClientAuth, "", true},
		{"another CA does not trust the client cert", parse(t, client), other.Pool(), x509.ExtKeyUsageClientAuth, "", false},
		{"a client cert cannot pose as a server", parse(t, client), ca.Pool(), x509.ExtKeyUsageServerAuth, "", false},
		{"a server cert cannot pose as a client", parse(t, server), ca.Pool(), x509.ExtKeyUsageClientAuth, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.cert.Verify(x509.VerifyOptions{Roots: tt.pool, DNSName: tt.dns, KeyUsages: []x509.ExtKeyUsage{tt.usage}})
			if (err == nil) != tt.ok {
				t.Fatalf("Verify err = %v, want ok=%v", err, tt.ok)
			}
		})
	}
}

func TestPairSurvivesTheTripThroughFiles(t *testing.T) {
	ca, err := NewAuthority("test CA", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	pair, err := ca.Issue("alice", Client)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := pair.Write(dir, "client"); err != nil {
		t.Fatal(err)
	}
	got, err := ReadPair(dir, "client")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := got.TLS(); err != nil {
		t.Fatalf("key pair read from disk does not load: %v", err)
	}
	if parse(t, got).Subject.CommonName != "alice" {
		t.Fatal("CN changed on disk")
	}
}

func TestReadPoolRejectsFilesWithoutCertificates(t *testing.T) {
	dir := t.TempDir()
	if err := (Pair{CertPEM: []byte("not a cert"), KeyPEM: []byte("x")}).Write(dir, "ca"); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadPool(dir + "/ca.pem"); !errors.Is(err, ErrNoCertificate) {
		t.Fatalf("err = %v, want ErrNoCertificate so a broken CA file never means trust nothing silently", err)
	}
}
