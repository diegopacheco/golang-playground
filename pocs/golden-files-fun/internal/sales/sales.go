package sales

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
)

var ErrInvalid = errors.New("invalid sales input")

type Row struct {
	Region     string `json:"region"`
	Product    string `json:"product"`
	Units      int64  `json:"units"`
	PriceCents int64  `json:"price_cents"`
}

type Line struct {
	Row
	RevenueCents int64
}

type Report struct {
	Title        string
	Lines        []Line
	Units        int64
	RevenueCents int64
}

type input struct {
	Title string `json:"title"`
	Rows  []Row  `json:"rows"`
}

func Load(r io.Reader) (Report, error) {
	var in input
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return Report{}, fmt.Errorf("decode sales json: %w", err)
	}
	if in.Title == "" {
		return Report{}, fmt.Errorf("title is empty: %w", ErrInvalid)
	}
	for i, row := range in.Rows {
		if row.Region == "" || row.Product == "" || row.Units < 0 || row.PriceCents < 0 {
			return Report{}, fmt.Errorf("row %d %+v: %w", i+1, row, ErrInvalid)
		}
	}
	return summarize(in), nil
}

func summarize(in input) Report {
	rep := Report{Title: in.Title, Lines: make([]Line, 0, len(in.Rows))}
	for _, row := range in.Rows {
		l := Line{Row: row, RevenueCents: row.Units * row.PriceCents}
		rep.Lines = append(rep.Lines, l)
		rep.Units += l.Units
		rep.RevenueCents += l.RevenueCents
	}
	slices.SortStableFunc(rep.Lines, func(a, b Line) int {
		return cmp.Or(cmp.Compare(b.RevenueCents, a.RevenueCents), cmp.Compare(a.Region, b.Region), cmp.Compare(a.Product, b.Product))
	})
	return rep
}
