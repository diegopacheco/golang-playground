package edition

import "testing"

func TestAllowedCapsAtTheLimit(t *testing.T) {
	tests := []struct {
		name      string
		limit     int
		requested int
		want      int
	}{
		{"under the limit keeps every project", 3, 2, 2},
		{"over the limit is capped so free users cannot exceed it", 3, 10, 3},
		{"unlimited never caps", Unlimited, 1_000_000, 1_000_000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Plan{Limit: tt.limit}).Allowed(tt.requested); got != tt.want {
				t.Errorf("Allowed(%d) with limit %d = %d, want %d", tt.requested, tt.limit, got, tt.want)
			}
		})
	}
}
