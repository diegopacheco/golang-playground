package logsynth

import (
	"bufio"
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
)

var hosts = func() []string {
	out := make([]string, 16)
	for i := range out {
		out[i] = fmt.Sprintf("checkout.prod.us-east-1.cluster.local.node-%02d", i+1)
	}
	return out
}()

var levels = []string{"DEBUG", "INFO", "WARN", "ERROR"}

func Hosts() []string {
	return slices.Clone(hosts)
}

func Levels() []string {
	return slices.Clone(levels)
}

func Write(w io.Writer, n int, seed uint64) error {
	rng := rand.New(rand.NewPCG(seed, seed))
	bw := bufio.NewWriter(w)
	for i := range n {
		host := hosts[rng.IntN(len(hosts))]
		level := levels[rng.IntN(len(levels))]
		if _, err := fmt.Fprintf(bw, "%s %s request %d served\n", host, level, i); err != nil {
			return fmt.Errorf("write line %d: %w", i, err)
		}
	}
	if err := bw.Flush(); err != nil {
		return fmt.Errorf("flush log: %w", err)
	}
	return nil
}
