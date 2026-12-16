package tui

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ownship/cli/internal/api"
	"github.com/ownship/cli/internal/jsonview"
)

// withAdminSection adds the platform admin panel above Status, for staff only.
func withAdminSection(sections []navSection) []navSection {
	out := make([]navSection, 0, len(sections)+1)
	for _, s := range sections {
		if s.label == "Status" {
			out = append(out, navSection{group: "Platform", label: "Admin", icon: "⚑",
				make: func(a *App) Screen { return newAdminMenu(a) }})
		}
		out = append(out, s)
	}
	return out
}

// adminArea is one page of the web's /admin panel.
type adminArea struct {
	label  string
	path   string
	cols   []string // JSON keys; nil takes the first fields of a row
	paged  bool
	detail bool // GET path/:id exists
	query  string
	// rowActions act on the open record (its id and the row as listed).
	rowActions func(a *App, sc *api.Client, id string, row *jsonview.Doc) []action
	// listActions sit on the list itself (send, add).
	listActions func(a *App, sc *api.Client) []action
	open        func(a *App, sc *api.Client, id string) tea.Cmd
}

func adminAreas() []adminArea {
	return []adminArea{
		{label: "Overview", path: "/admin/overview"},
		{label: "Users", path: "/admin/users", paged: true, detail: true,
			cols: []string{"name", "email", "platformRole", "suspendedAt", "twoFactorEnabled", "createdAt"}, rowActions: adminUserActions},
		{label: "Organizations", path: "/admin/orgs", paged: true, detail: true,
			cols: []string{"name", "slug", "plan", "members", "projects", "machines", "createdAt"}, rowActions: adminOrgActions},
		{label: "Machines", path: "/admin/machines", paged: true,
			cols: []string{"name", "status", "orgName", "agentVersion", "agentOutdated", "lastSeenAt"}, open: openAdminMachine},
		{label: "Projects", path: "/admin/projects", paged: true, detail: true,
			cols: []string{"name", "status", "orgName", "machineName", "repoFullName", "image"}},
		{label: "Deployments", path: "/admin/deployments", paged: true,
			cols: []string{"number", "status", "trigger", "projectName", "orgName", "createdAt"}},
		{label: "Errors", path: "/admin/errors", paged: true, detail: true,
			cols: []string{"status", "service", "kind", "message", "count", "lastSeenAt"}, rowActions: adminErrorActions},
		{label: "Support", path: "/admin/support/tickets", detail: true,
			cols: []string{"number", "status", "category", "subject", "requesterEmail", "lastMessageAt"}, rowActions: adminTicketActions},
		{label: "Leads", path: "/admin/leads", paged: true, rowActions: adminLeadActions},
		{label: "Newsletter", path: "/admin/newsletter/broadcasts", listActions: adminNewsletterActions},
		{label: "Emails", path: "/admin/emails", paged: true, listActions: adminEmailActions},
		{label: "Analytics", path: "/admin/analytics"},
		{label: "VM images", path: "/admin/vm-images", rowActions: adminVMImageActions, listActions: adminVMImageAdd},
		{label: "Community templates", path: "/admin/community-templates", rowActions: adminCommunityActions},
		{label: "Template installs", path: "/admin/templates/installs"},
		{label: "Audit", path: "/admin/audit", query: "limit=200",
			cols: []string{"createdAt", "actorName", "action", "targetType", "targetId", "ip"}},
	}
}

// Overview, analytics and install stats are one document, not a list.
var adminDocAreas = map[string]bool{"Overview": true, "Analytics": true, "Template installs": true}

func newAdminMenu(app *App) Screen {
	areas := adminAreas()
	return newBrowse(app, browseConfig{
		title: "Admin",
		cols:  []string{"AREA"},
		load: func() tea.Cmd {
			rows := make([]tableRow, len(areas))
			for i, ar := range areas {
				rows[i] = tableRow{id: fmt.Sprint(i), cells: []string{ar.label}}
			}
			return func() tea.Msg { return data("Admin", rows) }
		},
		extra: func(int) string {
			return stFaint.Render("Signed in as platform " + app.role + ": support reads, admin changes.")
		},
		onEnter: func(sel *tableRow) tea.Cmd {
			sc := app.sessionClient()
			if sc == nil {
				return status("the admin panel needs the browser login — run `ownship login`")
			}
			i, _ := atoi(sel.id)
			ar := areas[i]
			if adminDocAreas[ar.label] {
				return push(newJSONScreen(sc, ar.label, ar.path, nil))
			}
			return push(newAdminList(app, sc, ar))
		},
	})
}

