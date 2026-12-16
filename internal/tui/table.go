package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// tableList is the shared list: arrows and wheel move a full-row selection.
type tableRow struct {
	id     string
	cells  []string
	status string // rendered with statusColor when it matches a cell
}

type tableList struct {
	cols    []string
	rows    []tableRow
	cursor  int
	focused bool
}

func (t *tableList) Update(msg tea.Msg) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if len(t.rows) == 0 {
			return
		}
		switch msg.String() {
		case "up":
			if t.cursor > 0 {
				t.cursor--
			}
		case "down":
			if t.cursor < len(t.rows)-1 {
				t.cursor++
			}
		case "pgup":
			t.cursor = max(0, t.cursor-10)
		case "pgdown":
			t.cursor = min(len(t.rows)-1, t.cursor+10)
		case "home":
			t.cursor = 0
		case "end":
			t.cursor = len(t.rows) - 1
		}
	case tea.MouseMsg:
		if len(t.rows) == 0 {
			return
		}
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			if t.cursor > 0 {
				t.cursor--
			}
		case tea.MouseButtonWheelDown:
			if t.cursor < len(t.rows)-1 {
				t.cursor++
			}
		}
	}
}

func (t *tableList) Selected() *tableRow {
	if t.cursor < 0 || t.cursor >= len(t.rows) {
		return nil
	}
	return &t.rows[t.cursor]
}

func (t *tableList) SetRows(rows []tableRow) {
	t.rows = rows
	if t.cursor >= len(rows) {
		t.cursor = max(0, len(rows)-1)
	}
}

func (t *tableList) View(width, height int, empty string) string {
	if len(t.rows) == 0 {
		return "\n" + stMuted.Render("  "+empty)
	}
	widths := make([]int, len(t.cols))
	for i, c := range t.cols {
		widths[i] = lipgloss.Width(c)
	}
	for _, r := range t.rows {
		for i, c := range r.cells {
			w := lipgloss.Width(c)
			// Status cells render as "● status".
			if c == r.status && r.status != "" {
				w += 2
			}
			if i < len(widths) && w > widths[i] {
				widths[i] = w
			}
		}
	}

	pad := func(s string, w int) string {
		if lipgloss.Width(s) >= w {
			return s
		}
		return s + strings.Repeat(" ", w-lipgloss.Width(s))
	}

	var b strings.Builder
	head := make([]string, len(t.cols))
	for i, c := range t.cols {
		head[i] = pad(c, widths[i])
	}
	b.WriteString("  " + stHeader.Render(strings.Join(head, "   ")) + "\n")

	// Keep the cursor visible on short terminals.
	visible := max(3, height-1)
	start := 0
	if t.cursor >= visible {
		start = t.cursor - visible + 1
	}
	for i := start; i < len(t.rows) && i < start+visible; i++ {
		r := t.rows[i]
		selected := i == t.cursor
		cells := make([]string, len(r.cells))
		for j, c := range r.cells {
			w := 0
			if j < len(widths) {
				w = widths[j]
			}
			var cell string
			if c == r.status && r.status != "" {
				cell = dot(r.status) + " " + statusColor(r.status).Render(pad(strings.ReplaceAll(r.status, "_", " "), max(0, w-2)))
			} else {
				cell = pad(truncate(c, max(w, 8)), w)
			}
			cells[j] = cell
		}
		line := strings.Join(cells, "   ")
		switch {
		case selected && t.focused:
			b.WriteString(stMark.Render("▌ ") + stRowSel.Render(line) + "\n")
		case selected:
			b.WriteString(stFaint.Render("▌ ") + stRowSelBl.Render(line) + "\n")
		default:
			b.WriteString("  " + stRow.Render(line) + "\n")
		}
	}
	if start+visible < len(t.rows) {
		b.WriteString(stFaint.Render("  ↓ more…"))
	}
	return strings.TrimRight(b.String(), "\n")
}
