//go:build !pro

package edition

func Current() Plan {
	return Plan{Name: "free", Limit: 3, Features: []string{"export-csv"}}
}