func newAdminList(app *App, sc *api.Client, ar adminArea) Screen {
	var search string
	rowsByID := map[string]*jsonview.Doc{}
	title := ar.label
	load := func() tea.Cmd {
		q := url.Values{}
		if ar.paged {
			q.Set("page", "1")
			q.Set("pageSize", "100")
		}
		if search != "" {
			q.Set("q", search)
		}
		path := ar.path
		if enc := q.Encode(); enc != "" || ar.query != "" {
			path += "?" + strings.Trim(enc+"&"+ar.query, "&")
		}
		return func() tea.Msg {
			var raw json.RawMessage
			if err := sc.Get(path, &raw); err != nil {
				return fail(err)
			}
			v, err := jsonview.Decode(raw)
			if err != nil {
				return fail(err)
			}
			items, _ := v.([]any)
			if d, ok := v.(*jsonview.Doc); ok {
				items, _ = d.Get("items").([]any)
			}
			cols := ar.cols
			if cols == nil {
				cols = jsonview.Columns(items)
			}
			cells := jsonview.Rows(items, cols)
			rows := make([]tableRow, 0, len(items))
			for i, it := range items {
				d, _ := it.(*jsonview.Doc)
				id := d.Str("id")
				if id == "" {
					id = fmt.Sprint(i)
				}
				rowsByID[id] = d
				for j := range cells[i] {
					cells[i][j] = jsonview.Clean(cells[i][j])
				}
				rows = append(rows, tableRow{id: id, cells: cells[i]})
			}
			return data(title, rows)
		}
	}
	cols := make([]string, len(ar.cols))
	for i, c := range ar.cols {
		cols[i] = strings.ToUpper(c)
	}
	if ar.cols == nil {
		cols = []string{"RECORD"}
	}
	actions := []action{{label: "Search", run: func(*tableRow) tea.Cmd {
		return push(newForm("Search "+title, []formField{{Label: "Contains (blank shows all)", Value: search}},
			func(v []string) tea.Cmd {
				search = v[0]
				return tea.Sequence(pop, func() tea.Msg { return data("reload:"+title, nil) })
			}))
	}}}
	if ar.listActions != nil {
		actions = append(actions, ar.listActions(app, sc)...)
	}
	return newBrowse(app, browseConfig{
		title:   title,
		cols:    cols,
		empty:   "Nothing here.",
		load:    load,
		actions: actions,
		onEnter: func(sel *tableRow) tea.Cmd {
			id, row := sel.id, rowsByID[sel.id]
			if ar.open != nil {
				return ar.open(app, sc, id)
			}
			var acts []action
			if ar.rowActions != nil {
				acts = ar.rowActions(app, sc, id, row)
			}
			name := title + " · " + truncate(firstNonEmpty(row.Str("name"), row.Str("subject"), row.Str("email"), id), 32)
			if ar.detail {
				return push(newJSONScreen(sc, name, ar.path+"/"+url.PathEscape(id), acts))
			}
			return push(newDocScreen(name, func() (string, error) {
				return strings.TrimRight(jsonview.Render(row, ""), "\n"), nil
			}, acts))
		},
	})
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" && v != "—" {
			return v
		}
	}
	return ""
}

// adminDone sends a change and, once it succeeds, pops `pops` screens back toward the list,
// which reloads; a failure stays put with the error shown.
func adminDone(sc *api.Client, pops int, method, path string, body any) tea.Cmd {
	return func() tea.Msg {
		var err error
		switch method {
		case "POST":
			err = sc.Post(path, body, nil)
		case "PATCH":
			err = sc.Patch(path, body)
		case "PUT":
			err = sc.Put(path, body, nil)
		case "DELETE":
			err = sc.Delete(path)
		}
		if err != nil {
			return fail(err)
		}
		return popNMsg(pops)
	}
}

func adminUserActions(_ *App, sc *api.Client, id string, _ *jsonview.Doc) []action {
	base := "/admin/users/" + url.PathEscape(id)
	return []action{
		{label: "Platform role", run: func(*tableRow) tea.Cmd {
			return push(newForm("Platform role", []formField{{Label: "Role (user | support | admin)", Value: "user"}},
				func(v []string) tea.Cmd {
					return adminDone(sc, 2, "POST", base+"/role", map[string]any{"role": v[0]})
				}))
		}},
		{label: "Suspend", danger: true, confirm: "Suspend this account? It is signed out everywhere.",
			run: func(*tableRow) tea.Cmd {
				return adminDone(sc, 1, "POST", base+"/suspend", map[string]any{"suspended": true})
			}},
		{label: "Unsuspend", run: func(*tableRow) tea.Cmd {
			return adminDone(sc, 1, "POST", base+"/suspend", map[string]any{"suspended": false})
		}},
	}
}

