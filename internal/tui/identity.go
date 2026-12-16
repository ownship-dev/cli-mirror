package tui

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ownship/cli/internal/api"
)

const authBase = "/api/auth"

// newAccountSection covers tokens, team, sessions and 2FA, using the browser session.
func newAccountSection(app *App) Screen {
	sc := app.sessionClient()
	return newBrowse(app, browseConfig{
		title: "Account", cols: []string{"AREA", ""},
		empty: "Run `ownship login` (browser flow) to manage identity from here.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				if sc == nil {
					return data("Account", []tableRow{})
				}
				return data("Account", []tableRow{
					{id: "tokens", cells: []string{"API tokens", "create / revoke programmatic access"}},
					{id: "team", cells: []string{"Team & organizations", "members, invites, orgs"}},
					{id: "roles", cells: []string{"Roles & permissions", "custom roles and what they allow"}},
					{id: "sessions", cells: []string{"Active sessions", "devices signed in"}},
					{id: "security", cells: []string{"Password & 2FA", "change password, two-factor"}},
					{id: "more", cells: []string{"Profile & more", "name, passkeys, referrals, emails, presence"}},
				})
			}
		},
		onEnter: func(sel *tableRow) tea.Cmd {
			if sc == nil {
				return status("no interactive session — run `ownship login`")
			}
			switch sel.id {
			case "tokens":
				return push(newTokensScreen(app, sc))
			case "team":
				return push(newTeamScreen(app, sc))
			case "roles":
				return push(newRolesScreen(app, sc))
			case "sessions":
				return push(newSessionsScreen(app, sc))
			case "more":
				return push(newMenu(app, "Profile & more", accountItems()))
			default:
				return push(newSecurityScreen(app, sc))
			}
		},
	})
}

func newTokensScreen(app *App, sc *api.Client) Screen {
	return newBrowse(app, browseConfig{
		title: "API tokens", cols: []string{"NAME", "PERMISSIONS", "LAST USED"},
		empty: "No API tokens — choose New token.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var tokens []struct {
					ID          string   `json:"id"`
					Name        string   `json:"name"`
					Permissions []string `json:"permissions"`
					LastUsedAt  string   `json:"lastUsedAt"`
				}
				if err := sc.Get("/tokens", &tokens); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(tokens))
				for _, t := range tokens {
					rows = append(rows, tableRow{id: t.ID, cells: []string{t.Name, strconv.Itoa(len(t.Permissions)), orDash(t.LastUsedAt)}})
				}
				return data("API tokens", rows)
			}
		},
		actions: []action{
			{label: "New token", run: func(*tableRow) tea.Cmd {
				return push(newForm("New API token", []formField{
					{Label: "Name", Placeholder: "ci"},
					{Label: "Preset (full | read | deploy | env) or permissions a,b", Value: "full"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						var created struct {
							Token string `json:"token"`
						}
						if err := sc.Post("/tokens", tokenRequest(v[0], v[1]), &created); err != nil {
							return fail(err)
						}
						return pushMsg{screen: newInfoScreen("Token created",
							"Copy it now — shown only once:", created.Token)}
					}
				}))
			}},
			{label: "Revoke", danger: true, needsRow: true, confirm: "Revoke this token?",
				run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return mutate(func() error { return sc.Delete("/tokens/" + id) },
						data("reload:API tokens", nil))
				}},
		},
	})
}

func memberRows(members []api.TeamMember) []tableRow {
	rows := make([]tableRow, 0, len(members))
	for _, m := range members {
		rows = append(rows, tableRow{id: m.ID, cells: []string{orDash(m.Email), orDash(api.RoleNames(m.Roles))}})
	}
	return rows
}

func roleRows(roles []api.OrgRole) []tableRow {
	rows := make([]tableRow, 0, len(roles))
	for _, r := range roles {
		perms := strconv.Itoa(len(r.Permissions))
		if r.AllPermissions {
			perms = "all"
		}
		rows = append(rows, tableRow{id: r.ID, cells: []string{r.Name, perms, strconv.Itoa(r.MemberCount)}})
	}
	return rows
}

