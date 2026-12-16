package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ownship/cli/internal/api"
)

// menuItem is one entry of a menu screen: what it is, and the screen it opens.
type menuItem struct {
	label string
	about string
	open  func() tea.Cmd
}

func newMenu(app *App, title string, items []menuItem) Screen {
	return newBrowse(app, browseConfig{
		title: title,
		cols:  []string{"", ""},
		load: func() tea.Cmd {
			rows := make([]tableRow, len(items))
			for i, it := range items {
				rows[i] = tableRow{id: fmt.Sprint(i), cells: []string{it.label, it.about}}
			}
			return func() tea.Msg { return data(title, rows) }
		},
		onEnter: func(sel *tableRow) tea.Cmd {
			i, _ := atoi(sel.id)
			return items[i].open()
		},
	})
}

// cmdItem opens a command's output as a screen, with actions beside it.
func cmdItem(label, about, projectID string, args []string, actions func(title string) []action) menuItem {
	return menuItem{label: label, about: about, open: func() tea.Cmd {
		var acts []action
		if actions != nil {
			acts = actions(label)
		}
		return push(newCommandScreen(label, projectID, args, acts))
	}}
}

// flagsFrom appends --flag value for every non-empty value, in order.
func flagsFrom(args []string, pairs ...string) []string {
	for i := 0; i+1 < len(pairs); i += 2 {
		if v := strings.TrimSpace(pairs[i+1]); v != "" {
			args = append(args, pairs[i], v)
		}
	}
	return args
}

func need(v, what string) error {
	if strings.TrimSpace(v) == "" {
		return fmt.Errorf("%s is required", what)
	}
	return nil
}

// ── Machine ─────────────────────────────────────────────────────────────────

// machineMore is the machine's sections beyond the overview, as on its dashboard page.
func machineMore(app *App, h api.Machine) action {
	return action{label: "More", run: func(*tableRow) tea.Cmd {
		if app.staffScope {
			return push(newMenu(app, h.Name+" sections", staffMachineItems(app, h)))
		}
		return push(newMenu(app, h.Name+" sections", machineItems(h)))
	}}
}

