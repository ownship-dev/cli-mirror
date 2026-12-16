package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func key(s string) tea.KeyMsg {
	switch s {
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "home":
		return tea.KeyMsg{Type: tea.KeyHome}
	case "end":
		return tea.KeyMsg{Type: tea.KeyEnd}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func keyEnter() tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyEnter} }
func keyEsc() tea.KeyMsg   { return tea.KeyMsg{Type: tea.KeyEsc} }

func TestTableListNavigation(t *testing.T) {
	list := tableList{cols: []string{"A"}}
	list.SetRows([]tableRow{{id: "1", cells: []string{"one"}}, {id: "2", cells: []string{"two"}}, {id: "3", cells: []string{"three"}}})

	if got := list.Selected().id; got != "1" {
		t.Fatalf("initial selection = %s, want 1", got)
	}
	list.Update(key("down"))
	list.Update(key("down"))
	if got := list.Selected().id; got != "3" {
		t.Fatalf("after two downs = %s, want 3", got)
	}
	list.Update(key("down")) // clamped at the end
	if got := list.Selected().id; got != "3" {
		t.Fatalf("clamp at end = %s, want 3", got)
	}
	list.Update(key("home"))
	if got := list.Selected().id; got != "1" {
		t.Fatalf("home = %s, want 1", got)
	}
	list.Update(key("end"))
	if got := list.Selected().id; got != "3" {
		t.Fatalf("end = %s, want 3", got)
	}

	// Letter keys must be inert — the TUI has no memorized shortcuts.
	list.Update(key("g"))
	if got := list.Selected().id; got != "3" {
		t.Fatalf("letter key moved the cursor to %s; letters must be inert", got)
	}

	// Shrinking the rows clamps the cursor instead of pointing off the end.
	list.SetRows([]tableRow{{id: "only", cells: []string{"x"}}})
	if got := list.Selected().id; got != "only" {
		t.Fatalf("after shrink = %s, want only", got)
	}
}

func TestButtonBarCycles(t *testing.T) {
	bar := buttonBar{actions: []action{{label: "A"}, {label: "B"}, {label: "C"}}}
	bar.move(1)
	bar.move(1)
	if bar.current().label != "C" {
		t.Fatalf("cursor = %s, want C", bar.current().label)
	}
	bar.move(1) // wraps
	if bar.current().label != "A" {
		t.Fatalf("wrap = %s, want A", bar.current().label)
	}
	bar.move(-1) // wraps backwards
	if bar.current().label != "C" {
		t.Fatalf("wrap back = %s, want C", bar.current().label)
	}
}

func TestTableListViewEmpty(t *testing.T) {
	list := tableList{cols: []string{"A"}}
	if got := list.View(80, 20, "nothing"); !strings.Contains(got, "nothing") {
		t.Fatalf("empty view = %q, want the empty message", got)
	}
}

func TestAtoi(t *testing.T) {
	cases := map[string]struct {
		n  int
		ok bool
	}{"5": {5, true}, "42": {42, true}, "": {0, false}, "4x": {0, false}, "-1": {0, false}}
	for in, want := range cases {
		n, ok := atoi(in)
		if n != want.n || ok != want.ok {
			t.Errorf("atoi(%q) = (%d,%v), want (%d,%v)", in, n, ok, want.n, want.ok)
		}
	}
}
