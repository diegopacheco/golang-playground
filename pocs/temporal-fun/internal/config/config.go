package config

import (
	"fmt"
	"strconv"
)

const TaskQueue = "trip-saga"

type Config struct {
	HostPort       string
	Namespace      string
	TaskQueue      string
	CardLimitCents int64
}

func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		HostPort:       "localhost:7233",
		Namespace:      "default",
		TaskQueue:      TaskQueue,
		CardLimitCents: 200_000,
	}
	if v := getenv("TEMPORAL_ADDRESS"); v != "" {
		cfg.HostPort = v
	}
	if v := getenv("TEMPORAL_NAMESPACE"); v != "" {
		cfg.Namespace = v
	}
	if v := getenv("CARD_LIMIT_CENTS"); v != "" {
		limit, err := strconv.ParseInt(v, 10, 64)
		if err != nil || limit < 0 {
			return Config{}, fmt.Errorf("invalid CARD_LIMIT_CENTS %q", v)
		}
		cfg.CardLimitCents = limit
	}
	return cfg, nil
}
