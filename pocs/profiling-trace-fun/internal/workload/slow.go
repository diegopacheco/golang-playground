package workload

import (
	"fmt"
	"hash/crc32"
	"sync"
)

func Slow(items, workers int) Result {
	workers = max(workers, 1)
	totals := map[string]int{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			for i := w; i < items; i += workers {
				it := itemAt(i)
				mu.Lock()
				totals[fmt.Sprint(Categories[it.Category])] += slowScore(it)
				mu.Unlock()
			}
		})
	}
	wg.Wait()

	report := ""
	for i := range items {
		it := itemAt(i)
		report += fmt.Sprintf("%d,%s,%d\n", it.ID, Categories[it.Category], it.Amount)
	}

	var byIndex [len(Categories)]int
	for i, c := range Categories {
		byIndex[i] = totals[c]
	}
	return summarize(items, report, byIndex)
}

func slowScore(it item) int {
	score := 0
	for r := range rounds {
		key := []byte(fmt.Sprintf("%s:%d:%d", Categories[it.Category], it.Amount, r))
		score += int(crc32.ChecksumIEEE(key) % 100)
	}
	return score
}
