package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/diegopacheco/golang-playground/pocs/go-generate-fun/internal/customer"
)

func TestRunPrintsGeneratedNamesAndValidation(t *testing.T) {
	tests := []struct {
		name string
		in   customer.Customer
		want []string
	}{
		{"valid customer", customer.Customer{Name: "Ada", Email: "a@b", Age: 30}, []string{"Pending", "next: Paid, Cancelled", "  valid"}},
		{"invalid customer lists each problem", customer.Customer{Name: "A", Email: "ab", Age: 3}, []string{"invalid: Name must be at least 2", "invalid: Email must contain", "invalid: Age must be at least 18"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := run(&out, tt.in); err != nil {
				t.Fatal(err)
			}
			for _, w := range tt.want {
				if !strings.Contains(out.String(), w) {
					t.Errorf("output misses %q:\n%s", w, out.String())
				}
			}
		})
	}
}
