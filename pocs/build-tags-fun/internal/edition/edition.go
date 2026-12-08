package edition

import (
	"math"
	"slices"
)

const Unlimited = math.MaxInt

type Plan struct {
	Name     string
	Limit    int
	Features []string
}

func (p Plan) Has(feature string) bool {
	return slices.Contains(p.Features, feature)
}

func (p Plan) Allowed(requested int) int {
	return min(requested, p.Limit)
}
