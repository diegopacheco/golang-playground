package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/diegopacheco/golang-playground/pocs/weak-pointers-fun/internal/collect"
	"github.com/diegopacheco/golang-playground/pocs/weak-pointers-fun/internal/image"
	"github.com/diegopacheco/golang-playground/pocs/weak-pointers-fun/internal/weakcache"
)

type config struct {
	items    int
	keep     int
	size     int
	attempts int
}

func main() {
	var cfg config
	flag.IntVar(&cfg.items, "items", 1000, "images to render and cache")
	flag.IntVar(&cfg.keep, "keep", 100, "images the program keeps strong references to")
	flag.IntVar(&cfg.size, "size", 64*1024, "pixel bytes per image")
	flag.IntVar(&cfg.attempts, "attempts", 50, "max GC cycles to wait for cleanups")
	flag.Parse()

	if err := run(context.Background(), os.Stdout, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "weak-pointers-fun: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out io.Writer, cfg config) error {
	if cfg.keep > cfg.items {
		return fmt.Errorf("keep %d is larger than items %d", cfg.keep, cfg.items)
	}
	cache := weakcache.New[string, image.Image]()
	kept := fill(cache, cfg)

	fmt.Fprintf(out, "cached %d images of %d KiB, holding strong references to %d\n", cfg.items, cfg.size/1024, len(kept))
	fmt.Fprintf(out, "before forced GC: cache size %4d, live heap %6.1f MiB (background GC may already have evicted some)\n", cache.Len(), heapMiB())

	cycles, err := collect.Until(ctx, cfg.attempts, func() bool { return cache.Len() == len(kept) })
	if err != nil {
		return fmt.Errorf("cache size %d, want %d: %w", cache.Len(), len(kept), err)
	}
	fmt.Fprintf(out, "after forced GC:  cache size %4d, live heap %6.1f MiB (%d GC cycles)\n", cache.Len(), heapMiB(), cycles)

	hits := 0
	for _, img := range kept {
		if got, ok := cache.Get(img.Name); ok && got == img {
			hits++
		}
	}
	fmt.Fprintf(out, "kept images still served from cache: %d of %d\n", hits, len(kept))
	dropped := fmt.Sprintf("img-%04d", cfg.items-1)
	_, ok := cache.Get(dropped)
	fmt.Fprintf(out, "lookup of dropped %s: hit=%t\n", dropped, ok)
	runtime.KeepAlive(kept)
	return nil
}

func fill(cache *weakcache.Cache[string, image.Image], cfg config) []*image.Image {
	kept := make([]*image.Image, 0, cfg.keep)
	for id := range cfg.items {
		img := image.Render(id, cfg.size)
		cache.Put(img.Name, img)
		if id < cfg.keep {
			kept = append(kept, img)
		}
	}
	return kept
}

func heapMiB() float64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return float64(m.HeapAlloc) / (1 << 20)
}
