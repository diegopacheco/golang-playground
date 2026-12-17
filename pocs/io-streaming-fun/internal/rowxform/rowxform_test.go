package rowxform

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestCopyTransformsEveryRow(t *testing.T) {
	in := "id,customer,country,amount_cents\n1,ana,br,12345\n2,bob,us,7\n"
	want := "id,customer,country,amount_usd\n1,ana,BR,123.45\n2,bob,US,0.07\n"
	var out bytes.Buffer
	rows, err := Copy(&out, strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if rows != 2 || out.String() != want {
		t.Fatalf("rows=%d out=%q, want 2 and %q", rows, out.String(), want)
	}
}

func TestCopyRejectsBadInput(t *testing.T) {
	tests := []struct {
		name  string
		input string
		bad   bool
	}{
		{"unknown header means the columns would be mislabeled", "id,name,country,amount\n1,ana,br,1\n", true},
		{"amount that is not a number cannot become dollars", "id,customer,country,amount_cents\n1,ana,br,abc\n", true},
		{"negative amount is a corrupt order", "id,customer,country,amount_cents\n1,ana,br,-5\n", true},
		{"short row is caught by csv field count", "id,customer,country,amount_cents\n1,ana\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Copy(&bytes.Buffer{}, strings.NewReader(tt.input))
			if err == nil {
				t.Fatal("want an error, got nil")
			}
			if tt.bad && !errors.Is(err, ErrBadRow) {
				t.Fatalf("got %v, want ErrBadRow", err)
			}
		})
	}
}
