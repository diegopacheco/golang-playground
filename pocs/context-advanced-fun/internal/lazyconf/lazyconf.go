package lazyconf

import (
	"encoding/json"
	"fmt"
	"sync"
)

type Config struct {
	Region  string `json:"region"`
	Workers int    `json:"workers"`
}

type Lazy struct {
	Config  func() (Config, error)
	Summary func() string
}

func New(read func() ([]byte, error)) Lazy {
	cfg := sync.OnceValues(func() (Config, error) {
		data, err := read()
		if err != nil {
			return Config{}, fmt.Errorf("read config: %w", err)
		}
		var c Config
		if err := json.Unmarshal(data, &c); err != nil {
			return Config{}, fmt.Errorf("parse config: %w", err)
		}
		return c, nil
	})
	summary := sync.OnceValue(func() string {
		c, err := cfg()
		if err != nil {
			return "unavailable: " + err.Error()
		}
		return fmt.Sprintf("%s with %d workers", c.Region, c.Workers)
	})
	return Lazy{Config: cfg, Summary: summary}
}
