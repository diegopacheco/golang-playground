package spec

import (
	"bufio"
	"errors"
	"fmt"
	"go/token"
	"io"
	"strconv"
	"strings"
)

var ErrSyntax = errors.New("spec syntax")

type Kind string

const (
	String Kind = "string"
	Int    Kind = "int"
)

type Field struct {
	Name     string
	Kind     Kind
	Required bool
	Min      int
	HasMin   bool
	Max      int
	HasMax   bool
	Contains string
}

type Type struct {
	Name   string
	Fields []Field
}

func Parse(r io.Reader) ([]Type, error) {
	var types []Type
	sc := bufio.NewScanner(r)
	line := 0
	for sc.Scan() {
		line++
		words := strings.Fields(sc.Text())
		if len(words) == 0 {
			continue
		}
		if words[0] == "type" {
			if len(words) != 2 || !exported(words[1]) {
				return nil, fmt.Errorf("line %d: want \"type <ExportedName>\": %w", line, ErrSyntax)
			}
			types = append(types, Type{Name: words[1]})
			continue
		}
		if len(types) == 0 {
			return nil, fmt.Errorf("line %d: field before any type: %w", line, ErrSyntax)
		}
		f, err := parseField(words)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		last := &types[len(types)-1]
		last.Fields = append(last.Fields, f)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read spec: %w", err)
	}
	return types, nil
}

func parseField(words []string) (Field, error) {
	if len(words) < 2 || !exported(words[0]) {
		return Field{}, fmt.Errorf("want \"<ExportedName> <kind> [rules]\": %w", ErrSyntax)
	}
	f := Field{Name: words[0], Kind: Kind(words[1])}
	if f.Kind != String && f.Kind != Int {
		return Field{}, fmt.Errorf("field %s: unknown kind %q: %w", f.Name, words[1], ErrSyntax)
	}
	for _, rule := range words[2:] {
		key, val, _ := strings.Cut(rule, "=")
		switch {
		case key == "required" && f.Kind == String:
			f.Required = true
		case key == "contains" && f.Kind == String && val != "":
			f.Contains = val
		case key == "min" || key == "max":
			n, err := strconv.Atoi(val)
			if err != nil {
				return Field{}, fmt.Errorf("field %s: %s needs a number: %w", f.Name, key, ErrSyntax)
			}
			if key == "min" {
				f.Min, f.HasMin = n, true
			} else {
				f.Max, f.HasMax = n, true
			}
		default:
			return Field{}, fmt.Errorf("field %s: rule %q not allowed for %s: %w", f.Name, rule, f.Kind, ErrSyntax)
		}
	}
	return f, nil
}

func exported(name string) bool {
	return token.IsIdentifier(name) && token.IsExported(name)
}