func machineItems(h api.Machine) []menuItem {
	id := h.ID
	m := func(rest ...string) []string { return append([]string{"machine", rest[0], id}, rest[1:]...) }
	return []menuItem{
		cmdItem("Hardware", "disks, temperatures, UPS and power cost", "", m("hardware"), func(t string) []action {
			return []action{{label: "Power price", run: func(*tableRow) tea.Cmd {
				return commandForm("Power price", "", []formField{{Label: "Price per kWh (blank = off)", Placeholder: "0.25"}},
					func(v []string) ([]string, error) {
						if v[0] == "" {
							v[0] = "off"
						}
						return m("power-price", v[0]), nil
					})
			}}}
		}),
		cmdItem("Live usage", "CPU and memory of its projects, 24h peak", "", m("usage"), nil),
		cmdItem("Alerts", "failing disk, temperature, UPS, memory and disk space", "", m("alerts"), func(t string) []action {
			return []action{
				{label: "Add", run: func(*tableRow) tea.Cmd {
					return commandForm("Machine alert", "", []formField{
						{Label: "Metric (memory_allocated_pct | disk_free_low_gb | smart_failing | temperature_above_c | ups_on_battery | ups_runtime_below_min)"},
						{Label: "Threshold (blank for on/off rules)"}, {Label: "Cooldown minutes (optional)"},
					}, func(v []string) ([]string, error) {
						return flagsFrom(m("alerts", "add"), "--metric", v[0], "--threshold", v[1], "--cooldown", v[2]), need(v[0], "the metric")
					})
				}},
				{label: "On/off", run: func(*tableRow) tea.Cmd {
					return commandForm("Toggle alert", "", []formField{{Label: "Alert id"}, {Label: "on | off", Value: "off"}},
						func(v []string) ([]string, error) {
							return m("alerts", "toggle", v[0], v[1]), need(v[0], "the alert id")
						})
				}},
				{label: "Remove", run: func(*tableRow) tea.Cmd {
					return commandForm("Remove alert", "", []formField{{Label: "Alert id"}},
						func(v []string) ([]string, error) {
							return m("alerts", "rm", v[0], "--yes"), need(v[0], "the alert id")
						})
				}},
			}
		}),
		cmdItem("Bridges", "network bridges and the pickers that show them", "", m("interfaces"), func(t string) []action {
			toggle := func(verb string) action {
				return action{label: strings.ToUpper(verb[:1]) + verb[1:], run: func(*tableRow) tea.Cmd {
					return commandForm(verb+" a bridge", "", []formField{{Label: "Bridge"}},
						func(v []string) ([]string, error) { return m("interfaces", verb, v[0]), need(v[0], "the bridge") })
				}}
			}
			return []action{toggle("hide"), toggle("show")}
		}),
		cmdItem("Private ingress", "LAN and tailnet ingress for its projects", "", m("ingress"), func(t string) []action {
			return []action{{label: "Change", run: func(*tableRow) tea.Cmd {
				return commandForm("Private ingress", "", []formField{
					{Label: "LAN domain (e.g. lab.home.arpa, off to disable, blank keeps)"},
					{Label: "LAN HTTPS port (blank keeps)"},
					{Label: "Tailscale profile (name, off to disable, blank keeps)"},
				}, func(v []string) ([]string, error) {
					return flagsFrom(m("ingress"), "--lan-domain", v[0], "--lan-port", v[1], "--tailscale", v[2]), nil
				})
			}}}
		}),
		cmdItem("LAN CA", "the certificate to trust for LAN ingress", "", m("lan-ca"), func(t string) []action {
			return []action{{label: "Save to file", run: func(*tableRow) tea.Cmd {
				return commandForm("Save the LAN CA", "", []formField{{Label: "File", Value: "ownship-lan-ca.pem"}},
					func(v []string) ([]string, error) { return m("lan-ca", "--out", v[0]), need(v[0], "the file") })
			}}}
		}),
		cmdItem("VM images", "cloud images for VM guests", "", m("images"), func(t string) []action {
			return []action{
				{label: "Download", run: func(*tableRow) tea.Cmd {
					return commandForm("Download a catalogue image", "", []formField{{Label: "Catalogue image id"}},
						func(v []string) ([]string, error) { return m("images", "download", v[0]), need(v[0], "the image") })
				}},
				{label: "Add from link", run: func(*tableRow) tea.Cmd {
					return commandForm("Add an image", "", []formField{
						{Label: "Id"}, {Label: "SHA-256"}, {Label: "Link (https://…)"}, {Label: "Label (optional)"}, {Label: "Family (optional)"},
					}, func(v []string) ([]string, error) {
						return flagsFrom(m("images", "add"), "--id", v[0], "--sha256", v[1], "--url", v[2], "--label", v[3], "--family", v[4]),
							need(v[0]+v[1], "the id and sha256")
					})
				}},
				{label: "Remove", run: func(*tableRow) tea.Cmd {
					return commandForm("Remove an image", "", []formField{{Label: "Image"}},
						func(v []string) ([]string, error) { return m("images", "rm", v[0], "--yes"), need(v[0], "the image") })
				}},
			}
		}),
		cmdItem("Runtime", "default guest (LXC or VM), VM capability", "", m("runtime"), func(t string) []action {
			return []action{
				{label: "Default runtime", run: func(*tableRow) tea.Cmd {
					return commandForm("Default runtime", "", []formField{{Label: "lxc | vm", Value: "lxc"}},
						func(v []string) ([]string, error) { return m("runtime", v[0]), need(v[0], "the runtime") })
				}},
				{label: "Default engine", run: func(*tableRow) tea.Cmd {
					return commandForm("Default container engine", "", []formField{{Label: "docker | podman | podman_rootless", Value: "docker"}},
						func(v []string) ([]string, error) { return m("engine", v[0]), need(v[0], "the engine") })
				}},
			}
		}),
		cmdItem("Sleep suggestions", "idle projects worth sleeping", "", m("sleep-suggestions"), nil),
		{label: "Agent update", about: "restart the agent into the latest release", open: func() tea.Cmd {
			return push(newDocScreen("Agent update", func() (string, error) {
				return "Agent " + orDash(h.AgentVersion) + ". Updating restarts it into the latest signed release;\n" +
					"running workloads keep running.", nil
			}, []action{commandAction("Update now", "Restart the agent into the latest release?", "", "", m("update")...)}))
		}},
	}
}

