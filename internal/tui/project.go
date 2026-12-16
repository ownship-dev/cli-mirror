package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ownship/cli/internal/api"
	"github.com/ownship/cli/internal/termsession"
)

var projectTabs = []string{
	"Overview", "Deployments", "Env", "Groups", "Domains", "Volumes", "Crons",
	"Metrics", "Alerts", "Backups", "Uptime", "Settings", "Previews", "Stages",
}

// projectDetail is tabbed; tab cycles bar, list and buttons, ←/→ switch tabs on the bar.
type projectDetail struct {
	app     *App
	project api.Project
	tab     int
	focusOn int // 0 tab bar, 1 child content
	child   Screen
	bar     buttonBar // overview action bar
	modal   *confirmModal
	spin    int
	recent  []api.Deployment // newest first, for the overview
}

func newProjectDetail(app *App, p api.Project) *projectDetail {
	s := &projectDetail{app: app, project: p}
	s.bar = buttonBar{actions: s.overviewActions()}
	s.focusOn = 1
	s.bar.focused = true
	return s
}

func (s *projectDetail) Title() string { return s.project.Name }
func (s *projectDetail) base() string  { return "/projects/" + s.project.ID }

func (s *projectDetail) Init() tea.Cmd {
	return tea.Batch(s.openTab(s.tab), tick(5*time.Second))
}

func (s *projectDetail) Hints() []string {
	if s.modal != nil {
		return []string{"←→ choose", "enter confirm"}
	}
	if s.focusOn == 0 {
		return []string{"←→ switch tab", "enter/↓ enter tab"}
	}
	if s.tab == 0 {
		return []string{"←→ choose action", "enter press", "tab tab-bar"}
	}
	if child, ok := s.child.(*browseScreen); ok {
		return append(child.Hints(), "tab cycle focus")
	}
	return []string{"tab cycle focus"}
}

func (s *projectDetail) overviewActions() []action {
	app, client := s.app, s.app.client
	projectID := s.project.ID
	return []action{
		{label: "Deploy", run: func(*tableRow) tea.Cmd {
			return func() tea.Msg {
				var d api.Deployment
				if err := client.Post("/projects/"+projectID+"/deploy", nil, &d); err != nil {
					return fail(err)
				}
				return pushMsg{screen: newLogView(app, d.ID, "Deploy logs")}
			}
		}},
		{label: "Runtime logs", run: func(*tableRow) tea.Cmd {
			return push(newRuntimeLogView(app, projectID, "Runtime logs"))
		}},
		{label: "Terminal", run: func(*tableRow) tea.Cmd {
			base := app.creds.API
			return tea.Exec(termsession.ExecCommand(func() error {
				return termsession.Run(client, base, projectID)
			}), func(err error) tea.Msg {
				if err != nil {
					return fail(err)
				}
				return statusMsg("terminal closed")
			})
		}},
		{label: "Sleep/Wake", run: func(*tableRow) tea.Cmd {
			action := "sleep"
			if s.project.Status == "sleeping" {
				action = "wake"
			}
			return mutate(func() error { return client.Post("/projects/"+projectID+"/"+action, nil, nil) },
				statusMsg(action+" requested"))
		}},
		projectMore(app, s.project),
		{label: "Delete", danger: true,
			confirm: "Delete this project and destroy its workload?",
			run: func(*tableRow) tea.Cmd {
				return mutate(func() error { return client.Delete("/projects/" + projectID) }, popMsg{})
			}},
	}
}

func (s *projectDetail) openTab(i int) tea.Cmd {
	s.tab = i
	if i == 0 {
		s.child = nil
		return s.refreshProject()
	}
	s.child = s.makeChild(projectTabs[i])
	return s.child.Init()
}

func (s *projectDetail) refreshProject() tea.Cmd {
	client, id := s.app.client, s.project.ID
	return tea.Batch(func() tea.Msg {
		var p api.Project
		if err := client.Get("/projects/"+id, &p); err != nil {
			return fail(err)
		}
		return data("project:self", p)
	}, func() tea.Msg {
		var deps []api.Deployment
		if err := client.Get("/deployments?projectId="+id, &deps); err != nil {
			return fail(err)
		}
		return data("project:recent", deps)
	})
}

