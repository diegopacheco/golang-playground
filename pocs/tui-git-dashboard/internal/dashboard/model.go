package dashboard

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/diegopacheco/golang-playground/pocs/tui-git-dashboard/internal/scan"
)

const (
	defaultWidth  = 120
	defaultHeight = 24
	chromeRows    = 8
)

type Loader func(ctx context.Context) ([]scan.Repo, error)

type loadedMsg struct {
	repos []scan.Repo
	err   error
	took  time.Duration
}

type Model struct {
	ctx     context.Context
	load    Loader
	root    string
	now     func() time.Time
	repos   []scan.Repo
	key     SortKey
	desc    bool
	loading bool
	err     error
	took    time.Duration
	cursor  int
	offset  int
	width   int
	height  int
}

func New(ctx context.Context, root string, load Loader, now func() time.Time) Model {
	return Model{ctx: ctx, root: root, load: load, now: now, loading: true, width: defaultWidth, height: defaultHeight}
}

func (m Model) Init() tea.Cmd {
	return m.loadCmd()
}

func (m Model) loadCmd() tea.Cmd {
	return func() tea.Msg {
		start := time.Now()
		repos, err := m.load(m.ctx)
		return loadedMsg{repos: repos, err: err, took: time.Since(start)}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.clamp()
	case loadedMsg:
		m.loading = false
		m.err = msg.err
		m.took = msg.took
		if msg.err == nil {
			m.repos = Sort(msg.repos, m.key, m.desc)
		}
		m.clamp()
	case tea.KeyPressMsg:
		return m.handleKey(msg.String())
	}
	return m, nil
}

func (m Model) handleKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "q", "esc", "ctrl+c":
		return m, tea.Quit
	case "r":
		if m.loading {
			return m, nil
		}
		m.loading = true
		return m, m.loadCmd()
	case "n":
		m.setSort(SortName)
	case "d":
		m.setSort(SortDirty)
	case "a":
		m.setSort(SortAhead)
	case "b":
		m.setSort(SortBehind)
	case "t":
		m.setSort(SortAge)
	case "up", "k":
		m.cursor--
	case "down", "j":
		m.cursor++
	case "home", "g":
		m.cursor = 0
	case "end", "G":
		m.cursor = len(m.repos) - 1
	}
	m.clamp()
	return m, nil
}

func (m *Model) setSort(key SortKey) {
	if m.key == key {
		m.desc = !m.desc
	} else {
		m.key, m.desc = key, key.defaultDesc()
	}
	m.repos = Sort(m.repos, m.key, m.desc)
	m.cursor, m.offset = 0, 0
}

func (m *Model) visibleRows() int {
	return max(1, m.height-chromeRows)
}

func (m *Model) clamp() {
	m.cursor = max(0, min(m.cursor, len(m.repos)-1))
	rows := m.visibleRows()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+rows {
		m.offset = m.cursor - rows + 1
	}
	m.offset = max(0, min(m.offset, len(m.repos)-rows))
}

func (m Model) Err() error {
	return m.err
}

func (m Model) View() tea.View {
	v := tea.NewView(m.Render())
	v.AltScreen = true
	v.WindowTitle = "git dashboard"
	return v
}
