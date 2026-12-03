package dashboard

import (
	"slices"
	"testing"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/tui-git-dashboard/internal/git"
	"github.com/diegopacheco/golang-playground/pocs/tui-git-dashboard/internal/scan"
)

func fixture() []scan.Repo {
	base := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	return []scan.Repo{
		{Path: "charlie", Status: git.Status{Dirty: 0, Ahead: 1, Behind: 0, HasCommits: true, CommitTime: base.Add(-48 * time.Hour)}},
		{Path: "alpha", Status: git.Status{Dirty: 3, Ahead: 0, Behind: 2, HasCommits: true, CommitTime: base}},
		{Path: "bravo", Status: git.Status{Dirty: 3, Ahead: 4, Behind: 0, HasCommits: true, CommitTime: base.Add(-time.Hour)}},
		{Path: "delta", Status: git.Status{}},
	}
}

func names(repos []scan.Repo) []string {
	var out []string
	for _, r := range repos {
		out = append(out, r.Path)
	}
	return out
}

func TestSort(t *testing.T) {
	tests := []struct {
		name string
		key  SortKey
		desc bool
		want []string
	}{
		{"name ascending is the stable default listing", SortName, false, []string{"alpha", "bravo", "charlie", "delta"}},
		{"most changes first surfaces repos with uncommitted work, ties by name", SortDirty, true, []string{"alpha", "bravo", "charlie", "delta"}},
		{"most ahead first shows what still needs a push", SortAhead, true, []string{"bravo", "charlie", "alpha", "delta"}},
		{"most behind first shows what needs a pull", SortBehind, true, []string{"alpha", "bravo", "charlie", "delta"}},
		{"age ascending puts the most recently touched repo first and repos without commits last", SortAge, false, []string{"alpha", "bravo", "charlie", "delta"}},
		{"age descending surfaces the stalest repos first", SortAge, true, []string{"delta", "charlie", "bravo", "alpha"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := names(Sort(fixture(), tt.key, tt.desc)); !slices.Equal(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSortDoesNotMutateTheScanResult(t *testing.T) {
	in := fixture()
	Sort(in, SortName, false)
	if in[0].Path != "charlie" {
		t.Fatal("Sort reordered its input")
	}
}
