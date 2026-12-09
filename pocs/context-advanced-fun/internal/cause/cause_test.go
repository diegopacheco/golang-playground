package cause

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func waitForCancel(seen *error) Task {
	return func(ctx context.Context) error {
		<-ctx.Done()
		*seen = context.Cause(ctx)
		return ctx.Err()
	}
}

func TestFirstFailureCancelsSiblingsWithTheRealReason(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var seen0, seen2 error
		err := FirstFailure(t.Context(),
			waitForCancel(&seen0),
			func(ctx context.Context) error {
				time.Sleep(10 * time.Millisecond)
				return ErrReplicaDown
			},
			waitForCancel(&seen2),
		)
		if !errors.Is(err, ErrReplicaDown) {
			t.Fatalf("got %v, want ErrReplicaDown: context.Canceled alone does not say what broke", err)
		}
		if err.Error() != "task 1: replica down" {
			t.Fatalf("got %q, want the first failing task, not a sibling that saw the cancel", err)
		}
		for _, s := range []error{seen0, seen2} {
			if !errors.Is(s, ErrReplicaDown) {
				t.Fatalf("sibling saw cause %v, want ErrReplicaDown", s)
			}
		}
	})
}

func TestFirstFailureReturnsNilWhenAllSucceed(t *testing.T) {
	ok := func(context.Context) error { return nil }
	if err := FirstFailure(t.Context(), ok, ok); err != nil {
		t.Fatalf("got %v, want nil", err)
	}
}

func TestWithBudget(t *testing.T) {
	tests := []struct {
		name     string
		takes    time.Duration
		wantSlow bool
	}{
		{"call over budget reports the custom cause and the deadline", 200 * time.Millisecond, true},
		{"call within budget is untouched", 20 * time.Millisecond, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				err := WithBudget(t.Context(), 50*time.Millisecond, func(ctx context.Context) error {
					select {
					case <-time.After(tt.takes):
						return nil
					case <-ctx.Done():
						return ctx.Err()
					}
				})
				if !tt.wantSlow {
					if err != nil {
						t.Fatalf("got %v, want nil", err)
					}
					return
				}
				if !errors.Is(err, ErrUpstreamSlow) || !errors.Is(err, context.DeadlineExceeded) {
					t.Fatalf("got %v, want both ErrUpstreamSlow and DeadlineExceeded so callers can match either", err)
				}
				if d := time.Since(start); d != 50*time.Millisecond {
					t.Fatalf("gave up after %s, want exactly the 50ms budget", d)
				}
			})
		})
	}
}

func TestWithBudgetKeepsCallErrorsThatAreNotTimeouts(t *testing.T) {
	errBadInput := errors.New("bad input")
	err := WithBudget(t.Context(), time.Second, func(context.Context) error { return errBadInput })
	if !errors.Is(err, errBadInput) || errors.Is(err, ErrUpstreamSlow) {
		t.Fatalf("got %v, want only errBadInput: a fast failure is not a slow upstream", err)
	}
}
