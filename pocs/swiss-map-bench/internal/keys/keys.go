package keys

import (
	"cmp"
	"math/rand/v2"
	"strconv"
)

type Pair struct {
	Tenant uint32
	ID     int64
}

func ComparePair(a, b Pair) int {
	if c := cmp.Compare(a.Tenant, b.Tenant); c != 0 {
		return c
	}
	return cmp.Compare(a.ID, b.ID)
}

func Int64s(n int, seed uint64) []int64 {
	return unique(n, seed, func(r *rand.Rand) int64 { return r.Int64() })
}

func Strings(n int, seed uint64) []string {
	return unique(n, seed, func(r *rand.Rand) string {
		return "user:" + strconv.FormatUint(r.Uint64(), 16)
	})
}

func Pairs(n int, seed uint64) []Pair {
	return unique(n, seed, func(r *rand.Rand) Pair {
		return Pair{Tenant: r.Uint32N(1024), ID: r.Int64()}
	})
}

func unique[K comparable](n int, seed uint64, gen func(*rand.Rand) K) []K {
	r := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	seen := make(map[K]struct{}, n)
	out := make([]K, 0, n)
	for len(out) < n {
		k := gen(r)
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, k)
	}
	return out
}
