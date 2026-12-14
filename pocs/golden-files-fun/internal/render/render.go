package render

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/diegopacheco/golang-playground/pocs/golden-files-fun/internal/sales"
)

var ErrUnknownFormat = errors.New("unknown format")

type Format int

const (
	Text Format = iota
	Markdown
)

func ParseFormat(s string) (Format, error) {
	switch s {
	case "text":
		return Text, nil
	case "md":
		return Markdown, nil
	}
	return 0, fmt.Errorf("%q, want text or md: %w", s, ErrUnknownFormat)
}

func Write(w io.Writer, f Format, rep sales.Report) error {
	if f == Markdown {
		return markdown(w, rep)
	}
	return text(w, rep)
}

func text(w io.Writer, rep sales.Report) error {
	fmt.Fprintf(w, "%s\n\n", rep.Title)
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(tw, "region\tproduct\tunits\tunit price\trevenue\t")
	for _, l := range rep.Lines {
		fmt.Fprintf(tw, "%s\t%s\t%d\t%s\t%s\t\n", l.Region, l.Product, l.Units, money(l.PriceCents), money(l.RevenueCents))
	}
	fmt.Fprintf(tw, "total\t\t%d\t\t%s\t\n", rep.Units, money(rep.RevenueCents))
	if err := tw.Flush(); err != nil {
		return fmt.Errorf("write text report: %w", err)
	}
	return nil
}

func markdown(w io.Writer, rep sales.Report) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", rep.Title)
	b.WriteString("| Region | Product | Units | Unit price | Revenue |\n")
	b.WriteString("|---|---|--:|--:|--:|\n")
	for _, l := range rep.Lines {
		fmt.Fprintf(&b, "| %s | %s | %d | %s | %s |\n", cell(l.Region), cell(l.Product), l.Units, money(l.PriceCents), money(l.RevenueCents))
	}
	fmt.Fprintf(&b, "| **Total** | | %d | | %s |\n", rep.Units, money(rep.RevenueCents))
	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("write markdown report: %w", err)
	}
	return nil
}

func cell(s string) string {
	return strings.ReplaceAll(s, "|", "\\|")
}

func money(cents int64) string {
	return fmt.Sprintf("$%d.%02d", cents/100, cents%100)
}
