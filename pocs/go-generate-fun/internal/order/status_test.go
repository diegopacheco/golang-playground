package order

import "testing"

func TestStringUsesTheGeneratedNames(t *testing.T) {
	tests := []struct {
		in   Status
		want string
	}{
		{StatusPending, "Pending"},
		{StatusPaid, "Paid"},
		{StatusShipped, "Shipped"},
		{StatusDelivered, "Delivered"},
		{StatusCancelled, "Cancelled"},
		{Status(99), "Status(99)"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := tt.in.String(); got != tt.want {
				t.Errorf("String() = %q, want %q: stringer output is stale or -trimprefix was dropped", got, tt.want)
			}
		})
	}
}

func TestEveryStatusHasADistinctName(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range All() {
		name := s.String()
		if seen[name] {
			t.Fatalf("name %q used twice", name)
		}
		seen[name] = true
	}
	if len(seen) != len(All()) {
		t.Fatalf("got %d names for %d statuses", len(seen), len(All()))
	}
}

func TestCanMoveTo(t *testing.T) {
	tests := []struct {
		name     string
		from, to Status
		want     bool
	}{
		{"a pending order can be paid", StatusPending, StatusPaid, true},
		{"a pending order cannot ship before payment", StatusPending, StatusShipped, false},
		{"a paid order can still be cancelled", StatusPaid, StatusCancelled, true},
		{"a shipped order cannot be cancelled", StatusShipped, StatusCancelled, false},
		{"a delivered order is final", StatusDelivered, StatusPending, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.from.CanMoveTo(tt.to); got != tt.want {
				t.Errorf("%s.CanMoveTo(%s) = %v, want %v", tt.from, tt.to, got, tt.want)
			}
		})
	}
}
