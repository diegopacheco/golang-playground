package bench

import (
	"cmp"
	"flag"
	"strconv"
	"strings"
	"testing"

	"github.com/diegopacheco/golang-playground/pocs/swiss-map-bench/internal/keys"
)

var sizesFlag = flag.String("sizes", "8,1024,65536,1048576", "comma separated map sizes to benchmark")

var sink int

const deleteBatch = 1 << 16

func sizes(tb testing.TB) []int {
	var out []int
	for _, s := range strings.Split(*sizesFlag, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n <= 0 {
			tb.Fatalf("invalid size %q in -sizes", s)
		}
		out = append(out, n)
	}
	return out
}

type op string

const (
	opInsert  op = "insert"
	opHit     op = "hit"
	opMiss    op = "miss"
	opIterate op = "iterate"
	opDelete  op = "delete"
)

func BenchmarkMaps(b *testing.B) {
	for _, o := range []op{opInsert, opHit, opMiss, opIterate, opDelete} {
		b.Run(string(o), func(b *testing.B) {
			for _, n := range sizes(b) {
				runKey(b, o, "int64", Load("int64", n, keys.Int64s), Impls(cmp.Compare[int64]))
				runKey(b, o, "string", Load("string", n, keys.Strings), Impls(cmp.Compare[string]))
				runKey(b, o, "struct", Load("struct", n, keys.Pairs), Impls(keys.ComparePair))
			}
		})
	}
}

func runKey[K comparable](b *testing.B, o op, keyName string, d Dataset[K], impls []Impl[K]) {
	b.Run(keyName+"/"+strconv.Itoa(len(d.Hits)), func(b *testing.B) {
		for _, impl := range impls {
			b.Run(impl.Name, func(b *testing.B) {
				perKey := float64(1)
				switch o {
				case opInsert:
					insert(b, impl, d)
					perKey = float64(len(d.Hits))
				case opHit:
					lookup(b, impl.Build(d.Hits), d.Hits, true)
				case opMiss:
					lookup(b, impl.Build(d.Hits), d.Misses, false)
				case opIterate:
					iterate(b, impl.Build(d.Hits))
					perKey = float64(len(d.Hits))
				case opDelete:
					remove(b, impl, d)
				}
				b.ReportMetric(float64(b.Elapsed().Nanoseconds())/(float64(b.N)*perKey), "ns/key")
			})
		}
	})
}

func insert[K comparable](b *testing.B, impl Impl[K], d Dataset[K]) {
	for b.Loop() {
		sink += impl.Build(d.Hits).Len()
	}
}

func lookup[K comparable](b *testing.B, s Store[K], probe []K, wantFound bool) {
	i := 0
	for b.Loop() {
		v, ok := s.Get(probe[i])
		if ok != wantFound {
			b.Fatalf("Get found=%v, want %v", ok, wantFound)
		}
		sink += v
		i++
		if i == len(probe) {
			i = 0
		}
	}
}

func iterate[K comparable](b *testing.B, s Store[K]) {
	for b.Loop() {
		for _, v := range s.All() {
			sink += v
		}
	}
}

func remove[K comparable](b *testing.B, impl Impl[K], d Dataset[K]) {
	copies := buildCopies(impl, d.Hits)
	c, i := 0, 0
	for b.Loop() {
		copies[c].Delete(d.Hits[i])
		i++
		if i < len(d.Hits) {
			continue
		}
		i = 0
		c++
		if c == len(copies) {
			b.StopTimer()
			copies = buildCopies(impl, d.Hits)
			c = 0
			b.StartTimer()
		}
	}
}

func buildCopies[K comparable](impl Impl[K], hits []K) []Store[K] {
	copies := make([]Store[K], max(1, deleteBatch/len(hits)))
	for i := range copies {
		copies[i] = impl.Build(hits)
	}
	return copies
}

func TestImplsAnswerTheSameSoTimingsCompareEqualWork(t *testing.T) {
	d := Load("struct", 2000, keys.Pairs)
	impls := Impls(keys.ComparePair)
	stores := make([]Store[keys.Pair], len(impls))
	for i, impl := range impls {
		stores[i] = impl.Build(d.Hits)
	}
	for i, s := range stores {
		if s.Len() != len(d.Hits) {
			t.Fatalf("%s Len=%d, want %d", impls[i].Name, s.Len(), len(d.Hits))
		}
		for j, k := range d.Hits {
			if v, ok := s.Get(k); !ok || v != j {
				t.Fatalf("%s Get(%v)=%d,%v, want %d,true", impls[i].Name, k, v, ok, j)
			}
		}
		for _, k := range d.Misses {
			if _, ok := s.Get(k); ok {
				t.Fatalf("%s found miss key %v", impls[i].Name, k)
			}
		}
		sum := 0
		for _, v := range s.All() {
			sum += v
		}
		if want := len(d.Hits) * (len(d.Hits) - 1) / 2; sum != want {
			t.Fatalf("%s iterate sum=%d, want %d", impls[i].Name, sum, want)
		}
		for _, k := range d.Hits {
			s.Delete(k)
		}
		if s.Len() != 0 {
			t.Fatalf("%s Len after deleting all=%d, want 0", impls[i].Name, s.Len())
		}
	}
}

func TestDatasetHitsAndMissesAreDisjointSoMissLookupsNeverHit(t *testing.T) {
	d := Load("string", 5000, keys.Strings)
	seen := make(map[string]bool, len(d.Hits))
	for _, k := range d.Hits {
		seen[k] = true
	}
	if len(seen) != len(d.Hits) {
		t.Fatalf("hits contain duplicates: %d unique of %d", len(seen), len(d.Hits))
	}
	for _, k := range d.Misses {
		if seen[k] {
			t.Fatalf("miss key %q also in hits", k)
		}
	}
}
