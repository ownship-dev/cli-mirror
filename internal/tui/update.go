package tui

import (
	"context"
	"runtime"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ownship/cli/internal/updater"
)

type updateAvailableMsg struct{ latest string }

type updateDoneMsg struct {
	version string
	err     error
}

// checkUpdate stays silent when offline, on a dev build or already current.
func checkUpdate(current string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		latest, newer, err := updater.Check(ctx, current)
		if err != nil || !newer {
			return nil
		}
		return updateAvailableMsg{latest: latest}
	}
}

// offerUpdate adds an "Update" action above Logout, so it is reachable with arrows and enter.
func (a *App) offerUpdate(latest string) {
	if a.latest != "" {
		return
	}
	a.latest = latest
	item := navSection{label: "Update to " + latest, icon: "↑", run: func(a *App) tea.Cmd {
		if a.updating {
			return nil
		}
		a.updating = true
		a.errLine, a.statusLine = "", "Updating to "+latest+"…"
		current := a.version
		return func() tea.Msg {
			v, err := updater.Apply(context.Background(), current, runtime.GOOS, runtime.GOARCH)
			return updateDoneMsg{version: v, err: err}
		}
	}}
	for i, s := range a.sections {
		if s.run != nil {
			a.sections = append(a.sections[:i], append([]navSection{item}, a.sections[i:]...)...)
			if a.navCursor >= i {
				a.navCursor++
			}
			return
		}
	}
}
