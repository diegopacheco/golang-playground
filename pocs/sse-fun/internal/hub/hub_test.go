package hub

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestEverySubscriberGetsEachPublishedEventInOrder(t *testing.T) {
	h := New(4)
	a, unsubA := h.Subscribe()
	defer unsubA()
	b, unsubB := h.Subscribe()
	defer unsubB()
	h.Publish("message", "one")
	h.Publish("message", "two")
	for _, ch := range []<-chan Event{a, b} {
		first, second := <-ch, <-ch
		if first.Data != "one" || second.Data != "two" || second.ID != first.ID+1 {
			t.Fatalf("got %+v then %+v, want one then two with growing ids", first, second)
		}
	}
}

func TestUnsubscribeStopsDeliveryAndDropsTheClient(t *testing.T) {
	h := New(4)
	ch, unsubscribe := h.Subscribe()
	if h.Count() != 1 {
		t.Fatalf("Count = %d after subscribe, want 1", h.Count())
	}
	unsubscribe()
	unsubscribe()
	h.Publish("message", "late")
	if h.Count() != 0 {
		t.Fatalf("Count = %d after unsubscribe, want 0", h.Count())
	}
	select {
	case ev := <-ch:
		t.Fatalf("got %+v after unsubscribe", ev)
	default:
	}
}

func TestSlowSubscriberDoesNotBlockPublish(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := New(1)
		_, unsubscribe := h.Subscribe()
		defer unsubscribe()
		done := make(chan struct{})
		go func() {
			for range 10 {
				h.Publish("message", "x")
			}
			close(done)
		}()
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("Publish blocked on a subscriber that never reads")
		}
	})
}

func TestTickPublishesOnScheduleAndStopsWithContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := New(16)
		ch, unsubscribe := h.Subscribe()
		defer unsubscribe()
		ctx, cancel := context.WithCancel(t.Context())
		go h.Tick(ctx, time.Second)
		time.Sleep(5*time.Second + time.Millisecond)
		synctest.Wait()
		if got := len(ch); got != 5 {
			t.Fatalf("got %d ticks in 5s, want 5", got)
		}
		cancel()
		synctest.Wait()
		time.Sleep(3 * time.Second)
		if got := len(ch); got != 5 {
			t.Fatalf("got %d ticks after cancel, want the ticker stopped at 5", got)
		}
	})
}
