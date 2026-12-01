package report

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"text/tabwriter"
)

var Impls = []string{"swiss", "oamap", "sorted"}

var ErrMalformed = errors.New("malformed benchmark line")

type Result struct {
	Op       string
	Key      string
	Size     int
	Impl     string
	NsPerKey float64
}

var procSuffix = regexp.MustCompile(`-\d+$`)

func Parse(r io.Reader) ([]Result, error) {
	var out []Result
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "BenchmarkMaps/") {
			continue
		}
		res, err := parseLine(line)
		if err != nil {
			return nil, err
		}
		out = append(out, res)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read benchmark output: %w", err)
	}
	return out, nil
}

func parseLine(line string) (Result, error) {
	fields := strings.Fields(line)
	name := procSuffix.ReplaceAllString(strings.TrimPrefix(fields[0], "BenchmarkMaps/"), "")
	parts := strings.Split(name, "/")
	if len(parts) != 4 {
		return Result{}, fmt.Errorf("%w: name %q", ErrMalformed, fields[0])
	}
	size, err := strconv.Atoi(parts[2])
	if err != nil {
		return Result{}, fmt.Errorf("%w: size %q: %w", ErrMalformed, parts[2], err)
	}
	for i := 2; i+1 < len(fields); i += 2 {
		if fields[i+1] != "ns/key" {
			continue
		}
		v, err := strconv.ParseFloat(fields[i], 64)
		if err != nil {
			return Result{}, fmt.Errorf("%w: ns/key %q: %w", ErrMalformed, fields[i], err)
		}
		return Result{Op: parts[0], Key: parts[1], Size: size, Impl: parts[3], NsPerKey: v}, nil
	}
	return Result{}, fmt.Errorf("%w: no ns/key metric in %q", ErrMalformed, line)
}

type row struct {
	op, key string
	size    int
}

func Render(w io.Writer, results []Result) error {
	var order []row
	cells := map[row]map[string]float64{}
	for _, r := range results {
		k := row{r.Op, r.Key, r.Size}
		if cells[k] == nil {
			cells[k] = map[string]float64{}
			order = append(order, k)
		}
		cells[k][r.Impl] = r.NsPerKey
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintf(tw, "op\tkey\tsize\t%s\tbest\tswiss/oamap\t\n", strings.Join(Impls, "\t"))
	for _, k := range order {
		c := cells[k]
		fmt.Fprintf(tw, "%s\t%s\t%s\t", k.op, k.key, HumanSize(k.size))
		for _, impl := range Impls {
			if v, ok := c[impl]; ok {
				fmt.Fprintf(tw, "%.2f\t", v)
			} else {
				fmt.Fprint(tw, "-\t")
			}
		}
		fmt.Fprintf(tw, "%s\t%s\t\n", Best(c), ratio(c["swiss"], c["oamap"]))
	}
	if err := tw.Flush(); err != nil {
		return fmt.Errorf("write table: %w", err)
	}
	_, err := fmt.Fprintln(w, "values are ns/key, lower is better")
	return err
}

func Best(c map[string]float64) string {
	best := "-"
	for _, impl := range Impls {
		v, ok := c[impl]
		if ok && (best == "-" || v < c[best]) {
			best = impl
		}
	}
	return best
}

func ratio(a, b float64) string {
	if a == 0 || b == 0 {
		return "-"
	}
	return fmt.Sprintf("%.2fx", a/b)
}

func HumanSize(n int) string {
	switch {
	case n >= 1<<20 && n%(1<<20) == 0:
		return strconv.Itoa(n>>20) + "M"
	case n >= 1<<10 && n%(1<<10) == 0:
		return strconv.Itoa(n>>10) + "K"
	}
	return strconv.Itoa(n)
}
