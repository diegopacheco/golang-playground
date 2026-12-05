package startup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/wazero-fun/internal/host"
)

type Target struct {
	Name     string
	Wasm     []byte
	Function string
}

type Report struct {
	Target  string
	Engine  host.Engine
	Load    time.Duration
	PerCall time.Duration
}

func Measure(ctx context.Context, target Target, engine host.Engine, runs, calls int) (Report, error) {
	if runs < 1 || calls < 1 {
		return Report{}, fmt.Errorf("runs and calls must be >= 1, got %d and %d", runs, calls)
	}
	loads := make([]time.Duration, 0, runs)
	perCall := make([]time.Duration, 0, runs)
	for range runs {
		load, call, err := once(ctx, target, engine, calls)
		if err != nil {
			return Report{}, fmt.Errorf("%s on %s: %w", target.Name, engine, err)
		}
		loads = append(loads, load)
		perCall = append(perCall, call)
	}
	return Report{Target: target.Name, Engine: engine, Load: median(loads), PerCall: median(perCall)}, nil
}

func once(ctx context.Context, target Target, engine host.Engine, calls int) (load, perCall time.Duration, err error) {
	start := time.Now()
	m, err := host.Load(ctx, engine, target.Wasm, io.Discard)
	if err != nil {
		return 0, 0, err
	}
	load = time.Since(start)
	defer func() { err = errors.Join(err, m.Close(ctx)) }()

	start = time.Now()
	for i := range calls {
		if _, err := m.Call(ctx, target.Function, uint64(i), 1); err != nil {
			return 0, 0, err
		}
	}
	return load, time.Since(start) / time.Duration(calls), nil
}

func median(values []time.Duration) time.Duration {
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return sorted[len(sorted)/2]
}
