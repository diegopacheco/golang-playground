package hub

import (
	"context"
	"sync"
	"time"
)

type Event struct {
	ID   int64
	Kind string
	Data string
}

type Hub struct {
	mu     sync.Mutex
	nextID int64
	buffer int
	subs   map[chan Event]struct{}
}

func New(buffer int) *Hub {
	return &Hub{buffer: buffer, subs: make(map[chan Event]struct{})}
}

func (h *Hub) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, h.buffer)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
	}
}

func (h *Hub) Publish(kind, data string) Event {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.nextID++
	ev := Event{ID: h.nextID, Kind: kind, Data: data}
	for ch := range h.subs {
		select {
		case ch <- ev:
		default:
		}
	}
	return ev
}

func (h *Hub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

func (h *Hub) Tick(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case t := <-ticker.C:
			h.Publish("tick", t.Format(time.TimeOnly))
		}
	}
}
