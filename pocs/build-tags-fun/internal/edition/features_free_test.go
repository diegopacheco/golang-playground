//go:build !pro

package edition

import "testing"

func TestFreeBuildHasNoProFeatures(t *testing.T) {
	p := Current()
	if p.Name != "free" {
		t.Fatalf("Name = %q, want free when built without -tags pro", p.Name)
	}
	if p.Allowed(10) != 3 {
		t.Errorf("Allowed(10) = %d, want 3 so the free cap holds", p.Allowed(10))
	}
	for _, f := range []string{"export-json", "audit-log"} {
		if p.Has(f) {
			t.Errorf("free build has pro feature %q", f)
		}
	}
}
