package entries

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"unique"
)

var ErrMalformed = errors.New("malformed log line")

type Plain struct {
	Host  string
	Level string
}

type Interned struct {
	Host  unique.Handle[string]
	Level unique.Handle[string]
}

func ParsePlain(r io.Reader) ([]Plain, error) {
	var out []Plain
	err := scan(r, func(host, level []byte) {
		out = append(out, Plain{Host: string(host), Level: string(level)})
	})
	return out, err
}

func ParseInterned(r io.Reader) ([]Interned, error) {
	var out []Interned
	err := scan(r, func(host, level []byte) {
		out = append(out, Interned{Host: unique.Make(string(host)), Level: unique.Make(string(level))})
	})
	return out, err
}

func Intern(p Plain) Interned {
	return Interned{Host: unique.Make(p.Host), Level: unique.Make(p.Level)}
}

func CountPlain(es []Plain, want Plain) int {
	n := 0
	for _, e := range es {
		if e == want {
			n++
		}
	}
	return n
}

func CountInterned(es []Interned, want Interned) int {
	n := 0
	for _, e := range es {
		if e == want {
			n++
		}
	}
	return n
}

func scan(r io.Reader, emit func(host, level []byte)) error {
	sc := bufio.NewScanner(r)
	line := 0
	for sc.Scan() {
		line++
		host, rest, ok := bytes.Cut(sc.Bytes(), []byte{' '})
		level, _, _ := bytes.Cut(rest, []byte{' '})
		if !ok || len(host) == 0 || len(level) == 0 {
			return fmt.Errorf("line %d: %w", line, ErrMalformed)
		}
		emit(host, level)
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("scan log: %w", err)
	}
	return nil
}
