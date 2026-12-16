package tui

import (
	"fmt"
	"strconv"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ownship/cli/internal/api"
)

// Project tabs that bring the TUI to parity with the dashboard, each a browseScreen.

// ── Settings ─────────────────────────────────────────────────────────────────

func newSettingsTab(app *App, projectID string) Screen {
	client := app.client
	base := "/projects/" + projectID
	// Stashed on load to pre-fill forms and the ingress toggle.
	var proj api.Project
	onOff := func(b bool) string {
		if b {
			return "on"
		}
		return "off"
	}
	return newBrowse(app, browseConfig{
		title: "Settings", cols: []string{"SETTING", "VALUE"},
		empty: "loading…", refresh: 0,
		load: func() tea.Cmd {
			return func() tea.Msg {
				var p api.Project
				if err := client.Get(base, &p); err != nil {
					return fail(err)
				}
				proj = p
				sleep := "off"
				if p.SleepAfterMinutes != nil {
					sleep = fmt.Sprintf("%d min", *p.SleepAfterMinutes)
				}
				rows := []tableRow{
					{id: "name", cells: []string{"name", p.Name}},
					{id: "resources", cells: []string{"resources", fmt.Sprintf("%d MB · %d vCPU", p.MemoryMB, p.Vcpu)}},
					{id: "ingress", cells: []string{"ingress", p.Ingress}},
					{id: "health", cells: []string{"health check", onOff(p.HealthEnabled) + "  " + orDash(p.HealthPath)}},
					{id: "rollback", cells: []string{"auto-rollback", onOff(p.AutoRollback)}},
					{id: "cache", cells: []string{"build cache", onOff(p.BuildCache)}},
					{id: "previews", cells: []string{"previews", fmt.Sprintf("%s  (max %d)", onOff(p.PreviewsEnabled), p.MaxPreviews)}},
					{id: "sleep", cells: []string{"auto-sleep", sleep}},
					{id: "wake", cells: []string{"wake on request", onOff(p.WakeOnRequest)}},
					{id: "update", cells: []string{"auto-update", onOff(p.AutoUpdateEnabled)}},
					{id: "statuspage", cells: []string{"status page", onOff(p.StatusPageEnabled)}},
					{id: "prehook", cells: []string{"pre-deploy hook", orDash(deref(p.PreDeployCmd))}},
					{id: "posthook", cells: []string{"post-deploy hook", orDash(deref(p.PostDeployCmd))}},
				}
				return data("Settings", rows)
			}
		},
		actions: []action{
			{label: "Edit", run: func(*tableRow) tea.Cmd {
				return push(newForm("Edit settings", []formField{
					{Label: "Name", Value: proj.Name},
					{Label: "Memory (MB)", Value: fmt.Sprintf("%d", proj.MemoryMB)},
					{Label: "vCPU", Value: fmt.Sprintf("%d", proj.Vcpu)},
					{Label: "Health path", Value: proj.HealthPath},
					{Label: "Health timeout (s)", Value: fmt.Sprintf("%d", proj.HealthTimeoutSeconds)},
					{Label: "Max previews", Value: fmt.Sprintf("%d", proj.MaxPreviews)},
					{Label: "Auto-sleep minutes (blank = off)", Value: sleepValue(proj.SleepAfterMinutes)},
					{Label: "Pre-deploy hook (blank = off)", Value: deref(proj.PreDeployCmd)},
					{Label: "Post-deploy hook (blank = off)", Value: deref(proj.PostDeployCmd)},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						body := map[string]any{}
						putStr(body, "name", v[0])
						putInt(body, "memoryMb", v[1])
						putInt(body, "vcpu", v[2])
						putStr(body, "healthPath", v[3])
						putInt(body, "healthTimeoutSeconds", v[4])
						putInt(body, "maxPreviews", v[5])
						if v[6] == "" {
							body["sleepAfterMinutes"] = nil
						} else if n, ok := atoi(v[6]); ok {
							body["sleepAfterMinutes"] = n
						}
						// Hooks: blank clears (nullable), non-blank sets.
						if v[7] == "" {
							body["preDeployCmd"] = nil
						} else {
							body["preDeployCmd"] = v[7]
						}
						if v[8] == "" {
							body["postDeployCmd"] = nil
						} else {
							body["postDeployCmd"] = v[8]
						}
						if len(body) == 0 {
							return statusMsg("nothing changed")
						}
						if err := client.Patch(base, body); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Flags", run: func(*tableRow) tea.Cmd {
				return push(newForm("Toggle flags (on/off)", []formField{
					{Label: "Health check", Value: onOff(proj.HealthEnabled)},
					{Label: "Auto-rollback", Value: onOff(proj.AutoRollback)},
					{Label: "Build cache", Value: onOff(proj.BuildCache)},
					{Label: "Previews", Value: onOff(proj.PreviewsEnabled)},
					{Label: "Auto-update", Value: onOff(proj.AutoUpdateEnabled)},
					{Label: "Status page", Value: onOff(proj.StatusPageEnabled)},
					{Label: "Wake on request", Value: onOff(proj.WakeOnRequest)},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						body := map[string]any{
							"healthEnabled":     v[0] == "on",
							"autoRollback":      v[1] == "on",
							"buildCache":        v[2] == "on",
							"previewsEnabled":   v[3] == "on",
							"autoUpdateEnabled": v[4] == "on",
							"statusPageEnabled": v[5] == "on",
							"wakeOnRequest":     v[6] == "on",
						}
						if err := client.Patch(base, body); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Ingress", run: func(*tableRow) tea.Cmd {
				next := "cloudflare"
				if proj.Ingress == "cloudflare" {
					next = "none"
				}
				return mutate(func() error {
					return client.Patch(base+"/ingress", map[string]any{"ingress": next})
				}, data("reload:Settings", nil))
			}},
			{label: "Password", run: func(*tableRow) tea.Cmd {
				return push(newForm("Basic Auth (blank both = remove)", []formField{
					{Label: "User"},
					{Label: "Password"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						if v[0] == "" && v[1] == "" {
							if err := client.Delete(base + "/basic-auth"); err != nil {
								return fail(err)
							}
							return popMsg{}
						}
						if err := client.Put(base+"/basic-auth", map[string]any{"user": v[0], "password": v[1]}, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Rotate link", run: func(*tableRow) tea.Cmd {
				return mutate(func() error {
					return client.Post(base+"/status-page/rotate", nil, nil)
				}, statusMsg("status-page link rotated"))
			}},
			{label: "Deploy hook", run: func(*tableRow) tea.Cmd {
				// Mints (or rotates) the CI trigger URL and shows it once.
				return func() tea.Msg {
					var resp struct {
						URL string `json:"url"`
					}
					if err := client.Post(base+"/deploy-hook", nil, &resp); err != nil {
						return fail(err)
					}
					return pushMsg{screen: newInfoScreen("CI deploy trigger (shown once)",
						"POST this URL from CI to deploy — the previous URL, if any, is now dead.",
						resp.URL,
						"curl -X POST "+resp.URL)}
				}
			}},
			{label: "Heartbeat", run: func(*tableRow) tea.Cmd {
				return push(newForm("Heartbeat instead of probes (blank = off)", []formField{
					{Label: "Expect a ping every (minutes)"},
					{Label: "Grace (minutes, default 1)"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						body := map[string]any{"enabled": false}
						if v[0] != "" {
							every, err := strconv.Atoi(v[0])
							if err != nil || every < 1 {
								return fail(fmt.Errorf("minutes must be a whole number"))
							}
							grace := 1
							if v[1] != "" {
								if grace, err = strconv.Atoi(v[1]); err != nil || grace < 0 {
									return fail(fmt.Errorf("grace must be a whole number of minutes"))
								}
							}
							body = map[string]any{"enabled": true, "intervalSeconds": every * 60, "graceSeconds": grace * 60}
						}
						var resp struct {
							URL string `json:"url"`
						}
						if err := client.Put(base+"/heartbeat", body, &resp); err != nil {
							return fail(err)
						}
						if resp.URL == "" {
							return popMsg{}
						}
						return pushMsg{screen: newInfoScreen("Heartbeat URL (shown once)",
							"Call it from the app or a cron; a missed ping marks the project down.",
							resp.URL,
							"curl -fsS -m 10 "+resp.URL)}
					}
				}))
			}},
			{label: "Migrate", run: func(*tableRow) tea.Cmd {
				return push(newForm("Migrate to another machine", []formField{
					{Label: "Target machine (name)"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						machineID, err := findMachine(client, v[0])
						if err != nil {
							return fail(err)
						}
						if err := client.Post(base+"/migration", map[string]any{"targetMachineId": machineID}, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Private links", run: func(*tableRow) tea.Cmd {
				return push(newProjectLinks(app, projectID))
			}},
		},
	})
}

// ── Shared variables (attach to project) ──────────────────────────────────────────

func newProjectGroupsTab(app *App, projectID string) Screen {
	client := app.client
	base := "/projects/" + projectID
	return newBrowse(app, browseConfig{
		title: "Groups", cols: []string{"NAME", "ORDER"},
		empty: "No shared variables attached — choose Attach.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var groups []api.AttachedGroup
				if err := client.Get(base+"/shared-variables", &groups); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(groups))
				for _, g := range groups {
					rows = append(rows, tableRow{id: g.GroupID, cells: []string{g.Name, fmt.Sprintf("%d", g.Position)}})
				}
				return data("Groups", rows)
			}
		},
		actions: []action{
			{label: "Attach", run: func(*tableRow) tea.Cmd {
				return push(newForm("Attach shared variable", []formField{
					{Label: "Group name"},
					{Label: "Order (0 = first)", Value: "0"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						groupID, err := findSharedVariable(client, v[0])
						if err != nil {
							return fail(err)
						}
						body := map[string]any{}
						if n, ok := atoi(v[1]); ok {
							body["position"] = n
						}
						if err := client.Post(base+"/shared-variables/"+groupID, body, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Detach", danger: true, needsRow: true, confirm: "Detach this shared variable?",
				run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return mutate(func() error { return client.Delete(base + "/shared-variables/" + id) },
						data("reload:Groups", nil))
				}},
		},
	})
}

// ── Alerts ───────────────────────────────────────────────────────────────────

func newAlertsTab(app *App, projectID string) Screen {
	client := app.client
	base := "/projects/" + projectID + "/alerts"
	var rules []api.AlertRule
	return newBrowse(app, browseConfig{
		title: "Alerts", cols: []string{"METRIC", "THRESHOLD", "WINDOW", "ENABLED"},
		empty: "No alert rules — choose Add rule.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var out []api.AlertRule
				if err := client.Get(base, &out); err != nil {
					return fail(err)
				}
				rules = out
				rows := make([]tableRow, 0, len(out))
				for _, r := range out {
					enabled := "on"
					if !r.Enabled {
						enabled = "off"
					}
					rows = append(rows, tableRow{id: r.ID, cells: []string{
						r.Metric, fmt.Sprintf("%g", r.Threshold), fmt.Sprintf("%dm", r.WindowMinutes), enabled,
					}})
				}
				return data("Alerts", rows)
			}
		},
		actions: []action{
			{label: "Add rule", run: func(*tableRow) tea.Cmd {
				return push(newForm("Add alert rule", []formField{
					{Label: "Metric (cpu | memory | restarts)", Value: "cpu"},
					{Label: "Threshold", Placeholder: "80"},
					{Label: "Window (minutes)", Value: "5"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						body := map[string]any{"metric": v[0]}
						if f, err := parseFloat(v[1]); err == nil {
							body["threshold"] = f
						} else {
							return fail(fmt.Errorf("threshold must be a number"))
						}
						if n, ok := atoi(v[2]); ok {
							body["windowMinutes"] = n
						}
						if err := client.Post(base, body, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Toggle", needsRow: true, run: func(sel *tableRow) tea.Cmd {
				id := sel.id
				enabled := true
				for _, r := range rules {
					if r.ID == id {
						enabled = !r.Enabled
					}
				}
				return mutate(func() error {
					return client.Patch(base+"/"+id, map[string]any{"enabled": enabled})
				}, data("reload:Alerts", nil))
			}},
			{label: "Remove", danger: true, needsRow: true, confirm: "Delete this alert rule?",
				run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return mutate(func() error { return client.Delete(base + "/" + id) },
						data("reload:Alerts", nil))
				}},
			{label: "Log alerts", run: func(*tableRow) tea.Cmd {
				return push(newLogAlertsScreen(app, projectID))
			}},
		},
	})
}

// ── Log alerts (patterns over runtime logs, matched by the gateway) ─────────

type logAlertRuleWire struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Pattern         string `json:"pattern"`
	IsRegex         bool   `json:"isRegex"`
	CooldownMinutes int    `json:"cooldownMinutes"`
	Enabled         bool   `json:"enabled"`
}

func newLogAlertsScreen(app *App, projectID string) Screen {
	client := app.client
	base := "/projects/" + projectID + "/log-alerts"
	var rules []logAlertRuleWire
	return newBrowse(app, browseConfig{
		title: "Log alerts", cols: []string{"NAME", "PATTERN", "KIND", "COOLDOWN", "ENABLED"},
		empty: "No log alerts — choose Add.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var out []logAlertRuleWire
				if err := client.Get(base, &out); err != nil {
					return fail(err)
				}
				rules = out
				rows := make([]tableRow, 0, len(out))
				for _, r := range out {
					kind := "substring"
					if r.IsRegex {
						kind = "regex"
					}
					enabled := "on"
					if !r.Enabled {
						enabled = "off"
					}
					rows = append(rows, tableRow{id: r.ID, cells: []string{
						r.Name, r.Pattern, kind, fmt.Sprintf("%dm", r.CooldownMinutes), enabled,
					}})
				}
				return data("Log alerts", rows)
			}
		},
		actions: []action{
			{label: "Add", run: func(*tableRow) tea.Cmd {
				return push(newForm("Add log alert", []formField{
					{Label: "Name", Placeholder: "Fatal errors"},
					{Label: "Pattern", Placeholder: "FATAL"},
					{Label: "Regex? (on/off)", Value: "off"},
					{Label: "Cooldown (minutes)", Value: "15"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						body := map[string]any{"name": v[0], "pattern": v[1], "isRegex": v[2] == "on"}
						if n, ok := atoi(v[3]); ok {
							body["cooldownMinutes"] = n
						}
						if err := client.Post(base, body, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Toggle", needsRow: true, run: func(sel *tableRow) tea.Cmd {
				id := sel.id
				enabled := true
				for _, r := range rules {
					if r.ID == id {
						enabled = !r.Enabled
					}
				}
				return mutate(func() error {
					return client.Patch(base+"/"+id, map[string]any{"enabled": enabled})
				}, data("reload:Log alerts", nil))
			}},
			{label: "Events", run: func(*tableRow) tea.Cmd {
				return func() tea.Msg {
					var events []struct {
						RuleName string `json:"ruleName"`
						Ts       string `json:"ts"`
						Line     string `json:"line"`
					}
					if err := client.Get(base+"/events", &events); err != nil {
						return fail(err)
					}
					if len(events) == 0 {
						return statusMsg("no matches recorded yet")
					}
					lines := []string{"Recent matched log lines:"}
					for _, e := range events {
						line := e.Line
						if len(line) > 80 {
							line = line[:80] + "…"
						}
						lines = append(lines, e.Ts+"  ["+e.RuleName+"]  "+line)
					}
					return pushMsg{screen: newInfoScreen("Log alert matches", lines...)}
				}
			}},
			{label: "Remove", danger: true, needsRow: true, confirm: "Delete this log alert?",
				run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return mutate(func() error { return client.Delete(base + "/" + id) },
						data("reload:Log alerts", nil))
				}},
		},
	})
}

// ── Uptime ───────────────────────────────────────────────────────────────────

func newUptimeTab(app *App, projectID string) Screen {
	client := app.client
	base := "/projects/" + projectID
	summary := ""
	return newBrowse(app, browseConfig{
		title: "Uptime", cols: []string{"STATE", "TYPE", "OPENED", "RESOLVED", "CAUSE"},
		empty: "No incidents recorded.", refresh: 30 * time.Second,
		load: func() tea.Cmd {
			return func() tea.Msg {
				var up api.UptimeResult
				if err := client.Get(base+"/uptime", &up); err != nil {
					return fail(err)
				}
				if up.Uptime24h == nil {
					summary = "24h uptime: no URL checks yet (needs a public Cloudflare route)"
				} else {
					summary = fmt.Sprintf("24h uptime: %.1f%%", *up.Uptime24h)
				}
				if label := api.StateLabel(up.State); label != "" {
					summary = "Status: " + label + "   " + summary
				}
				var incidents []api.Incident
				if err := client.Get(base+"/incidents", &incidents); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(incidents))
				for _, in := range incidents {
					state, resolved := "open", "—"
					if in.ResolvedAt != nil {
						state, resolved = "resolved", *in.ResolvedAt
					}
					cause := "—"
					if in.Cause != nil {
						cause = *in.Cause
					}
					rows = append(rows, tableRow{id: in.ID, status: state, cells: []string{state, api.IncidentKindLabel(in.Kind), in.OpenedAt, resolved, cause}})
				}
				return data("Uptime", rows)
			}
		},
		extra: func(width int) string {
			if summary == "" {
				return ""
			}
			return stTitle.Render("  " + summary)
		},
	})
}

// ── Backups (shared by project and database) ─────────────────────────────────

// newBackupsBrowse lists backups for /projects/:id or /databases/:id; needs an S3 profile.
func newBackupsBrowse(app *App, base string) Screen {
	client := app.client
	return newBrowse(app, browseConfig{
		title: "Backups", cols: []string{"KIND", "STATUS", "SIZE", "CREATED"},
		empty: "No backups — choose Back up now (needs an S3 storage profile).", refresh: 6 * time.Second,
		load: func() tea.Cmd {
			return func() tea.Msg {
				var backups []api.Backup
				if err := client.Get(base+"/backups", &backups); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(backups))
				for _, b := range backups {
					size := "—"
					if b.SizeBytes != nil {
						size = fmtBytes(*b.SizeBytes)
					}
					rows = append(rows, tableRow{id: b.ID, status: b.Status, cells: []string{b.Kind, b.Status, size, b.CreatedAt}})
				}
				return data("Backups", rows)
			}
		},
		actions: []action{
			{label: "Back up now", run: func(*tableRow) tea.Cmd {
				return push(newForm("Back up now", []formField{
					{Label: "Storage profile (name)"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						id, err := findStorage(client, v[0])
						if err != nil {
							return fail(err)
						}
						if err := client.Post(base+"/backups", map[string]any{"storageProfileId": id}, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Restore", danger: true, needsRow: true, confirm: "Restore this backup? It overwrites current data.",
				run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return mutate(func() error { return client.Post("/backups/"+id+"/restore", nil, nil) },
						statusMsg("restore started"))
				}},
			{label: "Delete", danger: true, needsRow: true, confirm: "Delete this backup?",
				run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return mutate(func() error { return client.Delete("/backups/" + id) },
						data("reload:Backups", nil))
				}},
			{label: "Schedule", run: func(*tableRow) tea.Cmd {
				return push(newForm("Backup schedule", []formField{
					{Label: "Storage profile (name)"},
					{Label: "Cron", Placeholder: "0 3 * * *"},
					{Label: "Keep (count)", Value: "7"},
					{Label: "Enabled (on/off)", Value: "on"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						id, err := findStorage(client, v[0])
						if err != nil {
							return fail(err)
						}
						body := map[string]any{"storageProfileId": id, "cron": v[1], "enabled": v[3] != "off"}
						if n, ok := atoi(v[2]); ok {
							body["retentionCount"] = n
						}
						if err := client.Put(base+"/backup-policy", body, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
		},
	})
}

// ── Command-run history ──────────────────────────────────────────────────────

func newCommandRuns(app *App, base string) Screen {
	client := app.client
	return newBrowse(app, browseConfig{
		title: "Command runs", cols: []string{"COMMAND", "STATUS", "EXIT", "STARTED"},
		empty: "No command runs yet.", refresh: 4 * time.Second,
		load: func() tea.Cmd {
			return func() tea.Msg {
				var runs []api.CommandRun
				if err := client.Get(base+"/command-runs", &runs); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(runs))
				for _, r := range runs {
					exit := "—"
					if r.ExitCode != nil {
						exit = fmt.Sprintf("%d", *r.ExitCode)
					}
					rows = append(rows, tableRow{id: r.ID, status: r.Status, cells: []string{
						r.Command, r.Status, exit, r.StartedAt,
					}})
				}
				return data("Command runs", rows)
			}
		},
	})
}

// ── small helpers ────────────────────────────────────────────────────────────

func sleepValue(m *int) string {
	if m == nil {
		return ""
	}
	return fmt.Sprintf("%d", *m)
}

func putStr(body map[string]any, key, v string) {
	if v != "" {
		body[key] = v
	}
}

func putInt(body map[string]any, key, v string) {
	if n, ok := atoi(v); ok {
		body[key] = n
	}
}

func parseFloat(s string) (float64, error) {
	var f float64
	_, err := fmt.Sscanf(s, "%g", &f)
	return f, err
}

// Resolve a name or id to an id.
func findSharedVariable(client *api.Client, needle string) (string, error) {
	var groups []api.SharedVariable
	if err := client.Get("/shared-variables", &groups); err != nil {
		return "", err
	}
	for _, g := range groups {
		if g.ID == needle || g.Name == needle {
			return g.ID, nil
		}
	}
	return "", fmt.Errorf("no shared variable matching %q", needle)
}

func findStorage(client *api.Client, needle string) (string, error) {
	if needle == "" {
		return "", fmt.Errorf("a storage profile name is required (add one under Keychain)")
	}
	var ps []api.StorageProfile
	if err := client.Get("/storage", &ps); err != nil {
		return "", err
	}
	for _, p := range ps {
		if p.ID == needle || p.Name == needle {
			return p.ID, nil
		}
	}
	return "", fmt.Errorf("no storage profile matching %q", needle)
}

func findCloudflareProfile(client *api.Client, needle string) (string, error) {
	var ps []api.CloudflareProfile
	if err := client.Get("/cloudflare/profiles", &ps); err != nil {
		return "", err
	}
	for _, p := range ps {
		if p.ID == needle || p.Name == needle {
			return p.ID, nil
		}
	}
	return "", fmt.Errorf("no Cloudflare profile matching %q", needle)
}
