package tlsconf

import (
	"crypto/tls"
	"crypto/x509"
)

func Server(cert tls.Certificate, clientCAs *x509.CertPool) *tls.Config {
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		ClientCAs:    clientCAs,
		ClientAuth:   tls.RequireAndVerifyClientCert,
		MinVersion:   tls.VersionTLS13,
	}
}

func Client(rootCAs *x509.CertPool, certs ...tls.Certificate) *tls.Config {
	return &tls.Config{
		RootCAs:      rootCAs,
		Certificates: certs,
		MinVersion:   tls.VersionTLS13,
	}
}
