package audit

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func slowWork(ctx context.Context) error {
	select {
	case <-time.After(time.Second):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestAuditIsWrittenAfterTheRequestIsCancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		log := NewLog(50 * time.Millisecond)
		ctx, cancel := context.WithCancel(WithRequestID(t.Context(), "req-42"))
		time.AfterFunc(10*time.Millisecond, cancel)
		err := Handle(ctx, log, "refund", time.Second, slowWork)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v, want the work error context.Canceled", err)
		}
		got := log.Entries()
		if len(got) != 1 {
			t.Fatalf("got %d entries, want 1: the audit write must survive the request cancel", len(got))
		}
		want := Entry{RequestID: "req-42", Action: "refund", Outcome: "context canceled"}
		if got[0] != want {
			t.Fatalf("got %+v, want %+v: WithoutCancel must keep the request values", got[0], want)
		}
	})
}

func TestAuditStillHasItsOwnDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		log := NewLog(time.Hour)
		start := time.Now()
		err := Handle(t.Context(), log, "refund", 2*time.Second, func(context.Context) error { return nil })
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("got %v, want DeadlineExceeded: a detached write must not hang forever", err)
		}
		if d := time.Since(start); d != 2*time.Second {
			t.Fatalf("gave up after %s, want the 2s audit budget", d)
		}
		if len(log.Entries()) != 0 {
			t.Fatal("timed out write must not be recorded")
		}
	})
}
