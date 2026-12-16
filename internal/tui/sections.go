package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ownship/cli/internal/api"
)

// Org shared variables, the keychain and notification channels.

// ── Shared Variables (org-level) ───────────────────────────────────────────────────

func newSharedVariablesSection(app *App) Screen {
	client := app.client
	var groups []api.SharedVariable
	return newBrowse(app, browseConfig{
		title: "Shared Variables", cols: []string{"NAME", "VARS", "PROJECTS"},
		empty: "No shared variables — choose New group.", refresh: 0,
		load: func() tea.Cmd {
			return func() tea.Msg {
				var out []api.SharedVariable
				if err := client.Get("/shared-variables", &out); err != nil {
					return fail(err)
				}
				groups = out
				rows := make([]tableRow, 0, len(out))
				for _, g := range out {
					rows = append(rows, tableRow{id: g.ID, cells: []string{
						g.Name, fmt.Sprintf("%d", g.VarCount), fmt.Sprintf("%d", g.ProjectCount),
					}})
				}
				return data("Shared Variables", rows)
			}
		},
		onEnter: func(sel *tableRow) tea.Cmd {
			name := sel.id
			for _, g := range groups {
				if g.ID == sel.id {
					name = g.Name
				}
			}
			return push(newSharedVariableEntries(app, sel.id, name))
		},
		actions: []action{
			{label: "New group", run: func(*tableRow) tea.Cmd {
				return push(newForm("New shared variable", []formField{{Label: "Name", Placeholder: "shared-secrets"}},
					func(v []string) tea.Cmd {
						return func() tea.Msg {
							if err := client.Post("/shared-variables", map[string]any{"name": v[0]}, nil); err != nil {
								return fail(err)
							}
							return popMsg{}
						}
					}))
			}},
			{label: "Delete", danger: true, needsRow: true, confirm: "Delete this shared variable?",
				run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return mutate(func() error { return client.Delete("/shared-variables/" + id) },
						data("reload:Shared Variables", nil))
				}},
		},
	})
}

