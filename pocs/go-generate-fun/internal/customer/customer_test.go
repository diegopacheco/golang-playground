package customer_test

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/diegopacheco/golang-playground/pocs/go-generate-fun/internal/codegen"
	"github.com/diegopacheco/golang-playground/pocs/go-generate-fun/internal/customer"
	"github.com/diegopacheco/golang-playground/pocs/go-generate-fun/internal/spec"
)

func TestGeneratedValidate(t *testing.T) {
	tests := []struct {
		name string
		in   customer.Customer
		want []string
	}{
		{"a full valid customer passes", customer.Customer{Name: "Ada", Email: "ada@mail.test", Age: 36}, nil},
		{"empty name breaks required and min", customer.Customer{Email: "a@b", Age: 20}, []string{"Name is required", "Name must be at least 2 characters"}},
		{"min counts runes so accented names are not cut short", customer.Customer{Name: "Zoë", Email: "z@b", Age: 20}, nil},
		{"one rune is below min 2", customer.Customer{Name: "é", Email: "z@b", Age: 20}, []string{"Name must be at least 2 characters"}},
		{"email without @ is rejected", customer.Customer{Name: "Ada", Email: "ada.mail", Age: 36}, []string{"Email must contain \"@\""}},
		{"minors are rejected", customer.Customer{Name: "Ada", Email: "a@b", Age: 17}, []string{"Age must be at least 18"}},
		{"ages above max are rejected", customer.Customer{Name: "Ada", Email: "a@b", Age: 131}, []string{"Age must be at most 130"}},
		{"every broken field is reported at once", customer.Customer{Age: 5}, []string{"Name is required", "Name must be at least 2", "Email is required", "Email must contain", "Age must be at least 18"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.in.Validate()
			if tt.want == nil {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, customer.ErrInvalid) {
				t.Fatalf("Validate() = %v, want ErrInvalid", err)
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q misses %q", err, w)
				}
			}
			if got := strings.Count(err.Error(), "\n") + 1; got != len(tt.want) {
				t.Errorf("got %d errors, want %d: %q", got, len(tt.want), err)
			}
		})
	}
}

func TestGeneratedFileMatchesTheSpec(t *testing.T) {
	f, err := os.Open("customer.spec")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	types, err := spec.Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	want, err := codegen.Render("customer", "customer.spec", types)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("customer_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("customer_gen.go is stale, run go generate ./...")
	}
}