// staffMachineItems are read-only views for staff, over the /admin mount the api gives them.
func staffMachineItems(app *App, h api.Machine) []menuItem {
	view := func(label, about, path string) menuItem {
		return menuItem{label: label, about: about, open: func() tea.Cmd {
			return push(newJSONScreen(app.client, label, "/machines/"+h.ID+path, nil))
		}}
	}
	return []menuItem{
		view("Hardware", "disks, temperatures, UPS and power", "/hardware"),
		view("Live usage", "CPU and memory of its projects", "/usage"),
		view("Alerts", "the machine's alert rules", "/alerts"),
		view("Bridges", "network bridges", "/network-interfaces"),
		view("VM images", "cloud images for VM guests", "/vm-images"),
		view("Sleep suggestions", "idle projects worth sleeping", "/sleep-suggestions"),
	}
}

// ── Project ─────────────────────────────────────────────────────────────────

func projectMore(app *App, p api.Project) action {
	return action{label: "More", run: func(*tableRow) tea.Cmd {
		return push(newMenu(app, p.Name+" operations", projectItems(p)))
	}}
}

func projectItems(p api.Project) []menuItem {
	pid := p.ID
	items := []menuItem{}
	if p.Template != nil {
		items = append(items, cmdItem("Template", "updates, first login and setup", pid, []string{"template"}, func(t string) []action {
			return []action{
				commandAction("Update", "Apply the template's update and redeploy?", t, pid, "template", "update", "--yes"),
				{label: "First login", run: func(*tableRow) tea.Cmd {
					return push(newCommandScreen("First login", pid, []string{"template", "credentials"}, nil))
				}},
				commandAction("Setup done", "", t, pid, "template", "setup", "done"),
			}
		}))
	}
	items = append(items,
		cmdItem("Failover", "redeploy on a standby machine when this one stays offline", pid, []string{"failover"}, func(t string) []action {
			return []action{
				{label: "Set", run: func(*tableRow) tea.Cmd {
					return commandForm("Failover", pid, []formField{{Label: "Standby machine"}, {Label: "After minutes offline (optional)"}},
						func(v []string) ([]string, error) {
							return flagsFrom([]string{"failover", "set"}, "--standby", v[0], "--after", v[1]), need(v[0], "the standby machine")
						})
				}},
				commandAction("Off", "Turn failover off?", t, pid, "failover", "off"),
			}
		}),
		cmdItem("Move", "migrate to another machine, or fail back", pid, []string{"migrate", "status"}, func(t string) []action {
			return []action{
				{label: "Move to", run: func(*tableRow) tea.Cmd {
					return commandForm("Move to another machine", pid, []formField{{Label: "Machine"}},
						func(v []string) ([]string, error) {
							return []string{"migrate", "--to", v[0]}, need(v[0], "the machine")
						})
				}},
				commandAction("Abort", "Abort the move? The project stays where it is.", t, pid, "migrate", "abort"),
				{label: "Fail back", run: func(*tableRow) tea.Cmd {
					return commandForm("Fail back", pid, []formField{{Label: "Storage profile for the hand-over backup (optional)"}},
						func(v []string) ([]string, error) {
							return flagsFrom([]string{"migrate", "failback"}, "--storage", v[0]), nil
						})
				}},
			}
		}),
		cmdItem("Convert", "move between an LXC and a VM", pid, []string{"convert", "status"}, func(t string) []action {
			return []action{
				{label: "To a VM", run: func(*tableRow) tea.Cmd {
					return commandForm("Convert to a VM", pid, []formField{{Label: "VM image (optional)"}},
						func(v []string) ([]string, error) {
							return flagsFrom([]string{"convert", "--to", "vm", "--yes"}, "--vm-image", v[0]), nil
						})
				}},
				commandAction("To an LXC", "Convert this project to an LXC?", t, pid, "convert", "--to", "lxc", "--yes"),
				commandAction("Roll back", "Roll the conversion back to the old guest?", t, pid, "convert", "rollback"),
				commandAction("Clean up", "", t, pid, "convert", "cleanup"),
			}
		}),
		cmdItem("Guest access", "root login on its LXC or VM", pid, []string{"lxc"}, func(t string) []action {
			return []action{
				{label: "Reveal password", run: func(*tableRow) tea.Cmd {
					return push(newCommandScreen("Root password", pid, []string{"lxc", "password"}, nil))
				}},
				commandAction("Rotate", "Set a new root password?", t, pid, "lxc", "rotate"),
				commandAction("Reset", "Reset the root password inside the guest?", t, pid, "lxc", "reset"),
			}
		}),
		cmdItem("Network", "DHCP or a static address (Proxmox)", pid, []string{"network"}, func(t string) []action {
			return []action{{label: "Change", run: func(*tableRow) tea.Cmd {
				return commandForm("Network", pid, []formField{
					{Label: "Mode (dhcp | static)", Value: "dhcp"}, {Label: "IP (static)"}, {Label: "CIDR (static, e.g. 24)"},
					{Label: "Gateway (static)"}, {Label: "Bridge (optional)"}, {Label: "DNS (optional)"},
				}, func(v []string) ([]string, error) {
					return flagsFrom([]string{"network", "set"}, "--net-mode", v[0], "--net-ip", v[1], "--net-cidr", v[2],
						"--net-gateway", v[3], "--net-bridge", v[4], "--net-dns-primary", v[5]), need(v[0], "the mode")
				})
			}}}
		}),
	)
	return items
}