func (s *projectDetail) makeChild(tab string) Screen {
	app, client, base := s.app, s.app.client, s.base()
	switch tab {
	case "Groups":
		return newProjectGroupsTab(app, s.project.ID)
	case "Metrics":
		return newMetricsTab(app, s.project.ID)
	case "Alerts":
		return newAlertsTab(app, s.project.ID)
	case "Backups":
		return newBackupsBrowse(app, base)
	case "Uptime":
		return newUptimeTab(app, s.project.ID)
	case "Settings":
		return newSettingsTab(app, s.project.ID)
	case "Deployments":
		return newBrowse(app, browseConfig{
			title: "Deployments", cols: []string{"N", "STATUS", "TRIGGER", "COMMIT", "CREATED"},
			empty: "No deployments yet — Deploy lives on the Overview tab.", refresh: 4 * time.Second,
			load: func() tea.Cmd {
				return func() tea.Msg {
					var deployments []api.Deployment
					if err := client.Get("/deployments?projectId="+s.project.ID, &deployments); err != nil {
						return fail(err)
					}
					return data("Deployments", deploymentRows(deployments))
				}
			},
			onEnter: func(sel *tableRow) tea.Cmd { return push(newLogView(app, sel.id, "Logs")) },
			actions: []action{
				{label: "View logs", needsRow: true, run: func(sel *tableRow) tea.Cmd {
					return push(newLogView(app, sel.id, "Logs"))
				}},
				{label: "Search logs", run: func(*tableRow) tea.Cmd {
					return push(newLogSearchForm(app, s.project.ID))
				}},
				{label: "Rollback", danger: true, needsRow: true, confirm: "Roll back to this deployment?",
					run: func(sel *tableRow) tea.Cmd {
						id := sel.id
						return mutate(func() error { return client.Post("/deployments/"+id+"/rollback", nil, nil) },
							statusMsg("rollback queued"))
					}},
				{label: "What changed", needsRow: true, run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return func() tea.Msg {
						var diff struct {
							Available bool    `json:"available"`
							Reason    *string `json:"reason"`
							Commits   []struct {
								Sha     string `json:"sha"`
								Message string `json:"message"`
								Author  string `json:"author"`
							} `json:"commits"`
						}
						if err := client.Get("/deployments/"+id+"/diff", &diff); err != nil {
							return fail(err)
						}
						if !diff.Available {
							reason := "not available"
							if diff.Reason != nil {
								reason = *diff.Reason
							}
							return statusMsg("no diff: " + reason)
						}
						if len(diff.Commits) == 0 {
							return statusMsg("no new commits — same source as the previous deploy")
						}
						lines := make([]string, 0, len(diff.Commits)+1)
						lines = append(lines, "Commits since the previous successful deploy:")
						for _, c := range diff.Commits {
							sha := c.Sha
							if len(sha) > 7 {
								sha = sha[:7]
							}
							lines = append(lines, sha+"  "+c.Message+"  — "+c.Author)
						}
						return pushMsg{screen: newInfoScreen("What changed", lines...)}
					}
				}},
				{label: "Schedule", run: func(*tableRow) tea.Cmd {
					return push(newForm("Schedule a deploy (UTC)", []formField{
						{Label: "Run at (YYYY-MM-DD HH:MM, UTC)"},
						{Label: "Ref (blank = default branch)"},
					}, func(v []string) tea.Cmd {
						return func() tea.Msg {
							runAt, err := time.Parse("2006-01-02 15:04", v[0])
							if err != nil {
								return fail(fmt.Errorf("run at must be YYYY-MM-DD HH:MM"))
							}
							body := map[string]any{"runAt": runAt.UTC().Format(time.RFC3339)}
							if v[1] != "" {
								body["ref"] = v[1]
							}
							if err := client.Post(base+"/scheduled-deploys", body, nil); err != nil {
								return fail(err)
							}
							return popMsg{}
						}
					}))
				}},
				{label: "Scheduled", run: func(*tableRow) tea.Cmd {
					return push(newScheduledDeploys(app, s.project.ID))
				}},
			},
		})
	case "Env":
		return newBrowse(app, browseConfig{
			title: "Env", cols: []string{"KEY", ""},
			empty: "No variables — choose Set variable.",
			load: func() tea.Cmd {
				return func() tea.Msg {
					var vars []api.EnvVar
					if err := client.Get(base+"/env", &vars); err != nil {
						return fail(err)
					}
					rows := make([]tableRow, 0, len(vars))
					for _, v := range vars {
						secret := ""
						if v.IsSecret {
							secret = stFaint.Render("secret")
						}
						rows = append(rows, tableRow{id: v.Key, cells: []string{v.Key, secret}})
					}
					return data("Env", rows)
				}
			},
			actions: []action{
				{label: "Set variable", run: func(*tableRow) tea.Cmd {
					return push(newForm("Set env var", []formField{
						{Label: "Key", Placeholder: "DATABASE_URL"},
						{Label: "Value"},
					}, func(v []string) tea.Cmd {
						return func() tea.Msg {
							if err := client.Put(base+"/env", map[string]any{"key": v[0], "value": v[1]}, nil); err != nil {
								return fail(err)
							}
							return popMsg{}
						}
					}))
				}},
				{label: "Remove", danger: true, needsRow: true, confirm: "Remove this variable?",
					run: func(sel *tableRow) tea.Cmd {
						key := sel.id
						return mutate(func() error { return client.Delete(base + "/env/" + key) },
							data("reload:Env", nil))
					}},
			},
		})
	case "Domains":
		return newBrowse(app, browseConfig{
			title: "Domains", cols: []string{"HOSTNAME", "STATUS"},
			empty: "No domains — choose Add domain.", refresh: 6 * time.Second,
			load: func() tea.Cmd {
				return func() tea.Msg {
					var domains []api.Domain
					if err := client.Get(base+"/domains", &domains); err != nil {
						return fail(err)
					}
					rows := make([]tableRow, 0, len(domains))
					for _, d := range domains {
						rows = append(rows, tableRow{id: d.ID, status: d.Status, cells: []string{d.Hostname, d.Status}})
					}
					return data("Domains", rows)
				}
			},
			actions: []action{
				{label: "Add domain", run: func(*tableRow) tea.Cmd {
					return push(newForm("Add domain", []formField{
						{Label: "Hostname", Placeholder: "app.example.com"},
					}, func(v []string) tea.Cmd {
						return func() tea.Msg {
							if err := client.Post(base+"/domains", map[string]any{"hostname": v[0]}, nil); err != nil {
								return fail(err)
							}
							return popMsg{}
						}
					}))
				}},
				{label: "Remove", danger: true, needsRow: true, confirm: "Remove this domain?",
					run: func(sel *tableRow) tea.Cmd {
						id := sel.id
						return mutate(func() error { return client.Delete(base + "/domains/" + id) },
							data("reload:Domains", nil))
					}},
			},
		})
	case "Volumes":
		return newBrowse(app, browseConfig{
			title: "Volumes", cols: []string{"NAME", "MOUNT", "SIZE"},
			empty: "No volumes — choose Add volume.",
			load: func() tea.Cmd {
				return func() tea.Msg {
					var volumes []api.Volume
					if err := client.Get(base+"/volumes", &volumes); err != nil {
						return fail(err)
					}
					rows := make([]tableRow, 0, len(volumes))
					for _, v := range volumes {
						rows = append(rows, tableRow{id: v.ID, cells: []string{v.Name, v.MountPath, fmt.Sprintf("%dGB", v.SizeGB)}})
					}
					return data("Volumes", rows)
				}
			},
			actions: []action{
				{label: "Add volume", run: func(*tableRow) tea.Cmd {
					return push(newForm("Add volume", []formField{
						{Label: "Name", Placeholder: "data"},
						{Label: "Mount path", Placeholder: "/data"},
						{Label: "Size (GB)", Value: "1"},
					}, func(v []string) tea.Cmd {
						return func() tea.Msg {
							body := map[string]any{"name": v[0], "mountPath": v[1]}
							if n, ok := atoi(v[2]); ok {
								body["sizeGb"] = n
							}
							if err := client.Post(base+"/volumes", body, nil); err != nil {
								return fail(err)
							}
							return popMsg{}
						}
					}))
				}},
				{label: "Browse", needsRow: true, run: func(sel *tableRow) tea.Cmd {
					return push(newVolumeBrowser(app, s.project.ID, sel.id, sel.cells[0]))
				}},
				{label: "Remove", danger: true, needsRow: true,
					confirm: "Remove this volume? Its data is deleted on the next deploy.",
					run: func(sel *tableRow) tea.Cmd {
						id := sel.id
						return mutate(func() error { return client.Delete(base + "/volumes/" + id) },
							data("reload:Volumes", nil))
					}},
			},
		})
	case "Crons":
		return newBrowse(app, browseConfig{
			title: "Crons", cols: []string{"NAME", "SCHEDULE", "COMMAND", "ENABLED"},
			empty: "No cron jobs — choose Add cron.",
			load: func() tea.Cmd {
				return func() tea.Msg {
					var crons []api.Cron
					if err := client.Get(base+"/crons", &crons); err != nil {
						return fail(err)
					}
					rows := make([]tableRow, 0, len(crons))
					for _, c := range crons {
						enabled := "on"
						if !c.Enabled {
							enabled = "off"
						}
						rows = append(rows, tableRow{id: c.ID, cells: []string{c.Name, c.Schedule, c.Command, enabled}})
					}
					return data("Crons", rows)
				}
			},
			actions: []action{
				{label: "Run now", needsRow: true, run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return mutate(func() error {
						return client.Post(base+"/crons/"+id+"/run", map[string]any{"command": ""}, nil)
					}, statusMsg("run queued"))
				}},
				{label: "Toggle", needsRow: true, run: func(sel *tableRow) tea.Cmd {
					id, enabled := sel.id, sel.cells[3] != "on"
					return mutate(func() error {
						return client.Patch(base+"/crons/"+id, map[string]any{"enabled": enabled})
					}, data("reload:Crons", nil))
				}},
				{label: "Run command", run: func(*tableRow) tea.Cmd {
					return push(newForm("Run a one-off command", []formField{
						{Label: "Command", Placeholder: "npm run migrate"},
					}, func(v []string) tea.Cmd {
						return func() tea.Msg {
							if v[0] == "" {
								return fail(fmt.Errorf("enter a command to run"))
							}
							if err := client.Post(base+"/run", map[string]any{"command": v[0]}, nil); err != nil {
								return fail(err)
							}
							return statusMsg("command queued — see History")
						}
					}))
				}},
				{label: "History", run: func(*tableRow) tea.Cmd {
					return push(newCommandRuns(app, base))
				}},
				{label: "Add cron", run: func(*tableRow) tea.Cmd {
					return push(newForm("Add cron", []formField{
						{Label: "Name", Placeholder: "cleanup"},
						{Label: "Schedule", Placeholder: "*/5 * * * *"},
						{Label: "Command", Placeholder: "node cleanup.js"},
					}, func(v []string) tea.Cmd {
						return func() tea.Msg {
							body := map[string]any{"name": v[0], "schedule": v[1], "command": v[2]}
							if err := client.Post(base+"/crons", body, nil); err != nil {
								return fail(err)
							}
							return popMsg{}
						}
					}))
				}},
				{label: "Remove", danger: true, needsRow: true, confirm: "Remove this cron job?",
					run: func(sel *tableRow) tea.Cmd {
						id := sel.id
						return mutate(func() error { return client.Delete(base + "/crons/" + id) },
							data("reload:Crons", nil))
					}},
			},
		})
	case "Stages":
		return newStagesTab(app, s.project.ID)
	default: // Previews
		return newBrowse(app, browseConfig{
			title: "Previews", cols: []string{"PR", "BRANCH", "STATUS", "URL"},
			empty: "No preview environments — open a pull request.", refresh: 6 * time.Second,
			load: func() tea.Cmd {
				return func() tea.Msg {
					var previews []api.Preview
					if err := client.Get(base+"/previews", &previews); err != nil {
						return fail(err)
					}
					rows := make([]tableRow, 0, len(previews))
					for _, p := range previews {
						rows = append(rows, tableRow{id: p.ID, status: p.Status, cells: []string{
							fmt.Sprintf("#%d", p.PrNumber), p.Branch, p.Status, orDash(p.URL),
						}})
					}
					return data("Previews", rows)
				}
			},
		})
	}
}

