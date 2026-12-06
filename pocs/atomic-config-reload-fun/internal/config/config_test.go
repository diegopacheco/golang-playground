package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
)

func TestParseRejectsConfigThatWouldBreakTheService(t *testing.T) {
	tests := []struct {
		name string
		json string
	}{
		{"broken json from a half saved file", `{"version": 2, "greeting": "hi"`},
		{"version zero means nobody bumped it", `{"version": 0, "greeting": "hi", "rate_limit": 5}`},
		{"empty greeting would serve blank answers", `{"version": 2, "greeting": "", "rate_limit": 5}`},
		{"rate limit zero would block all traffic", `{"version": 2, "greeting": "hi", "rate_limit": 0}`},
		{"unknown field is usually a typo", `{"version": 2, "greeting": "hi", "rate_limit": 5, "ratelimit": 9}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := Parse([]byte(tt.json))
			if !errors.Is(err, ErrInvalid) || c != nil {
				t.Fatalf("Parse = %v, %v; want nil, ErrInvalid", c, err)
			}
		})
	}
}

func TestEnsureFileWritesAValidDefaultOnlyOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := EnsureFile(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(data); err != nil {
		t.Fatalf("default config must pass validation or the service cannot start: %v", err)
	}
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsureFile(path); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "{}" {
		t.Fatal("EnsureFile overwrote an existing config")
	}
}

func consistent(n int) *Config {
	return &Config{
		Version:   n,
		Greeting:  fmt.Sprintf("hello v%d", n),
		RateLimit: n,
		Features:  []string{fmt.Sprint(n), fmt.Sprint(n), fmt.Sprint(n)},
	}
}

func TestConcurrentReadersNeverSeeAPartialConfig(t *testing.T) {
	var s Store
	s.Store(consistent(1))
	var stop atomic.Bool
	var wg sync.WaitGroup
	var reads atomic.Int64
	errs := make(chan string, 8)
	for range 8 {
		wg.Go(func() {
			last := 0
			for !stop.Load() {
				c := s.Load()
				want := consistent(c.Version)
				if c.Greeting != want.Greeting || c.RateLimit != want.RateLimit || !slices.Equal(c.Features, want.Features) {
					errs <- fmt.Sprintf("torn config %+v", c)
					return
				}
				if c.Version < last {
					errs <- fmt.Sprintf("version went back from %d to %d", last, c.Version)
					return
				}
				last = c.Version
				reads.Add(1)
			}
		})
	}
	for n := 2; n <= 20000; n++ {
		s.Store(consistent(n))
	}
	stop.Store(true)
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}
	if s.Load().Version != 20000 || reads.Load() == 0 {
		t.Fatalf("final version %d with %d reads", s.Load().Version, reads.Load())
	}
}