// ── Database ────────────────────────────────────────────────────────────────

func databaseMore(app *App, sv api.ManagedService) action {
	return action{label: "More", run: func(*tableRow) tea.Cmd {
		id := sv.ID
		db := func(rest ...string) []string { return append([]string{"databases", rest[0], id}, rest[1:]...) }
		return push(newMenu(app, sv.Name+" operations", []menuItem{
			{label: "Query", about: "SQL, redis commands or a mongo shell line", open: func() tea.Cmd {
				return push(newForm("Query "+sv.Name, []formField{
					{Label: "Query"}, {Label: "Database (optional)"}, {Label: "Read-only (yes | no)", Value: "yes"},
				}, func(v []string) tea.Cmd {
					if v[0] == "" {
						return status("write a query first")
					}
					args := flagsFrom(db("query", v[0]), "--db", v[1])
					if v[2] != "no" {
						args = append(args, "--read-only")
					}
					return tea.Sequence(pop, push(newCommandScreen("Result", "", args, nil)))
				}))
			}},
			cmdItem("Tables", "the schema browser (SQL engines)", "", db("tables"), nil),
			cmdItem("Convert", "move between an LXC and a VM", "", []string{"convert", "status", "--database", id}, func(t string) []action {
				return []action{
					commandAction("To a VM", "Convert this database to a VM?", t, "", "convert", "--to", "vm", "--database", id, "--yes"),
					commandAction("To an LXC", "Convert this database to an LXC?", t, "", "convert", "--to", "lxc", "--database", id, "--yes"),
					commandAction("Roll back", "Roll the conversion back?", t, "", "convert", "rollback", "--database", id),
					commandAction("Clean up", "", t, "", "convert", "cleanup", "--database", id),
				}
			}),
			{label: "Recreate", about: "a fresh, empty server (backups restore into it)", open: func() tea.Cmd {
				return commandForm("Recreate "+sv.Name, "", []formField{{Label: "Size in GB (optional)"}},
					func(v []string) ([]string, error) { return flagsFrom(db("recreate", "--yes"), "--size", v[0]), nil })
			}},
			{label: "Engine", about: "Docker, Podman or rootless Podman", open: func() tea.Cmd {
				return commandForm("Container engine", "", []formField{{Label: "docker | podman | podman_rootless | default", Value: "default"}},
					func(v []string) ([]string, error) { return db("engine", v[0]), need(v[0], "the engine") })
			}},
			{label: "Network", about: "DHCP or a static address (Proxmox)", open: func() tea.Cmd {
				return commandForm("Network", "", []formField{
					{Label: "Mode (dhcp | static)", Value: "dhcp"}, {Label: "IP (static)"}, {Label: "CIDR (static)"}, {Label: "Gateway (static)"},
				}, func(v []string) ([]string, error) {
					return flagsFrom(db("network"), "--net-mode", v[0], "--net-ip", v[1], "--net-cidr", v[2], "--net-gateway", v[3]),
						need(v[0], "the mode")
				})
			}},
		}))
	}}
}

