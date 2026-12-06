package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync/atomic"
)

var ErrInvalid = errors.New("invalid config")

type Config struct {
	Version   int      `json:"version"`
	Greeting  string   `json:"greeting"`
	RateLimit int      `json:"rate_limit"`
	Features  []string `json:"features"`
}

func Default() Config {
	return Config{Version: 1, Greeting: "hello", RateLimit: 100, Features: []string{"search"}}
}

func Parse(data []byte) (*Config, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var c Config
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("decode: %w: %w", ErrInvalid, err)
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

func (c Config) validate() error {
	switch {
	case c.Version < 1:
		return fmt.Errorf("version %d must be at least 1: %w", c.Version, ErrInvalid)
	case c.Greeting == "":
		return fmt.Errorf("greeting is empty: %w", ErrInvalid)
	case c.RateLimit < 1 || c.RateLimit > 10000:
		return fmt.Errorf("rate_limit %d not in 1..10000: %w", c.RateLimit, ErrInvalid)
	}
	return nil
}

func EnsureFile(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat %s: %w", path, err)
	}
	data, err := json.MarshalIndent(Default(), "", "  ")
	if err != nil {
		return fmt.Errorf("marshal default: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

type Store struct {
	ptr atomic.Pointer[Config]
}

func (s *Store) Load() *Config {
	return s.ptr.Load()
}

func (s *Store) Store(c *Config) {
	s.ptr.Store(c)
}
