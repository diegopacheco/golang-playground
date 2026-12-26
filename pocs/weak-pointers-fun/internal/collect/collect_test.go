package collect

import (
	"context"
	"errors"
	"testing"
)

func TestUntilBoundsTheWaitSoTestsCannotHang(t *testing.T) {
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	tests := []struct {
		name       string
		ctx        context.Context
		readyAt    int
		wantCycles int
		wantErr    error
	}{
		{"ready immediately costs one GC cycle", t.Context(), 1, 1, nil},
		{"ready later returns the cycle it took", t.Context(), 3, 3, nil},
		{"never ready gives up after the attempt budget", t.Context(), 0, 4, ErrNotReached},
		{"canceled context stops waiting at once", canceled, 0, 1, context.Canceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			cycles, err := Until(tt.ctx, 4, func() bool {
				calls++
				return tt.readyAt > 0 && calls >= tt.readyAt
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if cycles != tt.wantCycles {
				t.Fatalf("cycles = %d, want %d", cycles, tt.wantCycles)
			}
		})
	}
}