// ── Keychain, account, organization ─────────────────────────────────────────

func keychainMore(kind string) tea.Cmd {
	k := func(rest ...string) []string { return append([]string{"keychain", kind}, rest...) }
	switch kind {
	case "git":
		return push(newCommandScreen("Git connections", "", k("list"), []action{
			{label: "Add Gitea/GitLab", run: func(*tableRow) tea.Cmd {
				return commandForm("Git connection", "", []formField{
					{Label: "Provider (gitea | gitlab)", Value: "gitea"}, {Label: "Name"}, {Label: "URL (https://…)"},
					{Label: "Access token", Password: true},
				}, func(v []string) ([]string, error) {
					return flagsFrom(k("add", v[0]), "--name", v[1], "--url", v[2], "--token", v[3]), need(v[1]+v[2], "the name and URL")
				})
			}},
			{label: "Add SSH server", run: func(*tableRow) tea.Cmd {
				return commandForm("Any Git server over SSH", "", []formField{{Label: "Name"}},
					func(v []string) ([]string, error) { return k("add", "generic", "--name", v[0]), need(v[0], "the name") })
			}},
			{label: "Test", run: func(*tableRow) tea.Cmd {
				return commandForm("Test a connection", "", []formField{{Label: "Connection id"}},
					func(v []string) ([]string, error) { return k("test", v[0]), need(v[0], "the id") })
			}},
			{label: "Remove", danger: true, run: func(*tableRow) tea.Cmd {
				return commandForm("Remove a connection", "", []formField{{Label: "Connection id"}},
					func(v []string) ([]string, error) { return k("rm", v[0], "--yes"), need(v[0], "the id") })
			}},
		}))
	case "tailscale":
		return push(newCommandScreen("Tailscale", "", k("list"), []action{
			{label: "Add OAuth client", run: func(*tableRow) tea.Cmd {
				return commandForm("Tailscale OAuth client", "", []formField{
					{Label: "Name"}, {Label: "Client id"}, {Label: "Client secret", Password: true}, {Label: "Tags (tag:a,tag:b)"},
				}, func(v []string) ([]string, error) {
					return flagsFrom(k("add"), "--name", v[0], "--client-id", v[1], "--secret", v[2], "--tags", v[3]),
						need(v[0]+v[1]+v[2], "the name, client id and secret")
				})
			}},
			{label: "Add federated", run: func(*tableRow) tea.Cmd {
				return commandForm("Federated identity (Ownship as OIDC issuer)", "", []formField{
					{Label: "Name"}, {Label: "Client id"}, {Label: "Tags (tag:a,tag:b)"},
				}, func(v []string) ([]string, error) {
					return append(flagsFrom(k("add"), "--name", v[0], "--client-id", v[1], "--tags", v[2]), "--federated"),
						need(v[0]+v[1], "the name and client id")
				})
			}},
			{label: "Federation details", run: func(*tableRow) tea.Cmd {
				return push(newCommandScreen("Tailscale federation", "", k("federation"), nil))
			}},
			{label: "Remove", danger: true, run: func(*tableRow) tea.Cmd {
				return commandForm("Remove a profile", "", []formField{{Label: "Profile id"}},
					func(v []string) ([]string, error) { return k("rm", v[0], "--yes"), need(v[0], "the id") })
			}},
		}))
	}
	return push(newCommandScreen("Red Hat subscription", "", k("show"), []action{
		{label: "Set", run: func(*tableRow) tea.Cmd {
			return commandForm("Red Hat subscription", "", []formField{
				{Label: "Organization id"}, {Label: "Activation key", Password: true},
			}, func(v []string) ([]string, error) {
				return flagsFrom(k("set"), "--org-id", v[0], "--key", v[1]), need(v[0], "the organization id")
			})
		}},
		commandAction("Remove", "Remove the subscription? New RHEL VMs won't register.", "Red Hat subscription", "", k("rm")...),
	}))
}