func newSharedVariableEntries(app *App, groupID, name string) Screen {
	client := app.client
	base := "/shared-variables/" + groupID + "/vars"
	return newBrowse(app, browseConfig{
		title: name, cols: []string{"KEY", ""},
		empty: "No variables — choose Set variable.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var vars []api.EnvVar
				if err := client.Get(base, &vars); err != nil {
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
				return data(name, rows)
			}
		},
		actions: []action{
			{label: "Set variable", run: func(*tableRow) tea.Cmd {
				return push(newForm("Set group var", []formField{
					{Label: "Key", Placeholder: "SHARED_TOKEN"},
					{Label: "Value"},
					{Label: "Secret (on/off)", Value: "on"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						body := map[string]any{"key": v[0], "value": v[1], "isSecret": v[2] != "off"}
						if err := client.Put(base, body, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Remove", danger: true, needsRow: true, confirm: "Remove this variable?",
				run: func(sel *tableRow) tea.Cmd {
					key := sel.id
					return mutate(func() error { return client.Delete(base + "/" + key) },
						data("reload:"+name, nil))
				}},
		},
	})
}

// ── Keychain (Cloudflare / registries / S3 storage) ──────────────────────────

func newKeychainSection(app *App) Screen {
	return newBrowse(app, browseConfig{
		title: "Keychain", cols: []string{"CREDENTIAL", "USE"},
		empty: "",
		load: func() tea.Cmd {
			return func() tea.Msg {
				return data("Keychain", []tableRow{
					{id: "cloudflare", cells: []string{"Cloudflare profiles", "tunnels + custom domains"}},
					{id: "registry", cells: []string{"Container registries", "private image pulls"}},
					{id: "storage", cells: []string{"Backup storage (S3)", "backups + restores"}},
					{id: "github", cells: []string{"GitHub accounts", "private repos + auto-deploy"}},
					{id: "git", cells: []string{"Git connections", "Gitea, GitLab and any Git server"}},
					{id: "tailscale", cells: []string{"Tailscale", "tailnet ingress credentials"}},
					{id: "redhat", cells: []string{"Red Hat subscription", "RHEL VMs register with it"}},
				})
			}
		},
		onEnter: func(sel *tableRow) tea.Cmd {
			switch sel.id {
			case "cloudflare":
				return push(newCloudflareKeys(app))
			case "registry":
				return push(newRegistryKeys(app))
			case "github":
				return push(newGithubScreen(app))
			case "git", "tailscale", "redhat":
				return keychainMore(sel.id)
			default:
				return push(newStorageKeys(app))
			}
		},
	})
}

func newCloudflareKeys(app *App) Screen {
	client := app.client
	return newBrowse(app, browseConfig{
		title: "Cloudflare", cols: []string{"NAME", "DEFAULT DOMAIN", "ACCOUNT"},
		empty: "No Cloudflare profiles — choose Add profile.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var ps []api.CloudflareProfile
				if err := client.Get("/cloudflare/profiles", &ps); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(ps))
				for _, p := range ps {
					rows = append(rows, tableRow{id: p.ID, cells: []string{p.Name, p.DefaultDomain, p.AccountID}})
				}
				return data("Cloudflare", rows)
			}
		},
		actions: []action{
			{label: "Add profile", run: func(*tableRow) tea.Cmd {
				return push(newForm("Add Cloudflare profile", []formField{
					{Label: "Name"}, {Label: "Default domain", Placeholder: "example.com"},
					{Label: "API token"}, {Label: "Account ID"},
					{Label: "Zone ID"}, {Label: "Tunnel ID"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						body := map[string]any{"name": v[0], "defaultDomain": v[1], "apiToken": v[2],
							"accountId": v[3], "zoneId": v[4], "tunnelId": v[5]}
						if err := client.Post("/cloudflare/profiles", body, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Delete", danger: true, needsRow: true, confirm: "Delete this Cloudflare profile?",
				run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return mutate(func() error { return client.Delete("/cloudflare/profiles/" + id) },
						data("reload:Cloudflare", nil))
				}},
		},
	})
}

func newRegistryKeys(app *App) Screen {
	client := app.client
	return newBrowse(app, browseConfig{
		title: "Registries", cols: []string{"NAME", "HOST", "USERNAME"},
		empty: "No registry credentials — choose Add credential.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var rs []api.Registry
				if err := client.Get("/registries", &rs); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(rs))
				for _, r := range rs {
					rows = append(rows, tableRow{id: r.ID, cells: []string{r.Name, r.Host, r.Username}})
				}
				return data("Registries", rows)
			}
		},
		actions: []action{
			{label: "Add credential", run: func(*tableRow) tea.Cmd {
				return push(newForm("Add registry credential", []formField{
					{Label: "Name"}, {Label: "Host", Placeholder: "ghcr.io"},
					{Label: "Username"}, {Label: "Password / token"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						body := map[string]any{"name": v[0], "host": v[1], "username": v[2], "password": v[3]}
						if err := client.Post("/registries", body, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Delete", danger: true, needsRow: true, confirm: "Delete this credential?",
				run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return mutate(func() error { return client.Delete("/registries/" + id) },
						data("reload:Registries", nil))
				}},
		},
	})
}

func newStorageKeys(app *App) Screen {
	client := app.client
	return newBrowse(app, browseConfig{
		title: "Storage", cols: []string{"NAME", "ENDPOINT", "BUCKET"},
		empty: "No storage profiles — choose Add profile.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var ps []api.StorageProfile
				if err := client.Get("/storage", &ps); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(ps))
				for _, p := range ps {
					rows = append(rows, tableRow{id: p.ID, cells: []string{p.Name, p.Endpoint, p.Bucket}})
				}
				return data("Storage", rows)
			}
		},
		actions: []action{
			{label: "Add profile", run: func(*tableRow) tea.Cmd {
				return push(newForm("Add S3 storage profile", []formField{
					{Label: "Name"}, {Label: "Endpoint", Placeholder: "https://s3.example.com"},
					{Label: "Bucket"}, {Label: "Region", Value: "auto"},
					{Label: "Access key"}, {Label: "Secret key"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						body := map[string]any{"name": v[0], "endpoint": v[1], "bucket": v[2],
							"region": v[3], "accessKeyId": v[4], "secretAccessKey": v[5]}
						if err := client.Post("/storage", body, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Delete", danger: true, needsRow: true, confirm: "Delete this storage profile?",
				run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return mutate(func() error { return client.Delete("/storage/" + id) },
						data("reload:Storage", nil))
				}},
		},
	})
}

// ── Notification channels ────────────────────────────────────────────────────

var defaultChannelEvents = []string{"deploy_failed", "incident_opened", "incident_resolved", "machine_offline"}

func newChannelsSection(app *App) Screen {
	client := app.client
	return newBrowse(app, browseConfig{
		title: "Channels", cols: []string{"NAME", "TYPE"},
		empty: "No delivery channels — choose Add email, Add webhook or Add ntfy.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var chans []api.NotificationChannel
				if err := client.Get("/notifications/channels", &chans); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(chans))
				for _, c := range chans {
					rows = append(rows, tableRow{id: c.ID, cells: []string{c.Name, c.Type}})
				}
				return data("Channels", rows)
			}
		},
		actions: []action{
			{label: "Add email", run: func(*tableRow) tea.Cmd {
				return push(newForm("Add email channel", []formField{
					{Label: "Name"}, {Label: "Email"},
					{Label: "Events (comma, blank = defaults)"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						body := map[string]any{"type": "email", "name": v[0], "email": v[1], "events": channelEvents(v[2])}
						if err := client.Post("/notifications/channels", body, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Add webhook", run: func(*tableRow) tea.Cmd {
				return push(newForm("Add webhook channel", []formField{
					{Label: "Name"}, {Label: "URL"}, {Label: "Signing secret (optional)"},
					{Label: "Events (comma, blank = defaults)"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						body := map[string]any{"type": "webhook", "name": v[0], "url": v[1], "events": channelEvents(v[3])}
						if v[2] != "" {
							body["secret"] = v[2]
						}
						if err := client.Post("/notifications/channels", body, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Add ntfy", run: func(*tableRow) tea.Cmd {
				return push(newForm("Add ntfy channel", []formField{
					{Label: "Name"}, {Label: "Topic"}, {Label: "Server (blank = https://ntfy.sh)"},
					{Label: "Access token (optional)"}, {Label: "Events (comma, blank = defaults)"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						body := map[string]any{"type": "ntfy", "name": v[0], "topic": v[1], "events": channelEvents(v[4])}
						if v[2] != "" {
							body["serverUrl"] = v[2]
						}
						if v[3] != "" {
							body["token"] = v[3]
						}
						if err := client.Post("/notifications/channels", body, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Test", needsRow: true, run: func(sel *tableRow) tea.Cmd {
				id := sel.id
				return mutate(func() error { return client.Post("/notifications/channels/"+id+"/test", nil, nil) },
					statusMsg("test notification sent"))
			}},
			{label: "Remove", danger: true, needsRow: true, confirm: "Delete this channel?",
				run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return mutate(func() error { return client.Delete("/notifications/channels/" + id) },
						data("reload:Channels", nil))
				}},
		},
	})
}

func channelEvents(csv string) []string {
	if csv == "" {
		return defaultChannelEvents
	}
	var out []string
	for _, e := range strings.Split(csv, ",") {
		if e = strings.TrimSpace(e); e != "" {
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		return defaultChannelEvents
	}
	return out
}