// tokenRequest reads the form field as a preset name, or as a comma-separated permission list.
func tokenRequest(name, kind string) map[string]any {
	switch strings.TrimSpace(kind) {
	case "full", "read", "deploy", "env":
		return map[string]any{"name": name, "preset": strings.TrimSpace(kind)}
	}
	return map[string]any{"name": name, "permissions": api.SplitList(kind)}
}

func newTeamScreen(app *App, sc *api.Client) Screen {
	return newBrowse(app, browseConfig{
		title: "Team", cols: []string{"EMAIL", "ROLES"},
		empty: "No members.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var members []api.TeamMember
				if err := sc.Get("/team/members", &members); err != nil {
					return fail(err)
				}
				return data("Team", memberRows(members))
			}
		},
		actions: []action{
			{label: "Invite", run: func(*tableRow) tea.Cmd {
				return push(newForm("Invite a teammate", []formField{
					{Label: "Email"},
					{Label: "Roles (names, comma separated)", Value: "Member"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						ids, err := sc.ResolveRoleIDs(api.SplitList(v[1]))
						if err != nil {
							return fail(err)
						}
						if err := sc.Post("/team/invitations", map[string]any{"email": v[0], "roleIds": ids}, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Give role", needsRow: true, run: func(sel *tableRow) tea.Cmd { return roleChange(sc, sel.id, "Give a role", true) }},
			{label: "Take role", needsRow: true, run: func(sel *tableRow) tea.Cmd { return roleChange(sc, sel.id, "Take a role", false) }},
			{label: "Remove", danger: true, needsRow: true, confirm: "Remove this member?",
				run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return mutate(func() error { return sc.Delete("/team/members/" + id) }, data("reload:Team", nil))
				}},
		},
	})
}

func roleChange(sc *api.Client, memberID, title string, give bool) tea.Cmd {
	return push(newForm(title, []formField{{Label: "Role (name)"}}, func(v []string) tea.Cmd {
		return func() tea.Msg {
			ids, err := sc.ResolveRoleIDs([]string{v[0]})
			if err != nil {
				return fail(err)
			}
			path := "/team/members/" + memberID + "/roles/" + ids[0]
			if give {
				err = sc.Put(path, nil, nil)
			} else {
				err = sc.Delete(path)
			}
			if err != nil {
				return fail(err)
			}
			return popMsg{}
		}
	}))
}

func newRolesScreen(app *App, sc *api.Client) Screen {
	return newBrowse(app, browseConfig{
		title: "Roles", cols: []string{"NAME", "PERMISSIONS", "MEMBERS"},
		empty: "No roles.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				roles, err := sc.ListRoles()
				if err != nil {
					return fail(err)
				}
				return data("Roles", roleRows(roles))
			}
		},
		actions: []action{
			{label: "New role", run: func(*tableRow) tea.Cmd {
				return push(newForm("New role", []formField{
					{Label: "Name"},
					{Label: "Permissions (resource.action, comma separated)", Placeholder: "machine.read,machine.modify"},
				}, func(v []string) tea.Cmd {
					return func() tea.Msg {
						body := map[string]any{"name": v[0], "description": "", "permissions": api.SplitList(v[1])}
						if err := sc.Post("/roles", body, nil); err != nil {
							return fail(err)
						}
						return popMsg{}
					}
				}))
			}},
			{label: "Delete", danger: true, needsRow: true, confirm: "Delete this role? Everyone holding it loses its permissions.",
				run: func(sel *tableRow) tea.Cmd {
					id := sel.id
					return mutate(func() error { return sc.Delete("/roles/" + id) }, data("reload:Roles", nil))
				}},
		},
	})
}

func newSessionsScreen(app *App, sc *api.Client) Screen {
	return newBrowse(app, browseConfig{
		title: "Sessions", cols: []string{"IP", "DEVICE", "CREATED"},
		empty: "No active sessions.",
		load: func() tea.Cmd {
			return func() tea.Msg {
				var sessions []struct {
					Token     string `json:"token"`
					UserAgent string `json:"userAgent"`
					IPAddress string `json:"ipAddress"`
					CreatedAt string `json:"createdAt"`
				}
				if err := sc.Get(authBase+"/list-sessions", &sessions); err != nil {
					return fail(err)
				}
				rows := make([]tableRow, 0, len(sessions))
				for _, s := range sessions {
					rows = append(rows, tableRow{id: s.Token, cells: []string{
						orDash(s.IPAddress), truncate(orDash(s.UserAgent), 40), s.CreatedAt,
					}})
				}
				return data("Sessions", rows)
			}
		},
		actions: []action{
			{label: "Revoke", danger: true, needsRow: true, confirm: "Revoke this session?",
				run: func(sel *tableRow) tea.Cmd {
					tok := sel.id
					return mutate(func() error {
						return sc.Post(authBase+"/revoke-session", map[string]any{"token": tok}, nil)
					}, data("reload:Sessions", nil))
				}},
		},
	})
}

// Password fields are masked.
func newSecurityScreen(app *App, sc *api.Client) Screen {
	render := func(width int) string {
		return joinLines("", stMuted.Render("Change your password or manage two-factor authentication."),
			stFaint.Render("Passkey registration needs a browser (WebAuthn)."))
	}
	return newDetail("Password & 2FA", render, []action{
		{label: "Change password", run: func(*tableRow) tea.Cmd {
			return push(newForm("Change password", []formField{
				{Label: "Current password", Password: true},
				{Label: "New password", Password: true},
			}, func(v []string) tea.Cmd {
				return func() tea.Msg {
					if err := sc.Post(authBase+"/change-password", map[string]any{
						"currentPassword": v[0], "newPassword": v[1], "revokeOtherSessions": false,
					}, nil); err != nil {
						return fail(err)
					}
					return statusMsg("password changed")
				}
			}))
		}},
		{label: "Enable 2FA", run: func(*tableRow) tea.Cmd {
			return push(newForm("Enable two-factor", []formField{
				{Label: "Your password", Password: true},
			}, func(v []string) tea.Cmd {
				return func() tea.Msg {
					var resp struct {
						TotpURI     string   `json:"totpURI"`
						BackupCodes []string `json:"backupCodes"`
					}
					if err := sc.Post(authBase+"/two-factor/enable", map[string]any{"password": v[0]}, &resp); err != nil {
						return fail(err)
					}
					return pushMsg{screen: newInfoScreen("Add to your authenticator",
						"Scan/enter this, then verify with a code:", resp.TotpURI,
						"backup codes: "+strings.Join(resp.BackupCodes, " "))}
				}
			}))
		}},
		{label: "Verify 2FA", run: func(*tableRow) tea.Cmd {
			return push(newForm("Verify two-factor", []formField{
				{Label: "6-digit code"},
			}, func(v []string) tea.Cmd {
				return func() tea.Msg {
					if err := sc.Post(authBase+"/two-factor/verify-totp", map[string]any{"code": v[0]}, nil); err != nil {
						return fail(err)
					}
					return statusMsg("two-factor enabled")
				}
			}))
		}},
		{label: "Disable 2FA", danger: true, run: func(*tableRow) tea.Cmd {
			return push(newForm("Disable two-factor", []formField{
				{Label: "Your password", Password: true},
			}, func(v []string) tea.Cmd {
				return func() tea.Msg {
					if err := sc.Post(authBase+"/two-factor/disable", map[string]any{"password": v[0]}, nil); err != nil {
						return fail(err)
					}
					return statusMsg("two-factor disabled")
				}
			}))
		}},
	})
}
