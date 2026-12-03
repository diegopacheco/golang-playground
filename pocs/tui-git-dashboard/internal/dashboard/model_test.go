package dashboard

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/diegopacheco/golang-playground/pocs/tui-git-dashboard/internal/git"
	"github.com/diegopacheco/golang-playground/pocs/tui-git-dashboard/internal/scan"
)

var now = time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)

func staticLoader(repos []scan.Repo, err error) (Loader, *int) {
	calls := 0
	return func(context.Context) ([]scan.Repo, error) {
		calls++
		return repos, err
	}, &calls
}

func loaded(t *testing.T, repos []scan.Repo) Model {
	t.Helper()
	load, _ := staticLoader(repos, nil)
	m := New(context.Background(), "projects", load, func() time.Time { return now })
	next, _ := m.Update(m.Init()())
	return next.(Model)
}

func press(m Model, keys ...string) (Model, tea.Cmd) {
	var cmd tea.Cmd
	var next tea.Model = m
	for _, k := range keys {
		next, cmd = next.Update(keyMsg(k))
	}
	return next.(Model), cmd
}

func TestRefreshIsIgnoredWhileAScanIsRunningSoGitIsNotHammered(t *testing.T) {
	load, calls := staticLoader(nil, nil)
	m := New(context.Background(), "projects", load, time.Now)
	if _, cmd := press(m, "r"); cmd != nil {
		t.Fatal("refresh during the initial scan started a second scan")
	}
	next, _ := m.Update(m.Init()())
	m, cmd := press(next.(Model), "r")
	if cmd == nil || !m.loading {
		t.Fatal("refresh after a finished scan must start a new scan")
	}
	cmd()
	if *calls != 2 {
		t.Fatalf("loader calls = %d, want 2", *calls)
	}
}

func TestSortKeys(t *testing.T) {
	tests := []struct {
		name     string
		keys     []string
		wantKey  SortKey
		wantDesc bool
	}{
		{"dirty starts with the most changes because that is what needs attention", []string{"d"}, SortDirty, true},
		{"pressing the same key twice flips the direction", []string{"d", "d"}, SortDirty, false},
		{"switching keys resets to the natural direction of the new key", []string{"d", "d", "t"}, SortAge, false},
		{"name goes back to alphabetical", []string{"b", "n"}, SortName, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := press(loaded(t, fixture()), tt.keys...)
			if m.key != tt.wantKey || m.desc != tt.wantDesc {
				t.Fatalf("sort = %v desc=%v, want %v desc=%v", m.key, m.desc, tt.wantKey, tt.wantDesc)
			}
		})
	}
}

func TestCursorScrollsTheWindowSoLongListsStayNavigable(t *testing.T) {
	var repos []scan.Repo
	for i := range 30 {
		repos = append(repos, scan.Repo{Path: fmt.Sprintf("repo-%02d", i)})
	}
	m := loaded(t, repos)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: chromeRows + 4})
	m, _ = press(next.(Model), "down", "down", "down", "down", "down", "down", "down", "down", "down", "down")
	if m.cursor != 10 || m.offset != 7 {
		t.Fatalf("cursor=%d offset=%d, want 10 and 7", m.cursor, m.offset)
	}
	out := ansi.Strip(m.Render())
	if !strings.Contains(out, "repo-10") || strings.Contains(out, "repo-06") {
		t.Fatalf("window does not follow the cursor:\n%s", out)
	}
	m, _ = press(m, "G")
	if m.cursor != 29 || m.offset != 26 {
		t.Fatalf("end: cursor=%d offset=%d, want 29 and 26", m.cursor, m.offset)
	}
	m, _ = press(m, "up", "g")
	if m.cursor != 0 || m.offset != 0 {
		t.Fatalf("home: cursor=%d offset=%d", m.cursor, m.offset)
	}
}

func TestQuitKeysEndTheProgram(t *testing.T) {
	for _, k := range []string{"q", "esc"} {
		_, cmd := press(loaded(t, nil), k)
		if cmd == nil {
			t.Fatalf("%s returned no command", k)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatalf("%s did not quit", k)
		}
	}
}

func TestRenderExplainsEachRepoState(t *testing.T) {
	repos := []scan.Repo{
		{Path: "billing-api", Status: git.Status{Branch: "main", Upstream: "origin/main", Ahead: 2, Behind: 1, Dirty: 3, HasCommits: true, Subject: "add invoices", CommitTime: now.Add(-2 * time.Hour)}},
		{Path: "alpha-service", Status: git.Status{Branch: "main"}},
		{Path: "ledger", Status: git.Status{Branch: "main", Upstream: "origin/main", HasCommits: true, Subject: "x", CommitTime: now.Add(-3 * 24 * time.Hour)}},
		{Path: "broken", Err: errors.New("git status: fatal: not a git repository: exit status 128")},
	}
	out := ansi.Strip(loaded(t, repos).Render())
	for _, want := range []string{"↑2 ↓1", "● 3", "2h ago", "no commits yet", "local only", "never", "= in sync", "✓ clean", "3d ago", "error", "4 repos", "1 dirty", "1 behind"} {
		if !strings.Contains(out, want) {
			t.Errorf("render is missing %q", want)
		}
	}
	if t.Failed() {
		t.Log(out)
	}
}

func TestRenderShowsAScanFailureInsteadOfAnEmptyTable(t *testing.T) {
	load, _ := staticLoader(nil, errors.New("discover repos: permission denied"))
	m := New(context.Background(), "projects", load, time.Now)
	next, _ := m.Update(m.Init()())
	if out := ansi.Strip(next.(Model).Render()); !strings.Contains(out, "scan failed: discover repos: permission denied") {
		t.Fatalf("missing failure text:\n%s", out)
	}
}

func TestCaptureProducesEveryScreen(t *testing.T) {
	load, _ := staticLoader(fixture(), nil)
	shots, err := Capture(context.Background(), "projects", load, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	if len(shots) != 7 {
		t.Fatalf("got %d shots, want 7", len(shots))
	}
	if !strings.Contains(ansi.Strip(shots[0].Content), "scanning") {
		t.Fatal("first shot must show the scanning state")
	}
}
