//go:build pro

package edition

func Current() Plan {
	return Plan{Name: "pro", Limit: Unlimited, Features: []string{"export-csv", "export-json", "audit-log"}}
}
