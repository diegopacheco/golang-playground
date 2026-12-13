package spec

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestParseReadsTypesFieldsAndRules(t *testing.T) {
	src := "type Customer\n  Name string required min=2\n\n  Age int min=18 max=130\ntype Tag\n  Label string contains=#\n"
	got, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	want := []Type{
		{Name: "Customer", Fields: []Field{
			{Name: "Name", Kind: String, Required: true, Min: 2, HasMin: true},
			{Name: "Age", Kind: Int, Min: 18, HasMin: true, Max: 130, HasMax: true},
		}},
		{Name: "Tag", Fields: []Field{{Name: "Label", Kind: String, Contains: "#"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Parse() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestParseRejectsSpecsThatWouldGenerateBrokenCode(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{"unknown kind has no Go type", "type A\n  X float\n"},
		{"contains makes no sense on int", "type A\n  X int contains=@\n"},
		{"required makes no sense on int", "type A\n  X int required\n"},
		{"min needs a number", "type A\n  X string min=two\n"},
		{"field before any type has no owner", "  X string\n"},
		{"unexported field is invisible to callers", "type A\n  x string\n"},
		{"unexported type is invisible to callers", "type a\n"},
		{"unknown rule would be silently ignored", "type A\n  X string unique\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tt.src))
			if !errors.Is(err, ErrSyntax) {
				t.Fatalf("Parse(%q) error = %v, want ErrSyntax", tt.src, err)
			}
		})
	}
}