func adminOrgActions(_ *App, sc *api.Client, id string, _ *jsonview.Doc) []action {
	path := "/admin/orgs/" + url.PathEscape(id) + "/plan"
	return []action{
		{label: "Assign plan", run: func(*tableRow) tea.Cmd {
			return push(newForm("Assign a plan", []formField{
				{Label: "Plan (free | pro | team | fleet)", Value: "pro"},
				{Label: "Seats (team only)"},
				{Label: "Until (YYYY-MM-DD, blank = permanent)"},
			}, func(v []string) tea.Cmd {
				body := map[string]any{"plan": v[0], "expiresAt": nil}
				if n, ok := atoi(v[1]); ok {
					body["seats"] = n
				}
				if v[2] != "" {
					t, err := time.Parse("2006-01-02", v[2])
					if err != nil {
						return func() tea.Msg { return fail(fmt.Errorf("until wants YYYY-MM-DD")) }
					}
					body["expiresAt"] = t.Add(24*time.Hour - time.Second).UTC().Format(time.RFC3339)
				}
				return adminDone(sc, 2, "POST", path, body)
			}))
		}},
		{label: "Clear plan", danger: true, confirm: "Remove the assigned plan? The org goes back to its subscription.",
			run: func(*tableRow) tea.Cmd { return adminDone(sc, 1, "DELETE", path, nil) }},
	}
}

func adminErrorActions(_ *App, sc *api.Client, id string, _ *jsonview.Doc) []action {
	set := func(label, st string) action {
		return action{label: label, run: func(*tableRow) tea.Cmd {
			return adminDone(sc, 1, "POST", "/admin/errors/"+url.PathEscape(id)+"/status", map[string]any{"status": st})
		}}
	}
	return []action{
		set("Acknowledge", "acknowledged"), set("Resolve", "resolved"), set("Mark new", "new"),
		{label: "Delete", danger: true, confirm: "Delete this error group?", run: func(*tableRow) tea.Cmd {
			return adminDone(sc, 1, "POST", "/admin/errors/bulk", map[string]any{"action": "delete", "ids": []string{id}})
		}},
	}
}

func adminTicketActions(_ *App, sc *api.Client, id string, _ *jsonview.Doc) []action {
	base := "/admin/support/tickets/" + url.PathEscape(id)
	return []action{
		{label: "Reply", run: func(*tableRow) tea.Cmd {
			return push(newForm("Reply", []formField{{Label: "Message"}}, func(v []string) tea.Cmd {
				if v[0] == "" {
					return status("write a message first")
				}
				return adminDone(sc, 2, "POST", base+"/messages", map[string]any{"body": v[0]})
			}))
		}},
		{label: "Close", run: func(*tableRow) tea.Cmd { return adminDone(sc, 1, "POST", base+"/close", nil) }},
		{label: "Reopen", run: func(*tableRow) tea.Cmd { return adminDone(sc, 1, "POST", base+"/reopen", nil) }},
	}
}

func adminLeadActions(_ *App, sc *api.Client, id string, row *jsonview.Doc) []action {
	path := "/admin/leads/" + url.PathEscape(id)
	return []action{
		{label: "Stage", run: func(*tableRow) tea.Cmd {
			return push(newForm("Lead stage", []formField{
				{Label: "Stage (new | contacted | qualified | won | lost)", Value: row.Str("stage")},
			}, func(v []string) tea.Cmd {
				return adminDone(sc, 2, "PATCH", path, map[string]any{"stage": v[0]})
			}))
		}},
		{label: "Notes", run: func(*tableRow) tea.Cmd {
			notes := row.Str("notes")
			if notes == "—" {
				notes = ""
			}
			return push(newForm("Lead notes", []formField{{Label: "Notes (blank clears)", Value: notes}},
				func(v []string) tea.Cmd {
					var n any = v[0]
					if v[0] == "" {
						n = nil
					}
					return adminDone(sc, 2, "PATCH", path, map[string]any{"notes": n})
				}))
		}},
	}
}

func adminNewsletterActions(_ *App, sc *api.Client) []action {
	return []action{{label: "Send", run: func(*tableRow) tea.Cmd {
		return push(newForm("Newsletter broadcast", []formField{
			{Label: "Subject"}, {Label: "Body"}, {Label: "Test only, to yourself (yes | no)", Value: "yes"},
		}, func(v []string) tea.Cmd {
			return adminDone(sc, 1, "POST", "/admin/newsletter/broadcasts",
				map[string]any{"subject": v[0], "body": v[1], "test": v[2] != "no"})
		}))
	}}}
}

func adminEmailActions(_ *App, sc *api.Client) []action {
	return []action{{label: "Send", run: func(*tableRow) tea.Cmd {
		return push(newForm("Staff email", []formField{
			{Label: "From (support | management)", Value: "support"}, {Label: "To"}, {Label: "Subject"},
			{Label: "Body"}, {Label: "Signature (optional)"},
		}, func(v []string) tea.Cmd {
			body := map[string]any{"sender": v[0], "to": v[1], "subject": v[2], "body": v[3]}
			if v[4] != "" {
				body["signature"] = v[4]
			}
			return adminDone(sc, 1, "POST", "/admin/emails", body)
		}))
	}}}
}

