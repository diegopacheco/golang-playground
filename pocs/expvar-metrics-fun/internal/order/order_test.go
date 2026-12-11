package order

import (
	"errors"
	"sync"
	"testing"
)

func TestCreateValidates(t *testing.T) {
	tests := []struct {
		name string
		in   Order
		want error
	}{
		{"a normal order is stored", Order{Item: "book", Quantity: 2}, nil},
		{"an empty item is rejected", Order{Quantity: 1}, ErrInvalid},
		{"zero quantity is rejected", Order{Item: "book"}, ErrInvalid},
		{"quantity above the cap is rejected", Order{Item: "book", Quantity: 101}, ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewStore().Create(t.Context(), tt.in)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Create() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestCreateThenGetRoundTrips(t *testing.T) {
	s := NewStore()
	created, err := s.Create(t.Context(), Order{Item: "pen", Quantity: 3})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(t.Context(), created.ID)
	if err != nil || got != created {
		t.Fatalf("Get(%q) = %+v, %v, want %+v", created.ID, got, err, created)
	}
	if _, err := s.Get(t.Context(), "ord-999"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(missing) error = %v, want ErrNotFound", err)
	}
}

func TestConcurrentCreatesGetUniqueIDs(t *testing.T) {
	s := NewStore()
	var mu sync.Mutex
	ids := map[string]bool{}
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			o, err := s.Create(t.Context(), Order{Item: "x", Quantity: 1})
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			ids[o.ID] = true
			mu.Unlock()
		})
	}
	wg.Wait()
	if len(ids) != 50 {
		t.Fatalf("got %d unique ids for 50 creates", len(ids))
	}
}
