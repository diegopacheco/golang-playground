package workload

import (
	"fmt"
	"math/rand/v2"
)

type Zipf struct {
	Ops      int
	Skew     float64
	Keyspace uint64
	Seed     uint64
}

func (z Zipf) Keys() ([]uint64, error) {
	if z.Skew <= 1 {
		return nil, fmt.Errorf("zipf skew must be > 1, got %v", z.Skew)
	}
	if z.Keyspace < 2 {
		return nil, fmt.Errorf("zipf keyspace must be >= 2, got %d", z.Keyspace)
	}
	gen := rand.NewZipf(rand.New(rand.NewPCG(z.Seed, z.Seed)), z.Skew, 1, z.Keyspace-1)
	keys := make([]uint64, z.Ops)
	for i := range keys {
		keys[i] = gen.Uint64()
	}
	return keys, nil
}
