package cost

import (
	"fmt"

	"github.com/dgraph-io/ristretto/v2"
)

type Item struct {
	Key  string
	Cost int64
}

type Result struct {
	MaxCost int64
	Used    int64
	Kept    []Item
	Dropped []Item
	Evicted uint64
}

func Fill(maxCost int64, items []Item) (Result, error) {
	cache, err := ristretto.NewCache(&ristretto.Config[string, int64]{
		NumCounters:        int64(len(items)) * 10,
		MaxCost:            maxCost,
		BufferItems:        64,
		IgnoreInternalCost: true,
		Metrics:            true,
	})
	if err != nil {
		return Result{}, fmt.Errorf("ristretto with max cost %d: %w", maxCost, err)
	}
	defer cache.Close()

	result := Result{MaxCost: maxCost}
	for _, item := range items {
		cache.Set(item.Key, item.Cost, item.Cost)
		cache.Wait()
	}
	for _, item := range items {
		if _, ok := cache.Get(item.Key); ok {
			result.Kept = append(result.Kept, item)
			result.Used += item.Cost
			continue
		}
		result.Dropped = append(result.Dropped, item)
	}
	result.Evicted = cache.Metrics.KeysEvicted()
	return result, nil
}