// ── Stages (linked environments) ─────────────────────────────────────────────

func newStagesTab(app *App, projectID string) Screen {
	client := app.client
	base := "/projects/" + projectID
	var isEnvironment bool
	return newBrowse(app, browseConfig{
		title: "Stages", cols: []string{"LABEL", "NAME", "STATUS", "SLUG"},
		empty: "No environments — Create clones this project as e.g. staging.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var payload struct {
					Parent *struct {
						Name string `json:"name"`
					} `json:"parent"`
					Environments []struct {
						ID               string  `json:"id"`
						Name             string  `json:"name"`
						Slug             string  `json:"slug"`
						Status           string  `json:"status"`
						EnvironmentLabel *string `json:"environmentLabel"`
					} `json:"environments"`
				}
				if err := client.Get(base+"/environments", &payload); err != nil {
					return fail(err)
				}
				isEnvironment = payload.Parent != nil
				rows := make([]tableRow, 0, len(payload.Environments))
				for _, e := range payload.Environments {
					label := ""
					if e.EnvironmentLabel != nil {
						label = *e.EnvironmentLabel
					}
					rows = append(rows, tableRow{id: e.ID, status: e.Status, cells: []string{
						label, e.Name, e.Status, e.Slug,
					}})
				}
				return data("Stages", rows)
			}
		},
		actions: []action{
			{label: "Create", run: func(*tableRow) tea.Cmd {
				return push(newForm("New environment", []formField{
					{Label: "Label", Value: "staging"},
					{Label: "Branch (blank = parent's)"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						body := map[string]any{"label": v[0]}
						if v[1] != "" {
							body["branch"] = v[1]
						}
						if err := client.Post(base+"/environments", body, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Promote", confirm: "Deploy the parent at this project's live source?",
				run: func(*tableRow) tea.Cmd {
					return func() tea.Msg {
						if !isEnvironment {
							return statusMsg("promote runs on an environment — open the stage project instead")
						}
						if err := client.Post(base+"/promote", nil, nil); err != nil {
							return fail(err)
						}
						return statusMsg("promote queued on the parent project")
					}
				}},
		},
	})
}

func (s *projectDetail) Update(msg tea.Msg) (Screen, tea.Cmd) {
	if s.modal != nil {
		open, cmd := s.modal.Update(msg)
		if !open {
			s.modal = nil
		}
		return s, cmd
	}

	switch msg := msg.(type) {
	case dataMsg:
		switch msg.tag {
		case "project:self":
			s.project = msg.data.(api.Project)
			return s, nil
		case "project:recent":
			s.recent = msg.data.([]api.Deployment)
			return s, nil
		}
	case tickMsg:
		s.spin++
		if s.tab == 0 {
			return s, tea.Batch(s.refreshProject(), tick(5*time.Second))
		}
		// The child refreshes itself; keep the overview poll idle off-tab.
		if s.child != nil {
			next, cmd := s.child.Update(msg)
			s.child = next
			return s, tea.Batch(cmd, tick(5*time.Second))
		}
		return s, tick(5 * time.Second)
	case tea.KeyMsg:
		switch msg.String() {
		case "tab":
			return s, s.cycleFocus(1)
		case "shift+tab":
			return s, s.cycleFocus(-1)
		}
		if s.focusOn == 0 {
			switch msg.String() {
			case "left":
				return s, s.openTab((s.tab - 1 + len(projectTabs)) % len(projectTabs))
			case "right":
				return s, s.openTab((s.tab + 1) % len(projectTabs))
			case "enter", "down":
				s.focusOn = 1
				s.syncFocus()
				return s, nil
			}
			return s, nil
		}
		if s.tab == 0 {
			switch msg.String() {
			case "left":
				s.bar.move(-1)
				return s, nil
			case "right":
				s.bar.move(1)
				return s, nil
			case "enter":
				if a := s.bar.current(); a != nil {
					if a.confirm != "" {
						s.modal = newConfirm(a.confirm, a.run(nil))
						return s, nil
					}
					return s, a.run(nil)
				}
			case "up":
				s.focusOn = 0
				s.syncFocus()
				return s, nil
			}
			return s, nil
		}
	}

	// Keys go to the tab only once it has focus; its loads and errors must reach it from the bar too.
	_, isKey := msg.(tea.KeyMsg)
	if s.child != nil && (s.focusOn == 1 || !isKey) {
		next, cmd := s.child.Update(msg)
		s.child = next
		return s, cmd
	}
	return s, nil
}

func (s *projectDetail) cycleFocus(delta int) tea.Cmd {
	if child, ok := s.child.(*browseScreen); ok && s.focusOn == 1 {
		// The child cycles list and buttons first; leave at the edge.
		if delta > 0 && child.focusOn == 0 && len(child.cfg.actions) > 0 {
			child.focusOn = 1
			child.syncFocus()
			return nil
		}
		child.focusOn = 0
		child.syncFocus()
		s.focusOn = 0
		s.syncFocus()
		return nil
	}
	s.focusOn = 1 - s.focusOn
	s.syncFocus()
	return nil
}

func (s *projectDetail) syncFocus() {
	s.bar.focused = s.focusOn == 1 && s.tab == 0
	if child, ok := s.child.(*browseScreen); ok {
		child.list.focused = s.focusOn == 1 && child.focusOn == 0
		child.bar.focused = s.focusOn == 1 && child.focusOn == 1
	}
}

func (s *projectDetail) View(width, height int) string {
	tabBar := s.tabBar(width)

	var body string
	if s.tab == 0 {
		body = s.viewOverview(width)
	} else if s.child != nil {
		body = s.child.View(width, height-3)
	}

	out := tabBar + "\n" + stFaint.Render(strings.Repeat("─", max(0, width))) + "\n" + body
	if s.modal != nil {
		out += "\n\n" + s.modal.View(width)
	}
	return out
}

// tabBar keeps fourteen tabs on one line: when they don't fit, it shows a window around the
// active one with ‹ › marking what is off screen.
func (s *projectDetail) tabBar(width int) string {
	tabs := make([]string, len(projectTabs))
	for i, t := range projectTabs {
		switch {
		case s.focusOn == 0 && i == s.tab:
			tabs[i] = stTabFoc.Render(t)
		case i == s.tab:
			tabs[i] = stTabOn.Render(t)
		default:
			tabs[i] = stTabOff.Render(t)
		}
	}
	from, to := 0, len(tabs)
	fits := func() bool {
		w := lipgloss.Width(strings.Join(tabs[from:to], " ")) + 4
		return w <= width
	}
	for !fits() && to-from > 1 {
		if s.tab-from > to-1-s.tab {
			from++
		} else {
			to--
		}
	}
	left, right := "  ", "  "
	if from > 0 {
		left = stAccent.Render("‹ ")
	}
	if to < len(tabs) {
		right = stAccent.Render(" ›")
	}
	return left + strings.Join(tabs[from:to], " ") + right
}

func (s *projectDetail) viewOverview(width int) string {
	p := s.project
	source, sourceKind := p.RepoFullName, "repository"
	if p.Image != "" {
		source, sourceKind = p.Image, "image"
	}
	if p.Template != nil {
		sourceKind = p.Template.Name + " template"
	}
	cards := lipgloss.JoinHorizontal(lipgloss.Top,
		statCard("Status", dot(p.Status)+" "+statusColor(p.Status).Render(p.Status), ""),
		" ",
		statCard("Resources", fmt.Sprintf("%dMB · %dvCPU", p.MemoryMB, p.Vcpu), guestLabel(p.GuestKind, p.VMImage)),
		" ",
		statCard("Ingress", p.Ingress, ""),
		" ",
		statCard("Source", truncate(orDash(source), 40), sourceKind),
	)

	recent := []string{sectionTitle("Recent deployments", "")}
	for i, d := range s.recent {
		if i == 5 {
			break
		}
		sha := d.CommitSha
		if len(sha) > 7 {
			sha = sha[:7]
		}
		line := stTitle.Render(fmt.Sprintf("#%-4d", d.Number)) + " " + dot(d.Status) + " " +
			statusColor(d.Status).Render(fmt.Sprintf("%-10s", d.Status)) + stMuted.Render(fmt.Sprintf(" %-9s", d.Trigger)) +
			stFaint.Render(fmt.Sprintf(" %-8s", orDash(sha))) + stMuted.Render(ago(d.CreatedAt))
		recent = append(recent, line)
	}
	if len(s.recent) == 0 {
		recent = append(recent, stFaint.Render("nothing deployed yet"))
	}

	return joinLines("", cards, "", sectionTitle("Actions", ""), s.bar.Wrapped(true, width), "", strings.Join(recent, "\n"))
}
