package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestRealHTTPFanOutCancelsInFlightRequestsOnFirstError(t *testing.T) {
	var out bytes.Buffer
	cfg := config{items: 12, limit: 4, fail: 4, slowEvery: 3, fast: 20 * time.Millisecond, slow: 3 * time.Second, timeout: 10 * time.Second}
	start := time.Now()
	if err := run(t.Context(), &out, cfg); err != nil {
		t.Fatal(err)
	}
	report := out.String()
	if took := time.Since(start); took > time.Second {
		t.Fatalf("run took %s, the 3s slow items must be canceled when item 4 fails", took)
	}
	for _, want := range []string{"/items/2   canceled", "failed 1,", "first error: fan-out: get /items/4: unexpected status 500", "max in flight: 4 (limit 4)"} {
		if !strings.Contains(report, want) {
			t.Fatalf("report misses %q:\n%s", want, report)
		}
	}
}
