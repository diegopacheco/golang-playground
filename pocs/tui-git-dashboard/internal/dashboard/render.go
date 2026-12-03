package dashboard

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"

	"github.com/diegopacheco/golang-playground/pocs/tui-git-dashboard/internal/reltime"
	"github.com/diegopacheco/golang-playground/pocs/tui-git-dashboard/internal/scan"
)

const subjectWidth = 40

const (
	colRepo = iota
	colBranch
	colDirty
	colSync
	colSubject
	colAge
)

var (
	pink   = lipgloss.Color("#FF5FD2")
	cyan   = lipgloss.Color("#5FD7FF")
	green  = lipgloss.Color("#5FFFAF")
	orange = lipgloss.Color("#FFAF5F")
	red    = lipgloss.Color("#FF6B6B")
	yellow = lipgloss.Color("#F9E27D")
	muted  = lipgloss.Color("#7A7F99")
	text   = lipgloss.Color("#E4E6EF")
	selBg  = lipgloss.Color("#2A2E45")

	badge    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#14161F")).Background(pink).Padding(0, 1)
	strong   = lipgloss.NewStyle().Bold(true).Foreground(text)
	dim      = lipgloss.NewStyle().Foreground(muted)
	keyStyle = lipgloss.NewStyle().Foreground(cyan).Bold(true)
	errStyle = lipgloss.NewStyle().Foreground(red).Bold(true)
	cell     = lipgloss.NewStyle().Padding(0, 1)
)

func (m Model) Render() string {
	parts := []string{m.header(), ""}
	switch {
	case m.err != nil:
		parts = append(parts, errStyle.Render("scan failed: "+m.err.Error()))
	case m.loading && len(m.repos) == 0:
		parts = append(parts, dim.Render("scanning "+m.root+" for git repositories…"))
	case len(m.repos) == 0:
		parts = append(parts, dim.Render("no git repositories found under "+m.root))
	default:
		parts = append(parts, m.table())
	}
	parts = append(parts, "", m.footer())
	return strings.Join(parts, "\n")
}

func (m Model) header() string {
	dirty, behind := 0, 0
	for _, r := range m.repos {
		if r.Status.Dirty > 0 {
			dirty++
		}
		if r.Status.Behind > 0 {
			behind++
		}
	}
	arrow := "↑"
	if m.desc {
		arrow = "↓"
	}
	state := dim.Render(fmt.Sprintf("scanned in %s", m.took.Round(time.Millisecond)))
	if m.loading {
		state = lipgloss.NewStyle().Foreground(yellow).Render("● scanning…")
	}
	return strings.Join([]string{
		badge.Render("GIT DASHBOARD"),
		strong.Render(m.root),
		dim.Render(fmt.Sprintf("%d repos", len(m.repos))),
		lipgloss.NewStyle().Foreground(orange).Render(fmt.Sprintf("%d dirty", dirty)),
		lipgloss.NewStyle().Foreground(cyan).Render(fmt.Sprintf("%d behind", behind)),
		dim.Render("sort ") + keyStyle.Render(m.key.String()+" "+arrow),
		state,
	}, "  ")
}

func (m Model) table() string {
	end := min(len(m.repos), m.offset+m.visibleRows())
	window := m.repos[m.offset:end]
	rows := make([][]string, len(window))
	for i, r := range window {
		rows[i] = m.cells(r)
	}
	return table.New().
		Border(lipgloss.RoundedBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(muted)).
		BorderColumn(false).
		Headers("REPO", "BRANCH", "DIRTY", "SYNC", "LAST COMMIT", "AGE").
		Rows(rows...).
		StyleFunc(func(row, col int) lipgloss.Style {
			if row == table.HeaderRow {
				return cell.Bold(true).Foreground(pink)
			}
			s := cellStyle(window[row], col)
			if m.offset+row == m.cursor {
				s = s.Background(selBg)
			}
			return s
		}).
		String()
}

func (m Model) cells(r scan.Repo) []string {
	st := r.Status
	if r.Err != nil {
		return []string{r.Path, "error", "—", "—", truncate(firstLine(r.Err.Error()), subjectWidth), "—"}
	}
	dirty := "✓ clean"
	if st.Dirty > 0 {
		dirty = fmt.Sprintf("● %d", st.Dirty)
	}
	subject := "no commits yet"
	if st.HasCommits {
		subject = truncate(st.Subject, subjectWidth)
	}
	return []string{r.Path, st.Branch, dirty, syncText(r), subject, reltime.Since(st.CommitTime, m.now())}
}

func syncText(r scan.Repo) string {
	st := r.Status
	switch {
	case st.Upstream == "":
		return "local only"
	case st.Ahead == 0 && st.Behind == 0:
		return "= in sync"
	}
	var parts []string
	if st.Ahead > 0 {
		parts = append(parts, fmt.Sprintf("↑%d", st.Ahead))
	}
	if st.Behind > 0 {
		parts = append(parts, fmt.Sprintf("↓%d", st.Behind))
	}
	return strings.Join(parts, " ")
}

func cellStyle(r scan.Repo, col int) lipgloss.Style {
	st := r.Status
	if r.Err != nil {
		if col == colRepo {
			return cell.Foreground(text)
		}
		return cell.Foreground(red)
	}
	switch col {
	case colRepo:
		return cell.Foreground(text).Bold(true)
	case colBranch:
		if st.Detached {
			return cell.Foreground(yellow)
		}
		return cell.Foreground(cyan)
	case colDirty:
		if st.Dirty > 0 {
			return cell.Foreground(orange)
		}
		return cell.Foreground(green)
	case colSync:
		switch {
		case st.Upstream == "":
			return cell.Foreground(muted)
		case st.Behind > 0:
			return cell.Foreground(red)
		case st.Ahead > 0:
			return cell.Foreground(yellow)
		}
		return cell.Foreground(green)
	case colSubject:
		if !st.HasCommits {
			return cell.Foreground(muted).Italic(true)
		}
		return cell.Foreground(text)
	}
	return cell.Foreground(muted)
}

func (m Model) footer() string {
	keys := [][2]string{{"r", "refresh"}, {"n", "name"}, {"d", "dirty"}, {"a", "ahead"}, {"b", "behind"}, {"t", "age"}, {"↑/↓", "move"}, {"q", "quit"}}
	var parts []string
	for _, k := range keys {
		parts = append(parts, keyStyle.Render(k[0])+" "+dim.Render(k[1]))
	}
	return strings.Join(parts, dim.Render(" · ")) + dim.Render("   same sort key twice flips the order")
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
