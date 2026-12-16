package tui

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ownship/cli/internal/api"
)

// ── Project → project links ──────────────────────────────────────────────────

func newProjectLinks(app *App, projectID string) Screen {
	client := app.client
	base := "/projects/" + projectID + "/links"
	return newBrowse(app, browseConfig{
		title: "Private links", cols: []string{"TARGET", "ENV KEY"},
		empty: "No private links — choose Link project.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var links []api.ProjectLink
				if err := client.Get(base, &links); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(links))
				for _, l := range links {
					rows = append(rows, tableRow{id: l.ID, cells: []string{l.TargetName, l.EnvKey}})
				}
				return data("Private links", rows)
			}
		},
		actions: []action{
			{label: "Link project", run: func(*tableRow) tea.Cmd {
				return push(newForm("Inject another project's address", []formField{
					{Label: "Target project (name)"},
					{Label: "Env key", Placeholder: "API_URL"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						pid, err := findProject(client, v[0])
						if err != nil {
							return fail(err)
						}
						body := map[string]any{"targetProjectId": pid}
						if v[1] != "" {
							body["envKey"] = v[1]
						}
						if err := client.Post(base, body, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Remove", danger: true, needsRow: true, confirm: "Remove this link?",
				run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return mutate(func() error { return client.Delete(base + "/" + id) },
						data("reload:Private links", nil))
				}},
		},
	})
}

// ── Archived log search ──────────────────────────────────────────────────────

func newLogSearchForm(app *App, projectID string) Screen {
	return newForm("Search archived build logs", []formField{
		{Label: "Query"},
	}, func(v []string) tea.Cmd {
		if v[0] == "" {
			return func() tea.Msg { return fail(fmt.Errorf("enter a search query")) }
		}
		return push(newLogSearchResults(app, projectID, v[0]))
	})
}

func newLogSearchResults(app *App, projectID, query string) Screen {
	client := app.client
	return newBrowse(app, browseConfig{
		title: "Log search", cols: []string{"DEPLOY", "STREAM", "LINE"},
		empty: "No matches.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var hits []api.LogHit
				if err := client.Get("/projects/"+projectID+"/logs/search?q="+urlEscapeTUI(query), &hits); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(hits))
				for _, h := range hits {
					rows = append(rows, tableRow{id: h.Ts, cells: []string{
						fmt.Sprintf("#%d", h.DeploymentNumber), h.Stream, h.Data,
					}})
				}
				return data("Log search", rows)
			}
		},
	})
}

// ── Volume file browser ──────────────────────────────────────────────────────

func newVolumeBrowser(app *App, projectID, volumeID, volumeName string) Screen {
	client := app.client
	filesBase := "/projects/" + projectID + "/volumes/" + volumeID
	path := "/"
	var entries []api.FileEntry
	find := func(name string) *api.FileEntry {
		for i := range entries {
			if entries[i].Name == name {
				return &entries[i]
			}
		}
		return nil
	}
	return newBrowse(app, browseConfig{
		title: "Files", cols: []string{"TYPE", "NAME", "SIZE"},
		empty: "Empty directory.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var out api.VolumeFiles
				if err := client.Get(filesBase+"/files?path="+urlEscapeTUI(path), &out); err != nil {
					return fail(err)
				}
				path = out.Path
				entries = out.Entries
				rows := make([]tableRow, 0, len(out.Entries))
				for _, e := range out.Entries {
					kind, size := "file", fmtBytes(e.SizeBytes)
					if e.IsDir {
						kind, size = "dir", "—"
					}
					rows = append(rows, tableRow{id: e.Name, cells: []string{kind, e.Name, size}})
				}
				return data("Files", rows)
			}
		},
		onEnter: func(sel *tableRow) tea.Cmd {
			if e := find(sel.id); e != nil && e.IsDir {
				path = joinPath(path, e.Name)
				return func() tea.Msg { return data("reload:Files", nil) }
			}
			return status("it's a file — use Download")
		},
		extra: func(width int) string { return stMuted.Render("  " + volumeName + ":" + path) },
		actions: []action{
			{label: "Up", run: func(*tableRow) tea.Cmd {
				path = parentPath(path)
				return func() tea.Msg { return data("reload:Files", nil) }
			}},
			{label: "Download", needsRow: true, run: func(sel *tableRow) tea.Cmd {
				e := find(sel.id)
				if e == nil || e.IsDir {
					return status("select a file to download")
				}
				name := e.Name
				full := joinPath(path, name)
				return func() tea.Msg {
					body, err := client.GetRaw(filesBase + "/files/download?path=" + urlEscapeTUI(full))
					if err != nil {
						return fail(err)
					}
					if err := os.WriteFile(name, body, 0o600); err != nil {
						return fail(err)
					}
					return statusMsg(fmt.Sprintf("saved %d bytes to ./%s", len(body), name))
				}
			}},
		},
	})
}

