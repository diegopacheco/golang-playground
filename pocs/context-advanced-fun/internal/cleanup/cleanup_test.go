package cleanup

import (
	"context"
	"testing"
	"testing/synctest"
)

func TestConnIsReleasedExactlyOnce(t *testing.T) {
	tests := []struct {
		name        string
		closeFirst  bool
		wantStopped bool
	}{
		{"cancel releases it and a later Close does nothing", false, false},
		{"Close stops the AfterFunc so a later cancel does nothing", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var p Pool
				ctx, cancel := context.WithCancel(t.Context())
				c := p.Acquire(ctx)
				if p.InUse() != 1 {
					t.Fatalf("in use %d, want 1", p.InUse())
				}
				var stopped bool
				if tt.closeFirst {
					stopped = c.Close()
					cancel()
				} else {
					cancel()
					synctest.Wait()
					if p.InUse() != 0 {
						t.Fatalf("in use %d after cancel, want 0: AfterFunc must clean up abandoned work", p.InUse())
					}
					stopped = c.Close()
				}
				synctest.Wait()
				if stopped != tt.wantStopped {
					t.Fatalf("Close = %v, want %v", stopped, tt.wantStopped)
				}
				if p.InUse() != 0 {
					t.Fatalf("in use %d, want 0: a double release would go negative", p.InUse())
				}
			})
		})
	}
}
