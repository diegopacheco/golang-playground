package sales

import (
	"errors"
	"strings"
	"testing"
)

func TestLoadRanksLinesByRevenueAndTotalsThem(t *testing.T) {
	rep, err := Load(strings.NewReader(`{"title":"t","rows":[
		{"region":"North","product":"Bolt","units":10,"price_cents":100},
		{"region":"South","product":"Gear","units":2,"price_cents":5000},
		{"region":"East","product":"Nut","units":10,"price_cents":100}]}`))
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, l := range rep.Lines {
		order = append(order, l.Region)
	}
	if got := strings.Join(order, ","); got != "South,East,North" {
		t.Fatalf("order = %s, want highest revenue first and ties by region", got)
	}
	if rep.Units != 22 || rep.RevenueCents != 12000 {
		t.Fatalf("units=%d revenue=%d, want 22 and 12000", rep.Units, rep.RevenueCents)
	}
}

func TestLoadRejectsBadInput(t *testing.T) {
	tests := []struct {
		name string
		in   string
	}{
		{"a report needs a title", `{"rows":[]}`},
		{"negative units would make revenue negative", `{"title":"t","rows":[{"region":"N","product":"P","units":-1,"price_cents":1}]}`},
		{"a row without a region cannot be grouped", `{"title":"t","rows":[{"product":"P","units":1,"price_cents":1}]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Load(strings.NewReader(tt.in)); !errors.Is(err, ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestLoadRejectsUnknownFieldsSoTyposAreNotIgnored(t *testing.T) {
	_, err := Load(strings.NewReader(`{"title":"t","rows":[{"region":"N","product":"P","unit":1,"price_cents":1}]}`))
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("err = %v, want an unknown field error", err)
	}
}
