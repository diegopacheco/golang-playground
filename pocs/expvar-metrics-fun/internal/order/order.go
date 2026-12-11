package order

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
)

var (
	ErrNotFound = errors.New("order not found")
	ErrInvalid  = errors.New("invalid order")
)

const maxQuantity = 100

type Order struct {
	ID       string `json:"id"`
	Item     string `json:"item"`
	Quantity int    `json:"quantity"`
}

type Store struct {
	mu     sync.Mutex
	orders map[string]Order
	next   int
}

func NewStore() *Store {
	return &Store{orders: map[string]Order{}}
}

func (s *Store) Create(ctx context.Context, o Order) (Order, error) {
	if err := ctx.Err(); err != nil {
		return Order{}, fmt.Errorf("create order: %w", err)
	}
	if o.Item == "" || o.Quantity < 1 || o.Quantity > maxQuantity {
		return Order{}, fmt.Errorf("item is required and quantity must be 1 to %d: %w", maxQuantity, ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	o.ID = "ord-" + strconv.Itoa(s.next)
	s.orders[o.ID] = o
	return o, nil
}

func (s *Store) Get(ctx context.Context, id string) (Order, error) {
	if err := ctx.Err(); err != nil {
		return Order{}, fmt.Errorf("get order %s: %w", id, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[id]
	if !ok {
		return Order{}, fmt.Errorf("get order %s: %w", id, ErrNotFound)
	}
	return o, nil
}
