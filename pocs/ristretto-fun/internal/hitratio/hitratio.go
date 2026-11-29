package hitratio

type Cache interface {
	Get(key uint64) bool
	Set(key uint64)
}

func Measure(c Cache, keys []uint64) float64 {
	if len(keys) == 0 {
		return 0
	}
	hits := 0
	for _, key := range keys {
		if c.Get(key) {
			hits++
			continue
		}
		c.Set(key)
	}
	return float64(hits) / float64(len(keys))
}
