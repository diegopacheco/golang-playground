package dashboard

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
)

type Shot struct {
	Name    string
	Title   string
	Content string
}

func Capture(ctx context.Context, root string, load Loader, now func() time.Time) ([]Shot, error) {
	var m tea.Model = New(ctx, root, load, now)
	m, _ = m.Update(tea.WindowSizeMsg{Width: defaultWidth, Height: 20})
	var shots []Shot
	snap := func(name, title string) {
		shots = append(shots, Shot{Name: name, Title: title, Content: m.(Model).Render()})
	}
	press := func(keys ...string) {
		for _, k := range keys {
			m, _ = m.Update(keyMsg(k))
		}
	}

	snap("01-scanning", "Scanning on start")
	m, _ = m.Update(m.(Model).loadCmd()())
	if err := m.(Model).err; err != nil {
		return nil, fmt.Errorf("load repos: %w", err)
	}
	snap("02-by-name", "Sorted by name")
	press("d")
	snap("03-by-dirty", "Sorted by dirty count")
	press("b")
	snap("04-by-behind", "Sorted by behind upstream")
	press("t", "down", "down")
	snap("05-by-age", "Sorted by last commit age with the cursor moved")
	press("t")
	snap("06-age-flipped", "Same sort key twice flips the order")
	m, _ = m.Update(keyMsg("r"))
	snap("07-refreshing", "Refresh keeps the old rows while scanning")
	return shots, nil
}

func keyMsg(k string) tea.KeyPressMsg {
	switch k {
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	}
	r := []rune(k)[0]
	return tea.KeyPressMsg{Code: r, Text: k}
}
