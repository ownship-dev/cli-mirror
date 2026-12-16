package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ownship/cli/internal/api"
)

// newPlanSection shows limits, then each feature and whether the plan has it.
func newPlanSection(app *App) Screen {
	client := app.client
	return newBrowse(app, browseConfig{
		title: "Plan", cols: []string{"", "ITEM", "USED / OF"},
		empty: "Plan details are unavailable.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var b api.BillingState
				if err := client.Get("/billing", &b); err != nil {
					return fail(err)
				}
				return data("Plan", planRows(b))
			}
		},
	})
}

func planRows(b api.BillingState) []tableRow {
	title := b.PlanName
	if note := b.StatusNote(); note != "" {
		title += " · " + note
	}
	rows := []tableRow{{id: "plan", cells: []string{"★", "Plan: " + title, ""}}}
	for _, l := range b.LimitRows() {
		cell := l.Of
		if l.Used != "" {
			cell = l.Used + " / " + l.Of
		}
		rows = append(rows, tableRow{id: "limit:" + l.Label, cells: []string{"·", l.Label, cell}})
	}
	for _, f := range b.Catalog {
		mark, note := "✓", "included"
		if !f.Included {
			mark, note = "✕", "needs "+f.UnlockedByName
		}
		rows = append(rows, tableRow{id: "feature:" + f.Key, cells: []string{mark, f.Label, strings.TrimSpace(note)}})
	}
	return rows
}
