package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ownship/cli/internal/api"
)

// dashboard shows live fleet stats and the deployment feed, refreshed on a heartbeat.
type dashboard struct {
	app         *App
	projects    []api.Project
	machines    []api.Machine
	deployments []api.Deployment
	list        tableList
	loaded      bool
	spin        int
}

func newDashboard(app *App) *dashboard {
	d := &dashboard{app: app, list: tableList{cols: []string{"PROJECT", "N", "STATUS", "TRIGGER", "COMMIT", "WHEN"}, focused: true}}
	return d
}

func (d *dashboard) Init() tea.Cmd {
	return tea.Batch(d.load(), tick(4*time.Second))
}

func (d *dashboard) load() tea.Cmd {
	client := d.app.client
	return tea.Batch(
		fetchInto(client, "/projects", "dash:projects", &[]api.Project{}),
		fetchInto(client, "/machines", "dash:machines", &[]api.Machine{}),
		fetchInto(client, "/deployments", "dash:deployments", &[]api.Deployment{}),
	)
}

func (d *dashboard) Title() string { return "Dashboard" }

func (d *dashboard) Hints() []string {
	return []string{"↑↓ select deploy", "enter live logs"}
}

func (d *dashboard) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case dataMsg:
		switch msg.tag {
		case "dash:projects":
			d.projects = *(msg.data.(*[]api.Project))
			d.list.SetRows(d.feedRows())
		case "dash:machines":
			d.machines = *(msg.data.(*[]api.Machine))
		case "dash:deployments":
			d.deployments = *(msg.data.(*[]api.Deployment))
			d.list.SetRows(d.feedRows())
			d.loaded = true
		}
		return d, nil
	case tickMsg:
		d.spin++
		return d, tea.Batch(d.load(), tick(4*time.Second))
	case tea.KeyMsg:
		if msg.String() == "enter" {
			if sel := d.list.Selected(); sel != nil {
				return d, push(newLogView(d.app, sel.id, "Logs"))
			}
			return d, nil
		}
	}
	d.list.Update(msg)
	return d, nil
}

// feedRows names each deployment's project, which the feed mixes across the org.
func (d *dashboard) feedRows() []tableRow {
	names := make(map[string]string, len(d.projects))
	for _, p := range d.projects {
		names[p.ID] = p.Name
	}
	rows := deploymentRows(d.deployments)
	for i, dep := range d.deployments {
		rows[i].cells = append([]string{orDash(names[dep.ProjectID])}, rows[i].cells...)
	}
	return rows
}

func (d *dashboard) View(width, height int) string {
	if !d.loaded {
		return centered(width, height, spinnerFrame(d.spin)+" "+stMuted.Render("loading your fleet…"))
	}

	byStatus := map[string]int{}
	for _, p := range d.projects {
		byStatus[p.Status]++
	}
	online := 0
	for _, h := range d.machines {
		if h.Status == "online" {
			online++
		}
	}
	building, failed := 0, 0
	for _, dep := range d.deployments {
		switch dep.Status {
		case "building", "deploying", "queued":
			building++
		case "failed":
			failed++
		}
	}

	projectsSub := fmt.Sprintf("%s %d live", dot("live"), byStatus["live"])
	if n := byStatus["sleeping"]; n > 0 {
		projectsSub += stFaint.Render("  ·  ") + fmt.Sprintf("%s %d asleep", dot("sleeping"), n)
	}
	machinesSub := fmt.Sprintf("%s %d online", dot("online"), online)
	if off := len(d.machines) - online; off > 0 {
		machinesSub += stFaint.Render("  ·  ") + fmt.Sprintf("%s %d offline", dot("offline"), off)
	}
	failedSub := stFaint.Render("none recently")
	if failed > 0 {
		failedSub = stDanger.Render(fmt.Sprintf("%d in the feed", failed))
	}
	cards := lipgloss.JoinHorizontal(lipgloss.Top,
		statCard("Projects", fmt.Sprintf("%d", len(d.projects)), projectsSub),
		" ",
		statCard("Machines", fmt.Sprintf("%d", len(d.machines)), machinesSub),
		" ",
		statCard("In flight", fmt.Sprintf("%d", building), spinnerHint(building, d.spin)),
		" ",
		statCard("Failed deploys", fmt.Sprintf("%d", failed), failedSub),
	)

	// One line per machine: state, name and what it runs.
	machines := []string{sectionTitle("Machines", "")}
	for _, h := range d.machines {
		line := dot(h.Status) + " " + stTitle.Render(h.Name) + "  " + statusColor(h.Status).Render(h.Status)
		line += stFaint.Render(fmt.Sprintf("  ·  %d workload%s", h.WorkloadCount, plural(h.WorkloadCount)))
		machines = append(machines, line)
	}
	if len(d.machines) == 0 {
		machines = append(machines, stFaint.Render("none paired yet — open Machines to pair one"))
	}

	machineBlock := strings.Join(machines, "\n")
	feedTitle := sectionTitle("Deployment feed", "live · every 4s")
	tableHeight := height - lipgloss.Height(cards) - lipgloss.Height(machineBlock) - 5
	feed := d.list.View(width-2, tableHeight, "no deployments yet — open Projects in the sidebar and deploy")

	return joinLines("", cards, "", machineBlock, "", feedTitle, feed)
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func spinnerHint(active, step int) string {
	if active == 0 {
		return stFaint.Render("all quiet")
	}
	return spinnerFrame(step) + " " + stMuted.Render("working")
}

func fetchInto(client *api.Client, path, tag string, out any) tea.Cmd {
	return func() tea.Msg {
		if err := client.Get(path, out); err != nil {
			return fail(err)
		}
		return data(tag, out)
	}
}