func accountItems() []menuItem {
	return []menuItem{
		{label: "Display name", about: "how teammates see you", open: func() tea.Cmd {
			return commandForm("Display name", "", []formField{{Label: "Name"}},
				func(v []string) ([]string, error) { return []string{"account", "name", v[0]}, need(v[0], "the name") })
		}},
		cmdItem("Passkeys", "list and remove; add one from the dashboard", "", []string{"account", "passkeys"}, func(t string) []action {
			return []action{{label: "Remove", danger: true, run: func(*tableRow) tea.Cmd {
				return commandForm("Remove a passkey", "", []formField{{Label: "Passkey id"}},
					func(v []string) ([]string, error) {
						return []string{"account", "passkeys", "rm", v[0]}, need(v[0], "the id")
					})
			}}}
		}),
		cmdItem("Who's online", "teammates online, away or offline", "", []string{"presence"}, nil),
		cmdItem("Referrals", "your link, and a month of Skipper for each paying org", "", []string{"account", "referral"}, nil),
		cmdItem("Emails", "product tips and onboarding emails", "", []string{"account", "emails"}, func(t string) []action {
			return []action{
				commandAction("Turn on", "", t, "", "account", "emails", "on"),
				commandAction("Turn off", "", t, "", "account", "emails", "off"),
			}
		}),
		cmdItem("Getting started", "the first-steps checklist", "", []string{"account", "getting-started"}, func(t string) []action {
			return []action{commandAction("Dismiss", "", t, "", "account", "getting-started", "dismiss")}
		}),
		{label: "Rename organization", about: "the active organization's name", open: func() tea.Cmd {
			return commandForm("Rename organization", "", []formField{{Label: "Name"}},
				func(v []string) ([]string, error) {
					return []string{"team", "rename", "--name", v[0]}, need(v[0], "the name")
				})
		}},
		{label: "Leave organization", about: "leave the active organization", open: func() tea.Cmd {
			return push(newDocScreen("Leave organization", func() (string, error) {
				return "Leaving removes your access to its machines, projects and databases.\nAn owner can invite you back.", nil
			}, []action{commandAction("Leave", "Leave this organization?", "", "", "team", "leave")}))
		}},
	}
}

func newSearch(app *App) Screen {
	var query string
	return newDocScreen("Search", func() (string, error) {
		if query == "" {
			return "Search projects, deployments, machines, databases and more.\n" +
				"Try a name, `deploy: api`, `#42` or a commit sha prefix.", nil
		}
		return runCommand("", "search", query)
	}, []action{{label: "Search", run: func(*tableRow) tea.Cmd {
		return push(newForm("Search", []formField{{Label: "Query", Value: query}}, func(v []string) tea.Cmd {
			query = v[0]
			return pop
		}))
	}}})
}

