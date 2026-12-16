package tui

import (
	tea "github.com/charmbracelet/bubbletea"
)

type scheduledDeploy struct {
	ID     string  `json:"id"`
	Ref    *string `json:"ref"`
	RunAt  string  `json:"runAt"`
	Status string  `json:"status"`
}

func newScheduledDeploys(app *App, projectID string) Screen {
	client := app.client
	base := "/projects/" + projectID + "/scheduled-deploys"
	return newBrowse(app, browseConfig{
		title: "Scheduled deploys", cols: []string{"RUN AT (UTC)", "REF", "STATUS"},
		empty: "Nothing scheduled — use Schedule on the Deployments tab.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var rows []scheduledDeploy
				if err := client.Get(base, &rows); err != nil {
					return fail(err)
				}
				out := make([]tableRow, 0, len(rows))
				for _, r := range rows {
					ref := "default branch"
					if r.Ref != nil {
						ref = *r.Ref
					}
					out = append(out, tableRow{id: r.ID, cells: []string{r.RunAt, ref, r.Status}})
				}
				return data("Scheduled deploys", out)
			}
		},
		actions: []action{
			{label: "Cancel", danger: true, needsRow: true, confirm: "Cancel this scheduled deploy?",
				run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return mutate(func() error { return client.Delete(base + "/" + id) },
						data("reload:Scheduled deploys", nil))
				}},
		},
	})
}
