package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/diegopacheco/golang-playground/pocs/ristretto-fun/internal/caches"
	"github.com/diegopacheco/golang-playground/pocs/ristretto-fun/internal/cost"
	"github.com/diegopacheco/golang-playground/pocs/ristretto-fun/internal/hitratio"
	"github.com/diegopacheco/golang-playground/pocs/ristretto-fun/internal/workload"
)

func main() {
	ops := flag.Int("ops", 1_000_000, "number of Zipf accesses")
	skew := flag.Float64("skew", 1.01, "Zipf skew, must be > 1")
	keyspace := flag.Uint64("keyspace", 1_000_000, "number of distinct keys")
	seed := flag.Uint64("seed", 42, "random seed")
	sizes := flag.String("sizes", "100,1000,10000,100000", "comma separated cache capacities")
	flag.Parse()

	if err := run(workload.Zipf{Ops: *ops, Skew: *skew, Keyspace: *keyspace, Seed: *seed}, *sizes); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(zipf workload.Zipf, sizeList string) error {
	capacities, err := parseSizes(sizeList)
	if err != nil {
		return err
	}
	keys, err := zipf.Keys()
	if err != nil {
		return err
	}
	fmt.Printf("== Hit ratio, Zipf skew %.2f, %d ops over %d keys\n", zipf.Skew, zipf.Ops, zipf.Keyspace)
	fmt.Printf("  %-10s %-14s %-14s %s\n", "capacity", "ristretto v2", "imcache (LRU)", "difference")
	for _, capacity := range capacities {
		r, err := caches.NewRistretto(capacity)
		if err != nil {
			return err
		}
		rRatio := hitratio.Measure(r, keys)
		r.Close()
		iRatio := hitratio.Measure(caches.NewImcache(capacity), keys)
		fmt.Printf("  %-10d %-14s %-14s %+.2f pp\n", capacity, percent(rRatio), percent(iRatio), 100*(rRatio-iRatio))
	}
	return showCost()
}

func showCost() error {
	var items []cost.Item
	for i := range 10 {
		items = append(items, cost.Item{Key: fmt.Sprintf("thumb-%d", i), Cost: 5})
	}
	items = append(items, cost.Item{Key: "video-4k", Cost: 150})
	for i := range 4 {
		items = append(items, cost.Item{Key: fmt.Sprintf("photo-%d", i), Cost: 20})
	}
	result, err := cost.Fill(100, items)
	if err != nil {
		return err
	}
	fmt.Printf("== Cost-based eviction, MaxCost %d\n", result.MaxCost)
	fmt.Printf("  offered   %s\n", describe(items))
	fmt.Printf("  kept      %s\n", describe(result.Kept))
	fmt.Printf("  dropped   %s\n", describe(result.Dropped))
	fmt.Printf("  used cost %d of %d, keys evicted %d\n", result.Used, result.MaxCost, result.Evicted)
	return nil
}

func describe(items []cost.Item) string {
	if len(items) == 0 {
		return "none"
	}
	byCost := map[int64]int{}
	var order []int64
	var total int64
	for _, item := range items {
		if byCost[item.Cost] == 0 {
			order = append(order, item.Cost)
		}
		byCost[item.Cost]++
		total += item.Cost
	}
	parts := make([]string, 0, len(order))
	for _, c := range order {
		parts = append(parts, fmt.Sprintf("%d x cost %d", byCost[c], c))
	}
	return fmt.Sprintf("%s (total %d)", strings.Join(parts, ", "), total)
}

func parseSizes(list string) ([]int, error) {
	var sizes []int
	for _, field := range strings.Split(list, ",") {
		size, err := strconv.Atoi(strings.TrimSpace(field))
		if err != nil || size <= 0 {
			return nil, fmt.Errorf("invalid cache size %q", field)
		}
		sizes = append(sizes, size)
	}
	return sizes, nil
}

func percent(ratio float64) string {
	return fmt.Sprintf("%.2f%%", 100*ratio)
}
