//go:build pro

package edition

import "testing"

func TestProBuildUnlocksEverything(t *testing.T) {
	p := Current()
	if p.Name != "pro" {
		t.Fatalf("Name = %q, want pro when built with -tags pro", p.Name)
	}
	if p.Allowed(10) != 10 {
		t.Errorf("Allowed(10) = %d, want 10 because pro has no cap", p.Allowed(10))
	}
	for _, f := range []string{"export-csv", "export-json", "audit-log"} {
		if !p.Has(f) {
			t.Errorf("pro build misses feature %q", f)
		}
	}
}
