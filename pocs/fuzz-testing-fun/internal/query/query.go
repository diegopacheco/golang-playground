package query

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var (
	ErrEmptyKey  = errors.New("empty key")
	ErrBadEscape = errors.New("bad escape")
)

type Pair struct {
	Key   string
	Value string
}

func Parse(s string) ([]Pair, error) {
	if s == "" {
		return nil, nil
	}
	var out []Pair
	for i, part := range strings.Split(s, "&") {
		rawKey, rawValue, _ := strings.Cut(part, "=")
		key, err := unescape(rawKey)
		if err != nil {
			return nil, fmt.Errorf("pair %d key: %w", i+1, err)
		}
		if key == "" {
			return nil, fmt.Errorf("pair %d: %w", i+1, ErrEmptyKey)
		}
		value, err := unescape(rawValue)
		if err != nil {
			return nil, fmt.Errorf("pair %d value: %w", i+1, err)
		}
		out = append(out, Pair{Key: key, Value: value})
	}
	return out, nil
}

func Format(pairs []Pair) string {
	var b strings.Builder
	for i, p := range pairs {
		if i > 0 {
			b.WriteByte('&')
		}
		escape(&b, p.Key)
		b.WriteByte('=')
		escape(&b, p.Value)
	}
	return b.String()
}

func escape(b *strings.Builder, s string) {
	for i := range len(s) {
		switch c := s[i]; c {
		case '%', '&', '=':
			fmt.Fprintf(b, "%%%02X", c)
		default:
			b.WriteByte(c)
		}
	}
}

func unescape(s string) (string, error) {
	if !strings.Contains(s, "%") {
		return s, nil
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			b.WriteByte(s[i])
			continue
		}
		if i+2 >= len(s) {
			return "", fmt.Errorf("%q at byte %d: %w", s[i:], i, ErrBadEscape)
		}
		v, err := strconv.ParseUint(s[i+1:i+3], 16, 8)
		if err != nil {
			return "", fmt.Errorf("%q at byte %d: %w", s[i:i+3], i, ErrBadEscape)
		}
		b.WriteByte(byte(v))
		i += 2
	}
	return b.String(), nil
}
