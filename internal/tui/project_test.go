package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ownship/cli/internal/api"
)

// Switching tabs from the tab bar starts the tab's load; its data must land while the bar keeps focus.
func TestProjectTabLoadsWhileTheBarHasFocus(t *testing.T) {
	app := newTestApp()
	pd := newProjectDetail(app, api.Project{ID: "p1", Name: "my-api", Status: "live"})
	app.stack = []Screen{pd}

	pd.Update(tea.KeyMsg{Type: tea.KeyUp})
	pd.Update(tea.KeyMsg{Type: tea.KeyRight})
	child, ok := pd.child.(*browseScreen)
	if !ok || pd.focusOn != 0 {
		t.Fatalf("want the Deployments tab open with the bar focused, got %T focus=%d", pd.child, pd.focusOn)
	}
	pd.Update(data(child.cfg.title, []tableRow{{id: "d1", cells: []string{"#1"}}}))
	if !child.loaded {
		t.Fatal("the tab's data was dropped while the tab bar had focus")
	}

	// Keys still stay with the bar until the tab is entered.
	pd.Update(tea.KeyMsg{Type: tea.KeyRight})
	if pd.tab != 2 {
		t.Fatalf("→ on the bar should open the next tab, got tab %d", pd.tab)
	}
}