func vmImageForm(title string, row *jsonview.Doc, withID bool, submit func(id string, body map[string]any) tea.Cmd) tea.Cmd {
	val := func(k string) string {
		if s := row.Str(k); s != "—" {
			return s
		}
		return ""
	}
	fields := []formField{
		{Label: "Label", Value: val("label")}, {Label: "Family", Value: val("family")},
		{Label: "Image URL", Value: val("imageUrl")}, {Label: "Checksum URL", Value: val("checksumUrl")},
		{Label: "Signature URL (optional)", Value: val("signatureUrl")},
		{Label: "Enabled (yes | no)", Value: map[bool]string{true: "no", false: "yes"}[val("enabled") == "no"]},
	}
	if withID {
		fields = append([]formField{{Label: "Id (e.g. debian-12)"}}, fields...)
	}
	return push(newForm(title, fields, func(v []string) tea.Cmd {
		id := ""
		if withID {
			id, v = v[0], v[1:]
		}
		body := map[string]any{"label": v[0], "family": v[1], "imageUrl": v[2], "checksumUrl": v[3],
			"signatureUrl": nil, "enabled": v[5] != "no"}
		if v[4] != "" {
			body["signatureUrl"] = v[4]
		}
		return submit(id, body)
	}))
}

func adminVMImageAdd(_ *App, sc *api.Client) []action {
	return []action{{label: "Add", run: func(*tableRow) tea.Cmd {
		return vmImageForm("Add a catalogue image", nil, true, func(id string, body map[string]any) tea.Cmd {
			body["id"] = id
			return adminDone(sc, 1, "POST", "/admin/vm-images", body)
		})
	}}}
}

func adminVMImageActions(_ *App, sc *api.Client, id string, row *jsonview.Doc) []action {
	path := "/admin/vm-images/" + url.PathEscape(id)
	return []action{
		{label: "Check", run: func(*tableRow) tea.Cmd {
			return push(newDocScreen("Check "+id, func() (string, error) {
				var raw json.RawMessage
				if err := sc.Post(path+"/check", nil, &raw); err != nil {
					return "", err
				}
				v, err := jsonview.Decode(raw)
				if err != nil {
					return "", err
				}
				return jsonview.Render(v, ""), nil
			}, nil))
		}},
		{label: "Edit", run: func(*tableRow) tea.Cmd {
			return vmImageForm("Edit "+id, row, false, func(_ string, body map[string]any) tea.Cmd {
				return adminDone(sc, 2, "PUT", path, body)
			})
		}},
		{label: "Remove", danger: true, confirm: "Remove this image from the catalogue?",
			run: func(*tableRow) tea.Cmd { return adminDone(sc, 1, "DELETE", path, nil) }},
	}
}

func adminCommunityActions(_ *App, sc *api.Client, id string, _ *jsonview.Doc) []action {
	base := "/admin/community-templates/" + url.PathEscape(id)
	flag := func(label, route, field string, on bool) action {
		return action{label: label, run: func(*tableRow) tea.Cmd {
			return adminDone(sc, 1, "PATCH", base+"/"+route, map[string]any{field: on})
		}}
	}
	return []action{
		flag("Verify", "verify", "verified", true), flag("Unverify", "verify", "verified", false),
		flag("Remove", "remove", "removed", true), flag("Restore", "remove", "removed", false),
		{label: "Drop icon", danger: true, confirm: "Remove this template's icon?", run: func(*tableRow) tea.Cmd {
			return adminDone(sc, 1, "DELETE", base+"/media/icon", nil)
		}},
		{label: "Drop banner", danger: true, confirm: "Remove this template's banner?", run: func(*tableRow) tea.Cmd {
			return adminDone(sc, 1, "DELETE", base+"/media/banner", nil)
		}},
	}
}

// openAdminMachine opens the org machine screen with every call moved under
// /admin/machines/:id, the mount the api gives staff.
func openAdminMachine(app *App, sc *api.Client, id string) tea.Cmd {
	return func() tea.Msg {
		base := "/admin/machines/" + url.PathEscape(id)
		var view struct {
			Machine api.Machine `json:"machine"`
		}
		if err := sc.Get(base+"/view", &view); err != nil {
			return fail(err)
		}
		staff := *app
		staff.staffScope = true
		staff.client = sc.WithRewrite(func(p string) string {
			if p == "/tailscale/profiles" {
				return base + "/tailscale-profiles"
			}
			if strings.HasPrefix(p, "/machines/"+view.Machine.ID) {
				return "/admin" + p
			}
			return p
		})
		return pushMsg{screen: newMachineDetail(&staff, view.Machine)}
	}
}
