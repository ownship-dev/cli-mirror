package tui

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ownship/cli/internal/api"
)

func newProjects(app *App) Screen {
	client := app.client
	var s *browseScreen
	s = newBrowse(app, browseConfig{
		title:   "Projects",
		cols:    []string{"NAME", "STATUS", "INGRESS", "SIZE", "SOURCE", "TEMPLATE"},
		empty:   "No projects yet — press tab and choose New project.",
		refresh: 5 * time.Second,
		load: func() tea.Cmd {
			return func() tea.Msg {
				var projects []api.Project
				if err := client.Get("/projects", &projects); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(projects))
				for _, p := range projects {
					rows = append(rows, tableRow{id: p.ID, status: p.Status, cells: []string{
						p.Name, p.Status, p.Ingress, fmt.Sprintf("%dMB/%dv", p.MemoryMB, p.Vcpu), projectSource(p), orDash(p.TemplateName()),
					}})
				}
				return data("Projects", rows)
			}
		},
		onEnter: func(sel *tableRow) tea.Cmd {
			id := sel.id
			return func() tea.Msg {
				var p api.Project
				if err := client.Get("/projects/"+id, &p); err != nil {
					return fail(err)
				}
				return pushMsg{screen: newProjectDetail(app, p)}
			}
		},
		actions: []action{
			{label: "New project", run: func(*tableRow) tea.Cmd {
				return push(newProjectForm(app))
			}},
		},
	})
	return s
}

func newProjectForm(app *App) Screen {
	client := app.client
	return newForm("New project", []formField{
		{Label: "Name", Placeholder: "my-api"},
		{Label: "Repository", Placeholder: "owner/repo"},
		{Label: "Machine (name — blank if you have one)"},
		{Label: "Base OS", Value: "debian-12"},
		{Label: "Network Bridge (optional, e.g. vmbr0)"},
		{Label: "Network Mode (dhcp | static)", Value: "dhcp"},
		{Label: "Static IP/CIDR (e.g. 192.168.1.50/24)"},
		{Label: "Static Gateway"},
		{Label: "DNS Primary"},
		{Label: "DNS Secondary"},
	}, func(v []string) tea.Cmd {
		return func() tea.Msg {
			if v[0] == "" || v[1] == "" {
				return fail(fmt.Errorf("name and repository are required"))
			}
			machineID, err := findMachine(client, v[2])
			if err != nil {
				return fail(err)
			}
			body := map[string]any{"name": v[0], "repoFullName": v[1], "machineId": machineID}
			if v[3] != "" {
				body["baseOs"] = v[3]
			}
			parseTUINetworkFields(v[4:], body)
			if err := client.Post("/projects", body, nil); err != nil {
				return fail(err)
			}
			return popMsg{}
		}
	})
}

// With one machine, "" matches it.
func findMachine(client *api.Client, needle string) (string, error) {
	var machines []api.Machine
	if err := client.Get("/machines", &machines); err != nil {
		return "", err
	}
	if needle == "" && len(machines) == 1 {
		return machines[0].ID, nil
	}
	for _, h := range machines {
		if h.Name == needle || h.ID == needle {
			return h.ID, nil
		}
	}
	return "", fmt.Errorf("no machine matching %q (you have %d)", needle, len(machines))
}

// projectSource is what the project runs: its repository, or the image of a template or image project.
func projectSource(p api.Project) string {
	if p.Image != "" {
		return p.Image
	}
	return orDash(p.RepoFullName)
}