// ── Machine disk usage + nodes ───────────────────────────────────────────────

func newMachineDisk(app *App, machineID string) Screen {
	client := app.client
	measured := ""
	return newBrowse(app, browseConfig{
		title: "Disk usage", cols: []string{"VOLUME", "OWNER", "SIZE"},
		empty: "No measured volumes — choose Refresh, then reopen.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var du api.DiskUsage
				if err := client.Get("/machines/"+machineID+"/disk-usage", &du); err != nil {
					return fail(err)
				}
				measured = orDash(du.MeasuredAt)
				rows := make([]tableRow, 0, len(du.Volumes))
				for _, v := range du.Volumes {
					size := "—"
					if v.SizeBytesActual != nil {
						size = fmtBytes(*v.SizeBytesActual)
					}
					owner := v.ProjectName
					if owner == "" {
						owner = v.ServiceName
					}
					rows = append(rows, tableRow{id: v.Name, cells: []string{v.Name, orDash(owner), size}})
				}
				return data("Disk usage", rows)
			}
		},
		extra: func(width int) string { return stMuted.Render("  measured: " + measured) },
		actions: []action{
			{label: "Refresh", run: func(*tableRow) tea.Cmd {
				return mutate(func() error { return client.Post("/machines/"+machineID+"/disk-usage/refresh", nil, nil) },
					statusMsg("refresh requested — reopen in a moment"))
			}},
		},
	})
}

func newMachineNodes(app *App, machineID string) Screen {
	client := app.client
	return newBrowse(app, browseConfig{
		title: "Nodes", cols: []string{"NODE", "MEMORY FREE", "DISK FREE", "LOAD"},
		empty: "No Proxmox nodes reported (local Docker machine).",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var nodes []api.MachineNode
				if err := client.Get("/machines/"+machineID+"/nodes", &nodes); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(nodes))
				for _, n := range nodes {
					rows = append(rows, tableRow{id: n.Name, cells: []string{
						n.Name, fmtBytes(n.MemFree), fmtBytes(n.DiskFree), fmt.Sprintf("%.2f", n.Load),
					}})
				}
				return data("Nodes", rows)
			}
		},
	})
}

// ── GitHub (installations) ───────────────────────────────────────────────────

func newGithubScreen(app *App) Screen {
	client := app.client
	return newBrowse(app, browseConfig{
		title: "GitHub", cols: []string{"ACCOUNT", "INSTALLATION"},
		empty: "No GitHub accounts connected — install the GitHub App from the dashboard.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var installs []api.GithubInstallation
				if err := client.Get("/github/installations", &installs); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(installs))
				for _, in := range installs {
					rows = append(rows, tableRow{id: in.ID, cells: []string{in.AccountLogin, fmt.Sprintf("%d", in.InstallationID)}})
				}
				return data("GitHub", rows)
			}
		},
	})
}

// ── helpers ──────────────────────────────────────────────────────────────────

func urlEscapeTUI(s string) string {
	r := strings.NewReplacer(" ", "%20", "#", "%23", "?", "%3F", "&", "%26")
	return r.Replace(s)
}

func joinPath(dir, name string) string {
	if dir == "/" {
		return "/" + name
	}
	return dir + "/" + name
}

func parentPath(p string) string {
	if p == "/" || p == "" {
		return "/"
	}
	p = strings.TrimRight(p, "/")
	i := strings.LastIndex(p, "/")
	if i <= 0 {
		return "/"
	}
	return p[:i]
}
