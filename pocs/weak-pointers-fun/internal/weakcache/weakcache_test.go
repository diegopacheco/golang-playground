package weakcache

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/diegopacheco/golang-playground/pocs/weak-pointers-fun/internal/collect"
	"github.com/diegopacheco/golang-playground/pocs/weak-pointers-fun/internal/image"
)

const attempts = 100

func putDropped(c *Cache[string, image.Image], ids ...int) {
	for _, id := range ids {
		img := image.Render(id, 4096)
		c.Put(img.Name, img)
	}
}

func TestEntrySurvivesGCWhileTheCallerStillHoldsIt(t *testing.T) {
	c := New[string, image.Image]()
	img := image.Render(1, 4096)
	c.Put(img.Name, img)
	for range 5 {
		runtime.GC()
	}
	got, ok := c.Get(img.Name)
	if !ok || got != img {
		t.Fatalf("Get = %p, %v; a strongly referenced value must never be evicted", got, ok)
	}
	if c.Len() != 1 {
		t.Fatalf("Len = %d, want 1", c.Len())
	}
	runtime.KeepAlive(img)
}

func TestCleanupRemovesTheEntryAfterTheValueIsDropped(t *testing.T) {
	c := New[string, image.Image]()
	putDropped(c, 7)
	if _, err := collect.Until(t.Context(), attempts, func() bool { return c.Len() == 0 }); err != nil {
		t.Fatalf("map entry was never removed, so the cache would leak keys: %v", err)
	}
	if _, ok := c.Get("img-0007"); ok {
		t.Fatal("dropped value must not be served")
	}
}

func TestOnlyUnreachableValuesAreEvicted(t *testing.T) {
	tests := []struct {
		name    string
		total   int
		keepMod int
	}{
		{"half kept, half dropped", 20, 2},
		{"one in five kept", 50, 5},
		{"all kept", 10, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := New[string, image.Image]()
			var kept []*image.Image
			var dropped []int
			for id := range tt.total {
				if id%tt.keepMod == 0 {
					img := image.Render(id, 4096)
					c.Put(img.Name, img)
					kept = append(kept, img)
				} else {
					dropped = append(dropped, id)
				}
			}
			putDropped(c, dropped...)
			if _, err := collect.Until(t.Context(), attempts, func() bool { return c.Len() == len(kept) }); err != nil {
				t.Fatalf("Len = %d, want %d: %v", c.Len(), len(kept), err)
			}
			for _, img := range kept {
				if got, ok := c.Get(img.Name); !ok || got != img {
					t.Fatalf("%s was evicted while still referenced", img.Name)
				}
			}
			for _, id := range dropped {
				if _, ok := c.Get(fmt.Sprintf("img-%04d", id)); ok {
					t.Fatalf("img-%04d is still served after being dropped", id)
				}
			}
			runtime.KeepAlive(kept)
		})
	}
}

func TestCleanupOfAReplacedValueDoesNotEvictItsReplacement(t *testing.T) {
	c := New[string, image.Image]()
	putDropped(c, 3)
	fresh := image.Render(99, 4096)
	c.Put("img-0003", fresh)
	if _, err := collect.Until(t.Context(), attempts, func() bool {
		got, ok := c.Get("img-0003")
		return ok && got == fresh && c.Len() == 1
	}); err != nil {
		t.Fatalf("replacement lost: %v", err)
	}
	for range 5 {
		runtime.GC()
	}
	if got, ok := c.Get("img-0003"); !ok || got != fresh {
		t.Fatal("the stale cleanup for the old value deleted the new value under the same key")
	}
	runtime.KeepAlive(fresh)
}
