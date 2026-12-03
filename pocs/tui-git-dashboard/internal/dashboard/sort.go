package dashboard

import (
	"cmp"
	"slices"

	"github.com/diegopacheco/golang-playground/pocs/tui-git-dashboard/internal/scan"
)

type SortKey int

const (
	SortName SortKey = iota
	SortDirty
	SortAhead
	SortBehind
	SortAge
)

func (k SortKey) String() string {
	return [...]string{"name", "dirty", "ahead", "behind", "age"}[k]
}

func (k SortKey) defaultDesc() bool {
	return k == SortDirty || k == SortAhead || k == SortBehind
}

func Sort(repos []scan.Repo, key SortKey, desc bool) []scan.Repo {
	out := slices.Clone(repos)
	slices.SortStableFunc(out, func(a, b scan.Repo) int {
		c := compare(a, b, key)
		if desc {
			c = -c
		}
		if c != 0 {
			return c
		}
		return cmp.Compare(a.Path, b.Path)
	})
	return out
}

func compare(a, b scan.Repo, key SortKey) int {
	switch key {
	case SortDirty:
		return cmp.Compare(a.Status.Dirty, b.Status.Dirty)
	case SortAhead:
		return cmp.Compare(a.Status.Ahead, b.Status.Ahead)
	case SortBehind:
		return cmp.Compare(a.Status.Behind, b.Status.Behind)
	case SortAge:
		return b.Status.CommitTime.Compare(a.Status.CommitTime)
	}
	return cmp.Compare(a.Path, b.Path)
}
