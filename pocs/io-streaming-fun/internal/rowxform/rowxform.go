package rowxform

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

var ErrBadRow = errors.New("bad row")

var (
	inHeader  = []string{"id", "customer", "country", "amount_cents"}
	outHeader = []string{"id", "customer", "country", "amount_usd"}
)

func Copy(dst io.Writer, src io.Reader) (int, error) {
	r := csv.NewReader(src)
	r.ReuseRecord = true
	r.FieldsPerRecord = len(inHeader)
	w := csv.NewWriter(dst)
	header, err := r.Read()
	if err != nil {
		return 0, fmt.Errorf("read header: %w", err)
	}
	if !slices.Equal(header, inHeader) {
		return 0, fmt.Errorf("header %v: %w", header, ErrBadRow)
	}
	if err := w.Write(outHeader); err != nil {
		return 0, fmt.Errorf("write header: %w", err)
	}
	rows := 0
	for {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return rows, fmt.Errorf("read row %d: %w", rows+1, err)
		}
		if err := transform(record); err != nil {
			return rows, fmt.Errorf("row %d: %w", rows+1, err)
		}
		if err := w.Write(record); err != nil {
			return rows, fmt.Errorf("write row %d: %w", rows+1, err)
		}
		rows++
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return rows, fmt.Errorf("flush csv: %w", err)
	}
	return rows, nil
}

func transform(record []string) error {
	cents, err := strconv.Atoi(record[3])
	if err != nil || cents < 0 {
		return fmt.Errorf("amount %q: %w", record[3], ErrBadRow)
	}
	record[2] = strings.ToUpper(record[2])
	record[3] = fmt.Sprintf("%d.%02d", cents/100, cents%100)
	return nil
}
