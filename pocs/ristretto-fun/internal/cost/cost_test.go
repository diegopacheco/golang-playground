package cost

import (
	"fmt"
	"testing"
)

func items(n int, cost int64) []Item {
	out := make([]Item, n)
	for i := range out {
		out[i] = Item{Key: fmt.Sprintf("k%d-%d", cost, i), Cost: cost}
	}
	return out
}

func TestFill(t *testing.T) {
	tests := []struct {
		name     string
		items    []Item
		wantKept int
		maxKept  int
	}{
		{"cheap items all fit because the budget is cost, not entry count", items(50, 1), 50, 50},
		{"expensive items share the same budget so at most MaxCost/cost survive", items(50, 10), -1, 10},
		{"an item costing more than MaxCost is never stored even into an empty cache", items(1, 150), 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := Fill(100, tt.items)
			if err != nil {
				t.Fatal(err)
			}
			if result.Used > result.MaxCost {
				t.Fatalf("used cost %d exceeds MaxCost %d", result.Used, result.MaxCost)
			}
			if len(result.Kept) > tt.maxKept {
				t.Fatalf("kept %d items, want at most %d", len(result.Kept), tt.maxKept)
			}
			if tt.wantKept >= 0 && len(result.Kept) != tt.wantKept {
				t.Fatalf("kept %d items, want %d", len(result.Kept), tt.wantKept)
			}
			if len(result.Kept)+len(result.Dropped) != len(tt.items) {
				t.Fatalf("kept %d + dropped %d != offered %d", len(result.Kept), len(result.Dropped), len(tt.items))
			}
		})
	}
}

func TestFillEvictsToMakeRoomForAdmittedItems(t *testing.T) {
	result, err := Fill(100, append(items(20, 5), items(4, 20)...))
	if err != nil {
		t.Fatal(err)
	}
	if result.Evicted == 0 {
		t.Fatal("offered cost 180 against MaxCost 100 without any eviction")
	}
	if result.Used > 100 {
		t.Fatalf("used %d > 100", result.Used)
	}
}
