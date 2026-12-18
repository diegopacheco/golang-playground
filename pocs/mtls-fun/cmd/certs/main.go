package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/pki"
)

type issued struct {
	file  string
	cn    string
	usage pki.Usage
	ca    *pki.Authority
}

func main() {
	dir := flag.String("dir", ".run/certs", "output directory for the PEM files")
	flag.Parse()
	if err := run(os.Stdout, *dir, time.Now()); err != nil {
		fmt.Fprintf(os.Stderr, "certs: %v\n", err)
		os.Exit(1)
	}
}

func run(out io.Writer, dir string, now time.Time) error {
	ca, err := pki.NewAuthority("mtls-fun CA", now)
	if err != nil {
		return err
	}
	rogue, err := pki.NewAuthority("rogue CA", now)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ca.pem"), ca.CertPEM, 0o644); err != nil {
		return fmt.Errorf("write ca: %w", err)
	}
	fmt.Fprintf(out, "%-10s %-16s signed by %s\n", "ca", "mtls-fun CA", "itself")
	for _, c := range []issued{
		{"server", "localhost", pki.Server, ca},
		{"client", "alice", pki.Client, ca},
		{"intruder", "mallory", pki.Client, rogue},
	} {
		pair, err := c.ca.Issue(c.cn, c.usage)
		if err != nil {
			return err
		}
		if err := pair.Write(dir, c.file); err != nil {
			return err
		}
		signer := "mtls-fun CA"
		if c.ca == rogue {
			signer = "rogue CA"
		}
		fmt.Fprintf(out, "%-10s %-16s signed by %s\n", c.file, c.cn, signer)
	}
	fmt.Fprintf(out, "written to %s\n", dir)
	return nil
}
