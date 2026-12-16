package tui

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ownship/cli/internal/api"
	"github.com/ownship/cli/internal/termsession"
)

// Lists stay lean: enter opens the item, which carries its actions. Only "create" is on the
// list.

// ── Deployments (global feed) ───────────────────────────────────────────────

func newDeployments(app *App) Screen {
	client := app.client
	return newBrowse(app, browseConfig{
		title:   "Deployments",
		cols:    []string{"N", "STATUS", "TRIGGER", "COMMIT", "CREATED"},
		empty:   "No deployments yet.",
		refresh: 4 * time.Second,
		load: func() tea.Cmd {
			return func() tea.Msg {
				var deployments []api.Deployment
				if err := client.Get("/deployments", &deployments); err != nil {
					return fail(err)
				}
				return data("Deployments", deploymentRows(deployments))
			}
		},
		onEnter: func(sel *tableRow) tea.Cmd {
			return push(newLogView(app, sel.id, "Logs"))
		},
		actions: []action{
			{label: "Rollback", danger: true, needsRow: true,
				confirm: "Roll back to this deployment?",
				run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return mutate(func() error { return client.Post("/deployments/"+id+"/rollback", nil, nil) },
						statusMsg("rollback queued"))
				}},
		},
	})
}

func deploymentRows(deployments []api.Deployment) []tableRow {
	rows := make([]tableRow, 0, len(deployments))
	for _, d := range deployments {
		sha := d.CommitSha
		if len(sha) > 7 {
			sha = sha[:7]
		}
		rows = append(rows, tableRow{id: d.ID, status: d.Status, cells: []string{
			fmt.Sprintf("#%d", d.Number), d.Status, d.Trigger, orDash(sha), ago(d.CreatedAt),
		}})
	}
	return rows
}

// ── Databases ───────────────────────────────────────────────────────────────

