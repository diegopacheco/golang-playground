package workload

import (
	"hash/crc32"
	"strconv"
	"strings"
	"sync"
)

const lineGuess = 24

func Fixed(items, workers int) Result {
	workers = max(workers, 1)
	partial := make([][len(Categories)]int, workers)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			var local [len(Categories)]int
			buf := make([]byte, 0, 64)
			for i := w; i < items; i += workers {
				it := itemAt(i)
				var s int
				s, buf = fixedScore(it, buf)
				local[it.Category] += s
			}
			partial[w] = local
		})
	}
	wg.Wait()

	var totals [len(Categories)]int
	for _, p := range partial {
		for c, v := range p {
			totals[c] += v
		}
	}

	var b strings.Builder
	b.Grow(items * lineGuess)
	line := make([]byte, 0, 64)
	for i := range items {
		it := itemAt(i)
		line = strconv.AppendInt(line[:0], int64(it.ID), 10)
		line = append(line, ',')
		line = append(line, Categories[it.Category]...)
		line = append(line, ',')
		line = strconv.AppendInt(line, int64(it.Amount), 10)
		line = append(line, '\n')
		b.Write(line)
	}
	return summarize(items, b.String(), totals)
}

func fixedScore(it item, buf []byte) (int, []byte) {
	score := 0
	for r := range rounds {
		buf = appendKey(buf[:0], it, r)
		score += int(crc32.ChecksumIEEE(buf) % 100)
	}
	return score, buf
}
