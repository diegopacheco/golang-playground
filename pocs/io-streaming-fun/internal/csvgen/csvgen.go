package csvgen

import (
	"encoding/csv"
	"fmt"
	"io"
	"math/rand/v2"
	"strconv"
)

var Header = []string{"id", "customer", "country", "amount_cents"}

var countries = []string{"br", "us", "de", "jp", "in", "mx", "fr", "ca"}

func Write(w io.Writer, rows int, seed uint64) error {
	rng := rand.New(rand.NewPCG(seed, seed))
	cw := csv.NewWriter(w)
	if err := cw.Write(Header); err != nil {
		return fmt.Errorf("write header: %w", err)
	}
	record := make([]string, len(Header))
	for i := range rows {
		record[0] = strconv.Itoa(i + 1)
		record[1] = "customer-" + strconv.Itoa(rng.IntN(50000))
		record[2] = countries[rng.IntN(len(countries))]
		record[3] = strconv.Itoa(rng.IntN(1_000_000))
		if err := cw.Write(record); err != nil {
			return fmt.Errorf("write row %d: %w", i+1, err)
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return fmt.Errorf("flush csv: %w", err)
	}
	return nil
}
