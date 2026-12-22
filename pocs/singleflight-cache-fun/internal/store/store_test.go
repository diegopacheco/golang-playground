package store

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestSlowStore(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		want    string
		wantErr error
	}{
		{"a known key costs the full delay", "user:1", "ana", nil},
		{"an unknown key is ErrNotFound so callers can tell it apart", "user:2", "", ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := NewSlow(100*time.Millisecond, map[string]string{"user:1": "ana"})
				start := time.Now()
				got, err := s.Get(t.Context(), tt.key)
				if got != tt.want || !errors.Is(err, tt.wantErr) {
					t.Fatalf("Get(%s) = %q, %v", tt.key, got, err)
				}
				if time.Since(start) != 100*time.Millisecond || s.Hits() != 1 {
					t.Fatalf("took %s with %d hits, every call must pay the delay and count one hit", time.Since(start), s.Hits())
				}
			})
		})
	}
}

func TestSlowStoreStopsOnCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewSlow(time.Hour, map[string]string{"k": "v"})
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
		defer cancel()
		if _, err := s.Get(ctx, "k"); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v, want DeadlineExceeded", err)
		}
	})
}
