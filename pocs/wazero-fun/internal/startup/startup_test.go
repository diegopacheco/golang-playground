package startup

import (
	"context"
	"testing"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/wazero-fun/internal/guest"
	"github.com/diegopacheco/golang-playground/pocs/wazero-fun/internal/host"
)

func TestMeasure(t *testing.T) {
	tests := []struct {
		name    string
		target  Target
		wantErr bool
	}{
		{"rust sum module needs no wasi or host imports so wazero loads plain modules too", Target{Name: "sum", Wasm: guest.Sum, Function: "sum"}, false},
		{"go guest is measured through its add export", Target{Name: "go", Wasm: guest.Wasm, Function: "add"}, false},
		{"unknown function fails so a broken target never reports a fake timing", Target{Name: "sum", Wasm: guest.Sum, Function: "nope"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report, err := Measure(context.Background(), tt.target, host.Interpreter, 1, 10)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && (report.Load <= 0 || report.PerCall <= 0) {
				t.Fatalf("report %+v has empty timings", report)
			}
		})
	}
}

func TestMeasureRejectsZeroRuns(t *testing.T) {
	if _, err := Measure(context.Background(), Target{Wasm: guest.Sum, Function: "sum"}, host.Compiler, 0, 1); err == nil {
		t.Fatal("want error because a median of zero runs is undefined")
	}
}

func TestMedianPicksTheMiddle(t *testing.T) {
	if got := median([]time.Duration{9, 1, 5}); got != 5 {
		t.Fatalf("median = %d, want 5 so one slow outlier does not skew the report", got)
	}
}