func newSupport(app *App) Screen {
	const title = "Support"
	return newCommandScreen(title, "", []string{"support", "list"}, []action{
		{label: "Open ticket", run: func(*tableRow) tea.Cmd {
			return commandForm("New ticket", "", []formField{
				{Label: "Category (technical | billing | account | security | sales | suggestion | other)", Value: "technical"},
				{Label: "Subject"}, {Label: "Message"},
			}, func(v []string) ([]string, error) {
				return flagsFrom([]string{"support", "open"}, "--category", v[0], "--subject", v[1], "--body", v[2]),
					need(v[1]+v[2], "the subject and message")
			})
		}},
		{label: "Read", run: func(*tableRow) tea.Cmd {
			return push(newForm("Read a ticket", []formField{{Label: "Ticket id"}}, func(v []string) tea.Cmd {
				return tea.Sequence(pop, push(supportThread(v[0])))
			}))
		}},
	})
}

func supportThread(id string) Screen {
	title := "Ticket"
	return newCommandScreen(title, "", []string{"support", "show", id}, []action{
		{label: "Reply", run: func(*tableRow) tea.Cmd {
			return commandForm("Reply", "", []formField{{Label: "Message"}},
				func(v []string) ([]string, error) {
					return []string{"support", "reply", id, v[0]}, need(v[0], "the message")
				})
		}},
		commandAction("Close", "Close this ticket? You can't reopen it.", title, "", "support", "close", id),
	})
}

func newBuddy(app *App) Screen {
	const title = "Backup buddy"
	return newCommandScreen(title, "", []string{"buddy"}, []action{
		{label: "Use my machine", run: func(*tableRow) tea.Cmd {
			return commandForm("Backup buddy on one of your machines", "", []formField{{Label: "Machine"}},
				func(v []string) ([]string, error) {
					return []string{"buddy", "add", "--machine", v[0]}, need(v[0], "the machine")
				})
		}},
		{label: "Offer a machine", run: func(*tableRow) tea.Cmd {
			return commandForm("Offer space to another org", "", []formField{{Label: "Machine"}},
				func(v []string) ([]string, error) {
					return []string{"buddy", "offer", "--machine", v[0]}, need(v[0], "the machine")
				})
		}},
		{label: "Redeem a code", run: func(*tableRow) tea.Cmd {
			return commandForm("Redeem an offer code", "", []formField{{Label: "Code"}},
				func(v []string) ([]string, error) { return []string{"buddy", "redeem", v[0]}, need(v[0], "the code") })
		}},
		{label: "Revoke offer", danger: true, run: func(*tableRow) tea.Cmd {
			return commandForm("Revoke an offer", "", []formField{{Label: "Offer id"}},
				func(v []string) ([]string, error) {
					return []string{"buddy", "revoke", v[0]}, need(v[0], "the offer id")
				})
		}},
	})
}

// communityTemplates is the templates other orgs publish, installable like official ones.
func communityTemplates() tea.Cmd {
	return push(newCommandScreen("Community templates", "", []string{"templates", "community"}, []action{
		{label: "Install", run: func(*tableRow) tea.Cmd {
			return commandForm("Install a community template", "", []formField{
				{Label: "Template id"}, {Label: "Project name (optional)"}, {Label: "Machine (optional)"},
			}, func(v []string) ([]string, error) {
				return flagsFrom([]string{"templates", "community", "install", v[0]}, "--name", v[1], "--machine", v[2]),
					need(v[0], "the template id")
			})
		}},
		{label: "Mine", run: func(*tableRow) tea.Cmd {
			return push(newCommandScreen("My templates", "", []string{"templates", "community", "mine"}, nil))
		}},
	}))
}