func newDatabases(app *App) Screen {
	client := app.client
	var services []api.ManagedService
	openDetail := func(sel *tableRow) tea.Cmd {
		for _, sv := range services {
			if sv.ID == sel.id {
				return push(newDatabaseDetail(app, sv))
			}
		}
		return nil
	}
	return newBrowse(app, browseConfig{
		title:   "Databases",
		cols:    []string{"NAME", "ENGINE", "VERSION", "GUEST", "STATUS", "PORT"},
		empty:   "No databases yet — press tab and choose New database.",
		refresh: 5 * time.Second,
		load: func() tea.Cmd {
			return func() tea.Msg {
				var out []api.ManagedService
				if err := client.Get("/databases", &out); err != nil {
					return fail(err)
				}
				services = out
				rows := make([]tableRow, 0, len(out))
				for _, sv := range out {
					rows = append(rows, tableRow{id: sv.ID, status: sv.Status, cells: []string{
						sv.Name, sv.Type, orDash(sv.Version), orDash(guestLabel(sv.GuestKind, nil)), sv.Status, fmt.Sprintf("%d", sv.Port),
					}})
				}
				return data("Databases", rows)
			}
		},
		onEnter: openDetail,
		actions: []action{
			{label: "Shell", needsRow: true, run: func(sel *tableRow) tea.Cmd {
				// Hands the real terminal to the engine console.
				id := sel.id
				base := app.creds.API
				return tea.Exec(termsession.ExecCommand(func() error {
					return termsession.RunService(client, base, id)
				}), func(err error) tea.Msg {
					if err != nil {
						return fail(err)
					}
					return statusMsg("console closed")
				})
			}},
			{label: "New database", run: func(*tableRow) tea.Cmd {
				return push(newForm("New database", []formField{
					{Label: "Name", Placeholder: "app-db"},
					{Label: "Engine (postgres | redis | mysql | mongo)", Value: "postgres"},
					{Label: "Machine (name — blank if you have one)"},
					{Label: "Disk (GB)", Value: "5"},
					{Label: "Network Bridge (optional, e.g. vmbr0)"},
					{Label: "Network Mode (dhcp | static)", Value: "dhcp"},
					{Label: "Static IP/CIDR (e.g. 192.168.1.50/24)"},
					{Label: "Static Gateway"},
					{Label: "DNS Primary"},
					{Label: "DNS Secondary"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						machineID, err := findMachine(client, v[2])
						if err != nil {
							return fail(err)
						}
						body := map[string]any{"name": v[0], "type": v[1], "machineId": machineID}
						if n, ok := atoi(v[3]); ok {
							body["sizeGb"] = n
						}
						parseTUINetworkFields(v[4:], body)
						if err := client.Post("/databases", body, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
		},
	})
}

func newDatabaseDetail(app *App, sv api.ManagedService) Screen {
	client := app.client
	render := func(width int) string {
		return joinLines("",
			lipgloss.JoinHorizontal(lipgloss.Top,
				statCard("status", dot(sv.Status)+" "+statusColor(sv.Status).Render(sv.Status), ""),
				" ",
				statCard("engine", sv.Type, orDash(sv.Version)),
				" ",
				statCard("port", fmt.Sprintf("%d", sv.Port), guestLabel(sv.GuestKind, sv.VMImage)),
			),
		)
	}
	return newDetail(sv.Name, render, []action{
		{label: "Connection URL", run: func(*tableRow) tea.Cmd {
			return func() tea.Msg {
				var resp struct {
					URL *string `json:"url"`
				}
				if err := client.Post("/databases/"+sv.ID+"/connection", nil, &resp); err != nil {
					return fail(err)
				}
				if resp.URL == nil {
					return fail(fmt.Errorf("connection URL not ready yet"))
				}
				return statusMsg(*resp.URL)
			}
		}},
		{label: "Links", run: func(*tableRow) tea.Cmd {
			return push(newDatabaseLinks(app, sv.ID))
		}},
		{label: "Backups", run: func(*tableRow) tea.Cmd {
			return push(newBackupsBrowse(app, "/databases/"+sv.ID))
		}},
		databaseMore(app, sv),
		{label: "Delete", danger: true,
			confirm: "Delete this database and its data?",
			run: func(*tableRow) tea.Cmd {
				return mutate(func() error { return client.Delete("/databases/" + sv.ID) }, popMsg{})
			}},
	})
}

func newDatabaseLinks(app *App, dbID string) Screen {
	client := app.client
	return newBrowse(app, browseConfig{
		title: "Links", cols: []string{"PROJECT", "ENV KEY"},
		empty: "Not linked to any project — choose Link project.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var links []api.ServiceLink
				if err := client.Get("/databases/"+dbID+"/links", &links); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(links))
				for _, l := range links {
					rows = append(rows, tableRow{id: l.ProjectID, cells: []string{l.ProjectName, l.EnvKey}})
				}
				return data("Links", rows)
			}
		},
		actions: []action{
			{label: "Link project", run: func(*tableRow) tea.Cmd {
				return push(newForm("Link to a project", []formField{
					{Label: "Project (name)"},
					{Label: "Env key", Value: "DATABASE_URL"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						pid, err := findProject(client, v[0])
						if err != nil {
							return fail(err)
						}
						body := map[string]any{"projectId": pid}
						if v[1] != "" {
							body["envKey"] = v[1]
						}
						if err := client.Post("/databases/"+dbID+"/links", body, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Unlink", danger: true, needsRow: true, confirm: "Unlink from this project?",
				run: func(sel *tableRow) tea.Cmd {
					pid := sel.id
					return mutate(func() error { return client.Delete("/databases/" + dbID + "/links/" + pid) },
						data("reload:Links", nil))
				}},
		},
	})
}

func findProject(client *api.Client, needle string) (string, error) {
	var projects []api.Project
	if err := client.Get("/projects", &projects); err != nil {
		return "", err
	}
	for _, p := range projects {
		if p.ID == needle || p.Name == needle || p.Slug == needle {
			return p.ID, nil
		}
	}
	return "", fmt.Errorf("no project matching %q", needle)
}

// ── Machines ────────────────────────────────────────────────────────────────

func newMachines(app *App) Screen {
	client := app.client
	var machines []api.Machine
	pairCmd := ""
	openDetail := func(sel *tableRow) tea.Cmd {
		for _, h := range machines {
			if h.ID == sel.id {
				return push(newMachineDetail(app, h))
			}
		}
		return nil
	}
	return newBrowse(app, browseConfig{
		title:   "Machines",
		cols:    []string{"NAME", "STATUS", "RUNTIME", "AGENT", "WORKLOADS"},
		empty:   "No machines yet — press tab and choose Add machine.",
		refresh: 5 * time.Second,
		load: func() tea.Cmd {
			return func() tea.Msg {
				var out []api.Machine
				if err := client.Get("/machines", &out); err != nil {
					return fail(err)
				}
				machines = out
				rows := make([]tableRow, 0, len(out))
				for _, h := range out {
					kind := "docker"
					if h.IsProxmox {
						kind = "proxmox"
					}
					rows = append(rows, tableRow{id: h.ID, status: h.StatusLabel(), cells: []string{
						h.Name, h.StatusLabel(), kind, orDash(h.AgentVersion), fmt.Sprintf("%d", h.WorkloadCount),
					}})
				}
				return data("Machines", rows)
			}
		},
		onEnter: openDetail,
		extra: func(width int) string {
			if pairCmd == "" {
				return ""
			}
			return stMuted.Render("Run this on your machine — Proxmox is detected automatically:") +
				"\n" + stAccent.Render(truncate(pairCmd, width-2))
		},
		actions: []action{
			{label: "Add machine", run: func(*tableRow) tea.Cmd {
				return func() tea.Msg {
					var resp struct {
						Code string `json:"code"`
					}
					if err := client.Post("/machines/pairing-codes", nil, &resp); err != nil {
						return fail(err)
					}
					pairCmd = "curl -fsSL https://assets.ownship.dev/install-agent.sh | sh -s -- pair " + resp.Code
					return statusMsg("pairing code minted — one-liner below (valid 15 min)")
				}
			}},
		},
	})
}

func newMachineDetail(app *App, h api.Machine) Screen {
	client := app.client
	kind := "docker"
	if h.IsProxmox {
		kind = "proxmox"
	}
	render := func(width int) string {
		return joinLines("",
			lipgloss.JoinHorizontal(lipgloss.Top,
				statCard("status", dot(h.StatusLabel())+" "+statusColor(h.StatusLabel()).Render(h.StatusLabel()), ""),
				" ",
				statCard("runtime", kind, "agent "+orDash(h.AgentVersion)),
				" ",
				statCard("vms", vmState(h), "default "+orDash(h.DefaultGuestKind)),
				" ",
				statCard("workloads", fmt.Sprintf("%d", h.WorkloadCount), ""),
			),
		)
	}
	actions := []action{
		{label: "Rename", run: func(*tableRow) tea.Cmd {
			return push(newForm("Rename "+h.Name, []formField{
				{Label: "Name", Value: h.Name},
			}, func(v []string) tea.Cmd {
				return func() tea.Msg {
					if v[0] == "" {
						return fail(fmt.Errorf("give the machine a name"))
					}
					if err := client.Patch("/machines/"+h.ID, map[string]any{"name": v[0]}); err != nil {
						return fail(err)
					}
					return popMsg{}
				}
			}))
		}},
		{label: "Resync", run: func(*tableRow) tea.Cmd {
			if h.IsDetached() {
				return func() tea.Msg { return detachedStatus }
			}
			return mutate(func() error { return client.Post("/machines/"+h.ID+"/resync", nil, nil) },
				statusMsg("resync requested — workloads and templates re-report"))
		}},
		{label: "Disk usage", run: func(*tableRow) tea.Cmd {
			return push(newMachineDisk(app, h.ID))
		}},
		{label: "Nodes", run: func(*tableRow) tea.Cmd {
			return push(newMachineNodes(app, h.ID))
		}},
		{label: "Prune", danger: true, confirm: "Prune unused images + build cache? Volumes are never touched.",
			run: func(*tableRow) tea.Cmd {
				if h.IsDetached() {
					return func() tea.Msg { return detachedStatus }
				}
				return mutate(func() error { return client.Post("/machines/"+h.ID+"/prune", nil, nil) },
					statusMsg("prune requested"))
			}},
		{label: "Re-adopt", run: func(*tableRow) tea.Cmd {
			return func() tea.Msg {
				var resp struct {
					Code string `json:"code"`
				}
				if err := client.Post("/machines/"+h.ID+"/readopt-codes", nil, &resp); err != nil {
					return fail(err)
				}
				cmd := "curl -fsSL https://assets.ownship.dev/install-agent.sh | sh -s -- pair " + resp.Code
				return pushMsg{screen: newInfoScreen("Re-adopt "+h.Name,
					"Run this on the reinstalled machine — it reclaims this same machine:", cmd)}
			}
		}},
		{label: "Cloudflare", run: func(*tableRow) tea.Cmd {
			return push(newForm("Set Cloudflare profile", []formField{
				{Label: "Profile name (blank = none)"},
			}, func(v []string) tea.Cmd {
				return func() tea.Msg {
					body := map[string]any{"profileId": nil}
					if v[0] != "" && v[0] != "none" {
						id, err := findCloudflareProfile(client, v[0])
						if err != nil {
							return fail(err)
						}
						body["profileId"] = id
					}
					if err := client.Patch("/machines/"+h.ID+"/cloudflare-profile", body); err != nil {
						return fail(err)
					}
					return popMsg{}
				}
			}))
		}},
	}
	actions = append(actions, machineMore(app, h))
	return newDetail(h.Name, render, append(actions, machineRemoveActions(h, client)...))
}

const detachedStatus = statusMsg("unpaired — re-adopt the machine before asking its agent for anything")

// Once unpaired there's no agent to destroy containers, and unpairing again changes nothing.
func machineRemoveActions(h api.Machine, client *api.Client) []action {
	if h.IsDetached() {
		return []action{{label: "Delete permanently", danger: true,
			confirm: "Delete this unpaired machine? Nothing on the machine is torn down — it has no agent left to receive the order. Its projects, deployments and settings go.",
			run: func(*tableRow) tea.Cmd {
				return mutate(func() error {
					return client.Delete("/machines/" + h.ID + "?destroyWorkloads=true")
				}, popMsg{})
			}}}
	}
	// Two actions, because without the query param the route only detaches.
	return []action{
		{label: "Unpair", danger: true,
			confirm: "Unpair this machine? Its containers keep running and its projects are kept — Re-adopt reclaims it.",
			run: func(*tableRow) tea.Cmd {
				return mutate(func() error { return client.Delete("/machines/" + h.ID) }, popMsg{})
			}},
		{label: "Delete + destroy", danger: true,
			confirm: "Delete this machine and destroy its containers/LXCs? Its projects, deployments and settings go too.",
			run: func(*tableRow) tea.Cmd {
				return mutate(func() error {
					return client.Delete("/machines/" + h.ID + "?destroyWorkloads=true")
				}, popMsg{})
			}},
	}
}

// ── Templates ───────────────────────────────────────────────────────────────

func newTemplates(app *App) Screen {
	client := app.client
	install := func(sel *tableRow) tea.Cmd {
		templateID := sel.id
		return push(newForm("Install "+templateID, []formField{
			{Label: "Name", Value: templateID},
			{Label: "Machine (name — blank if you have one)"},
			{Label: "Network Bridge (optional, e.g. vmbr0)"},
			{Label: "Network Mode (dhcp | static)", Value: "dhcp"},
			{Label: "Static IP/CIDR (e.g. 192.168.1.50/24)"},
			{Label: "Static Gateway"},
			{Label: "DNS Primary"},
			{Label: "DNS Secondary"},
		}, func(v []string) tea.Cmd {
			return func() tea.Msg {
				machineID, err := findMachine(client, v[1])
				if err != nil {
					return fail(err)
				}
				body := map[string]any{"templateId": templateID, "name": v[0], "machineId": machineID}
				parseTUINetworkFields(v[2:], body)
				if err := client.Post("/templates/instantiate", body, nil); err != nil {
					return fail(err)
				}
				return popMsg{}
			}
		}))
	}
	return newBrowse(app, browseConfig{
		title: "Templates",
		cols:  []string{"ID", "CATEGORY", "DESCRIPTION"},
		empty: "No templates available.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var templates []api.Template
				if err := client.Get("/templates", &templates); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(templates))
				for _, t := range templates {
					rows = append(rows, tableRow{id: t.ID, cells: []string{t.ID, t.Category, t.Description}})
				}
				return data("Templates", rows)
			}
		},
		onEnter: install,
		actions: []action{{label: "Community", run: func(*tableRow) tea.Cmd { return communityTemplates() }}},
	})
}

// ── Notifications ───────────────────────────────────────────────────────────

func newNotifications(app *App) Screen {
	client := app.client
	return newBrowse(app, browseConfig{
		title:   "Notifications",
		cols:    []string{"", "TITLE", "BODY", "AT"},
		empty:   "No notifications.",
		refresh: 6 * time.Second,
		load: func() tea.Cmd {
			return func() tea.Msg {
				// The feed returns { items, unread }.
				var resp struct {
					Items  []api.Notification `json:"items"`
					Unread int                `json:"unread"`
				}
				if err := client.Get("/notifications/feed", &resp); err != nil {
					return fail(err)
				}
				if app.program != nil {
					app.program.Send(unreadMsg(resp.Unread))
				}
				rows := make([]tableRow, 0, len(resp.Items))
				for _, n := range resp.Items {
					read := " "
					if n.ReadAt == "" {
						read = stAccent.Render("●")
					}
					rows = append(rows, tableRow{id: n.ID, cells: []string{read, n.Title, orDash(n.Body), n.CreatedAt}})
				}
				return data("Notifications", rows)
			}
		},
		actions: []action{
			{label: "Mark all read", run: func(*tableRow) tea.Cmd {
				return mutate(func() error { return client.Post("/notifications/feed/read", nil, nil) },
					data("reload:Notifications", nil))
			}},
			{label: "Clear", danger: true, needsRow: true, confirm: "Clear this notification?",
				run: func(sel *tableRow) tea.Cmd {
					return mutate(func() error { return client.Delete("/notifications/feed/" + sel.id) },
						data("reload:Notifications", nil))
				}},
			{label: "Clear all", danger: true, confirm: "Clear all notifications?",
				run: func(*tableRow) tea.Cmd {
					return mutate(func() error { return client.Delete("/notifications/feed") },
						data("reload:Notifications", nil))
				}},
		},
	})
}

// ── Audit log ───────────────────────────────────────────────────────────────

func newAudit(app *App) Screen {
	client := app.client
	return newBrowse(app, browseConfig{
		title:   "Audit",
		cols:    []string{"AT", "ACTOR", "VIA", "ACTION", "IP"},
		empty:   "No audit entries yet.",
		refresh: 10 * time.Second,
		load: func() tea.Cmd {
			return func() tea.Msg {
				var entries []api.AuditEntry
				if err := client.Get("/audit-log", &entries); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(entries))
				for _, e := range entries {
					rows = append(rows, tableRow{id: e.ID, cells: []string{
						e.CreatedAt, orDash(e.ActorName), e.ActorType, e.Action, orDash(e.IP),
					}})
				}
				return data("Audit", rows)
			}
		},
	})
}

// vmState is the machine card's VM line: yes, or why not.
func vmState(h api.Machine) string {
	if !h.IsProxmox {
		return "—"
	}
	if reason := h.VMBlocked(); reason != "" {
		return truncate(reason, 28)
	}
	return "yes"
}
