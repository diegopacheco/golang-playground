package codegen

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"github.com/diegopacheco/golang-playground/pocs/go-generate-fun/internal/spec"
)

func TestRenderedCodeTypeChecks(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{"every rule kind", "type A\n  Name string required min=1 max=9 contains=@\n  Age int min=0 max=9\n"},
		{"no strings import when no contains rule", "type A\n  Name string required\n"},
		{"no fmt or utf8 import when there are no rules", "type A\n  Name string\n  Age int\n"},
		{"several types in one file", "type A\n  X int min=1\ntype B\n  Y string max=3\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts, err := spec.Parse(strings.NewReader(tt.src))
			if err != nil {
				t.Fatal(err)
			}
			code, err := Render("p", "t.spec", ts)
			if err != nil {
				t.Fatal(err)
			}
			typeCheck(t, string(code))
		})
	}
}

func TestRenderedCodeHasAValidateMethodPerType(t *testing.T) {
	ts := []spec.Type{{Name: "A"}, {Name: "B"}}
	code, err := Render("p", "t.spec", ts)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"func (v A) Validate() error", "func (v B) Validate() error", "DO NOT EDIT"} {
		if !strings.Contains(string(code), want) {
			t.Errorf("generated code misses %q:\n%s", want, code)
		}
	}
}

func typeCheck(t *testing.T, code string) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "gen.go", code, 0)
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, code)
	}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	if _, err := conf.Check("p", fset, []*ast.File{f}, nil); err != nil {
		t.Fatalf("type check: %v\n%s", err, code)
	}
}
