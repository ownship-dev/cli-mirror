package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/ownship/cli/internal/jsonview"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/ownship/cli/internal/api"
)

const adminUsage = `
platform admin (staff only; needs the browser login)
  ownship admin overview                       platform totals and the last 24 hours
  ownship admin users [--q Q] [--role R] [--status suspended] [--page N] | show <id>
                    | role <id> user|support|admin | suspend <id> | unsuspend <id>
  ownship admin orgs [--q Q] [--plan P] [--page N] | show <id>
                   | plan <id> --plan free|pro|team|fleet [--seats N] [--until YYYY-MM-DD]   (no --until: permanent)
                   | plan <id> --clear
  ownship admin machines [--q Q] [--status S] [--page N] | show <id>
  ownship admin machine <id> <action> …         the machine's sections, as on its own org:
                    view | resync | rename --to N | prune | readopt | cloudflare --profile P|none
                    | disk [--refresh] | nodes | tailscale-profiles | sleep <project-id> | rm [--destroy-workloads]
                    | hardware | usage | alerts … | interfaces … | ingress … | lan-ca | update
                    | sleep-suggestions | engine … | runtime … | images …
  ownship admin projects [--q Q] [--status S] [--page N] | show <id>
  ownship admin deployments [--q Q] [--status S] [--trigger T] [--page N]
  ownship admin audit [--cursor C]
  ownship admin errors [--status new|acknowledged|resolved] [--q Q] [--service S] [--page N] | show <id>
                     | status <id> new|acknowledged|resolved | bulk new|acknowledged|resolved|delete <id>… | count [--follow]
  ownship admin support [--status open|awaiting_user|closed] [--category C] [--q Q] | show <id>
                      | reply <id> [MSG] | close <id> | reopen <id> | count
  ownship admin leads [--q Q] [--stage S] [--newsletter N] [--page N] | stage <id> STAGE | notes <id> [TEXT|off]
                    | export [--out FILE]
  ownship admin newsletter [list] | send --subject S [--body B] [--test]
  ownship admin emails [list] [--user ID] [--page N] | senders
                     | send --sender support|management --to E --subject S [--body B] [--signature S]
  ownship admin analytics [--range 24h|7d|30d|90d]
  ownship admin vm-images [list] | add --id I --label L --family F --image-url U --checksum-url U
                        [--signature-url U] [--signing-key FILE] [--disabled] [--order N]
                        | edit <id> [same flags] | rm <id> | check <id>
  ownship admin community-templates [list] | verify <id> on|off | remove <id> on|off | rm-media <id> icon|banner
  ownship admin template-installs`

// adminCmd is the platform admin panel. It rides the browser session, since the panel
// refuses API tokens.
func adminCmd(args []string) error {
	if len(args) == 0 || args[0] == "help" {
		fmt.Fprintln(stdout, strings.TrimPrefix(adminUsage, "\n"))
		return nil
	}
	sc, _, err := sessionClient()
	if err != nil {
		return err
	}
	area, rest := args[0], args[1:]
	switch area {
	case "overview":
		return adminShow(sc, "/admin/overview")
	case "users", "user":
		return adminUsers(sc, rest)
	case "orgs", "org":
		return adminOrgs(sc, rest)
	case "machines":
		return adminResource(sc, "/admin/machines", rest, []string{"q", "status"},
			[]string{"name", "status", "orgName", "agentVersion", "agentOutdated", "lastSeenAt", "id"})
	case "machine":
		return adminMachine(sc, rest)
	case "projects", "project":
		return adminResource(sc, "/admin/projects", rest, []string{"q", "status"},
			[]string{"name", "status", "orgName", "machineName", "repoFullName", "image", "id"})
	case "deployments":
		return adminList(sc, "/admin/deployments", rest, []string{"q", "status", "trigger"},
			[]string{"number", "status", "trigger", "projectName", "orgName", "createdAt", "id"})
	case "audit":
		return adminAudit(sc, rest)
	case "errors", "error":
		return adminErrors(sc, rest)
	case "support":
		return adminSupport(sc, rest)
	case "leads", "lead":
		return adminLeads(sc, rest)
	case "newsletter":
		return adminNewsletter(sc, rest)
	case "emails", "email":
		return adminEmails(sc, rest)
	case "analytics":
		q := ""
		if r := flagValue(rest, "--range"); r != "" {
			q = "?range=" + url.QueryEscape(r)
		}
		return adminShow(sc, "/admin/analytics"+q)
	case "vm-images":
		return adminVMImages(sc, rest)
	case "community-templates":
		return adminCommunityTemplates(sc, rest)
	case "template-installs":
		return adminShow(sc, "/admin/templates/installs")
	}
	return fmt.Errorf("unknown admin area %q (try `ownship admin help`)", area)
}

func getDoc(c *api.Client, path string) (any, error) {
	var raw json.RawMessage
	if err := c.Get(path, &raw); err != nil {
		return nil, adminHint(err)
	}
	return jsonview.Decode(raw)
}

func adminShow(c *api.Client, path string) error {
	v, err := getDoc(c, path)
	if err != nil {
		return err
	}
	fmt.Fprint(stdout, jsonview.Render(v, ""))
	return nil
}

// adminHint explains the panel's 401/403, which otherwise read as a bad login.
func adminHint(err error) error {
	var apiErr *api.APIError
	if errors.As(err, &apiErr) && (apiErr.StatusCode == 401 || apiErr.StatusCode == 403) {
		return fmt.Errorf("%w\n(the admin panel needs a platform role: support to read, admin to change)", err)
	}
	return err
}

// adminQuery turns --name flags into query parameters, plus the page.
func adminQuery(args []string, filters []string) string {
	q := url.Values{}
	for _, f := range filters {
		if v := flagValue(args, "--"+f); v != "" {
			q.Set(f, v)
		}
	}
	page := flagValue(args, "--page")
	if page == "" {
		page = "1"
	}
	q.Set("page", page)
	q.Set("pageSize", "50")
	return "?" + q.Encode()
}

func adminList(c *api.Client, path string, args, filters, cols []string) error {
	v, err := getDoc(c, path+adminQuery(args, filters))
	if err != nil {
		return err
	}
	printPaged(v, cols)
	return nil
}

func printPaged(v any, cols []string) {
	items, _ := v.([]any)
	d, paged := v.(*jsonview.Doc)
	if paged {
		items, _ = d.Get("items").([]any)
	}
	if len(items) == 0 {
		fmt.Fprintln(stdout, "Nothing matches.")
		return
	}
	fmt.Fprint(stdout, jsonview.Table(items, cols))
	if paged {
		fmt.Fprintf(stdout, "\npage %s · %s total\n", d.Str("page"), d.Str("total"))
	}
}

// adminResource is a list with `show <id>`.
func adminResource(c *api.Client, path string, args, filters, cols []string) error {
	if len(args) > 0 && args[0] == "show" {
		id, err := oneID(args[1:], "show <id>")
		if err != nil {
			return err
		}
		return adminShow(c, path+"/"+url.PathEscape(id))
	}
	return adminList(c, path, args, filters, cols)
}

func oneID(args []string, usage string) (string, error) {
	ids := positional(args)
	if len(ids) == 0 {
		return "", fmt.Errorf("usage: ownship admin … %s", usage)
	}
	return ids[0], nil
}

func adminPost(c *api.Client, path string, body any, done string) error {
	if err := c.Post(path, body, nil); err != nil {
		return adminHint(err)
	}
	fmt.Fprintln(stdout, done)
	return nil
}

func adminUsers(c *api.Client, args []string) error {
	action := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action, args = args[0], args[1:]
	}
	switch action {
	case "", "list", "show":
		if action == "list" {
			action = ""
		}
		return adminResource(c, "/admin/users", append(nonEmpty(action), args...), []string{"q", "role", "status"},
			[]string{"name", "email", "platformRole", "suspendedAt", "twoFactorEnabled", "createdAt", "id"})
	case "role":
		ids := positional(args)
		if len(ids) < 2 {
			return fmt.Errorf("usage: ownship admin users role <id> user|support|admin")
		}
		return adminPost(c, "/admin/users/"+url.PathEscape(ids[0])+"/role", map[string]any{"role": ids[1]}, "Role set.")
	case "suspend", "unsuspend":
		id, err := oneID(args, action+" <id>")
		if err != nil {
			return err
		}
		if action == "suspend" && !confirm("Suspend this account? It is signed out everywhere.", hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		return adminPost(c, "/admin/users/"+url.PathEscape(id)+"/suspend",
			map[string]any{"suspended": action == "suspend"}, "Done.")
	}
	return fmt.Errorf("unknown users action %q (list | show | role | suspend | unsuspend)", action)
}

func nonEmpty(s string) []string {
	if s == "" {
		return nil
	}
	return []string{s}
}

func adminOrgs(c *api.Client, args []string) error {
	if len(args) > 0 && args[0] == "plan" {
		id, err := oneID(args[1:], "plan <id> --plan P | --clear")
		if err != nil {
			return err
		}
		path := "/admin/orgs/" + url.PathEscape(id) + "/plan"
		if hasFlag(args, "--clear") {
			if err := c.Delete(path); err != nil {
				return adminHint(err)
			}
			fmt.Fprintln(stdout, "Assigned plan removed; the org is back on its subscription.")
			return nil
		}
		plan := flagValue(args, "--plan")
		if plan == "" {
			return fmt.Errorf("usage: ownship admin orgs plan <id> --plan free|pro|team|fleet [--seats N] [--until YYYY-MM-DD]")
		}
		body := map[string]any{"plan": plan, "expiresAt": nil}
		if s := flagValue(args, "--seats"); s != "" {
			n, err := atoiFlag(s, "--seats")
			if err != nil {
				return err
			}
			body["seats"] = n
		}
		if u := flagValue(args, "--until"); u != "" {
			t, err := time.Parse("2006-01-02", u)
			if err != nil {
				return fmt.Errorf("--until wants YYYY-MM-DD")
			}
			body["expiresAt"] = t.Add(24*time.Hour - time.Second).UTC().Format(time.RFC3339)
		}
		return adminPost(c, path, body, "Plan assigned.")
	}
	if len(args) > 0 && args[0] == "list" {
		args = args[1:]
	}
	return adminResource(c, "/admin/orgs", args, []string{"q", "plan"},
		[]string{"name", "slug", "plan", "members", "projects", "machines", "createdAt", "id"})
}

func atoiFlag(s, name string) (int, error) {
	var n int
	if _, err := fmt.Sscan(s, &n); err != nil {
		return 0, fmt.Errorf("%s wants a number", name)
	}
	return n, nil
}

// adminMachine runs the org machine sections against /admin/machines/:id, where the api
// mounts the same controller for staff.
func adminMachine(c *api.Client, args []string) error {
	ids := positional(args)
	if len(ids) < 2 {
		return fmt.Errorf("usage: ownship admin machine <id> <action> … (try `ownship admin help`)")
	}
	id, action := ids[0], ids[1]
	rest := removeFirst(removeFirst(args, id), action)
	base := "/admin/machines/" + url.PathEscape(id)
	var view struct {
		Machine api.Machine `json:"machine"`
	}
	if err := c.Get(base+"/view", &view); err != nil {
		return adminHint(err)
	}
	h := &view.Machine
	scoped := c.WithRewrite(func(p string) string {
		if p == "/tailscale/profiles" {
			return base + "/tailscale-profiles"
		}
		if strings.HasPrefix(p, "/machines/"+h.ID) {
			return "/admin" + p
		}
		return p
	})
	if run := machineExtraActions[action]; run != nil {
		return adminHint(run(scoped, h, rest))
	}
	switch action {
	case "view":
		return adminShow(c, base+"/view")
	case "tailscale-profiles":
		return adminShow(c, base+"/tailscale-profiles")
	case "resync":
		return adminPost(c, base+"/resync", nil, "Resync requested.")
	case "prune":
		if !confirm("Prune unused images and build cache? Volumes are never touched.", hasFlag(rest, "--yes")) {
			return fmt.Errorf("aborted")
		}
		return adminPost(c, base+"/prune", nil, "Prune requested.")
	case "readopt":
		var code struct {
			Code string `json:"code"`
		}
		if err := c.Post(base+"/readopt-codes", nil, &code); err != nil {
			return adminHint(err)
		}
		fmt.Fprintf(stdout, "Run this on the reinstalled machine to re-adopt it as %s:\n\n", safeText(h.Name))
		fmt.Fprintf(stdout, "  curl -fsSL %s/install-agent.sh | sh -s -- pair %s\n", assetsBase, code.Code)
		return nil
	case "rename":
		to := flagValue(rest, "--to")
		if to == "" {
			return fmt.Errorf("usage: ownship admin machine <id> rename --to NAME")
		}
		if err := c.Patch(base, map[string]any{"name": to}); err != nil {
			return adminHint(err)
		}
		fmt.Fprintln(stdout, "Renamed.")
		return nil
	case "cloudflare":
		p := flagValue(rest, "--profile")
		if p == "" {
			return fmt.Errorf("usage: ownship admin machine <id> cloudflare --profile ID|none")
		}
		var profile any = p
		if p == "none" {
			profile = nil
		}
		if err := c.Patch(base+"/cloudflare-profile", map[string]any{"profileId": profile}); err != nil {
			return adminHint(err)
		}
		fmt.Fprintln(stdout, "Cloudflare profile set.")
		return nil
	case "disk":
		if hasFlag(rest, "--refresh") {
			return adminPost(c, base+"/disk-usage/refresh", nil, "Refresh requested — re-run in a moment.")
		}
		return adminShow(c, base+"/disk-usage")
	case "nodes":
		return adminShow(c, base+"/nodes")
	case "sleep":
		pid, err := oneID(rest, "machine <id> sleep <project-id>")
		if err != nil {
			return err
		}
		return adminPost(c, base+"/projects/"+url.PathEscape(pid)+"/sleep", nil, "Sleep requested.")
	case "rm":
		destroy := hasFlag(rest, "--destroy-workloads")
		prompt := fmt.Sprintf("Unpair %s? Its workloads keep running.", safeText(h.Name))
		path := base
		if destroy {
			prompt = fmt.Sprintf("Delete %s and destroy every workload on it?", safeText(h.Name))
			path += "?destroyWorkloads=true"
		}
		if !confirm(prompt, hasFlag(rest, "--yes")) {
			return fmt.Errorf("aborted")
		}
		if err := c.Delete(path); err != nil {
			return adminHint(err)
		}
		fmt.Fprintln(stdout, "Done.")
		return nil
	}
	return fmt.Errorf("unknown machine action %q (try `ownship admin help`)", action)
}

func adminAudit(c *api.Client, args []string) error {
	q := "?limit=50"
	if cur := flagValue(args, "--cursor"); cur != "" {
		q += "&cursor=" + url.QueryEscape(cur)
	}
	v, err := getDoc(c, "/admin/audit"+q)
	if err != nil {
		return err
	}
	items, _ := v.([]any)
	if len(items) == 0 {
		fmt.Fprintln(stdout, "No entries.")
		return nil
	}
	fmt.Fprint(stdout, jsonview.Table(items, []string{"createdAt", "actorName", "action", "targetType", "targetId", "ip"}))
	if last, ok := items[len(items)-1].(*jsonview.Doc); ok && len(items) == 50 {
		fmt.Fprintf(stdout, "\nolder: ownship admin audit --cursor %s\n", last.Str("id"))
	}
	return nil
}

func adminErrors(c *api.Client, args []string) error {
	action := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action, args = args[0], args[1:]
	}
	switch action {
	case "", "list":
		return adminList(c, "/admin/errors", args, []string{"status", "q", "service"},
			[]string{"status", "service", "kind", "message", "count", "lastSeenAt", "id"})
	case "show":
		id, err := oneID(args, "errors show <id>")
		if err != nil {
			return err
		}
		return adminShow(c, "/admin/errors/"+url.PathEscape(id))
	case "status":
		ids := positional(args)
		if len(ids) < 2 {
			return fmt.Errorf("usage: ownship admin errors status <id> new|acknowledged|resolved")
		}
		return adminPost(c, "/admin/errors/"+url.PathEscape(ids[0])+"/status", map[string]any{"status": ids[1]}, "Status set.")
	case "bulk":
		ids := positional(args)
		if len(ids) < 2 {
			return fmt.Errorf("usage: ownship admin errors bulk new|acknowledged|resolved|delete <id>…")
		}
		if ids[0] == "delete" && !confirm(fmt.Sprintf("Delete %d error groups?", len(ids)-1), hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		var res struct {
			Affected int `json:"affected"`
		}
		if err := c.Post("/admin/errors/bulk", map[string]any{"action": ids[0], "ids": ids[1:]}, &res); err != nil {
			return adminHint(err)
		}
		fmt.Fprintf(stdout, "%d updated.\n", res.Affected)
		return nil
	case "count":
		if hasFlag(args, "--follow") {
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
			defer stop()
			fmt.Fprintln(stdout, "New error groups, live (Ctrl-C to stop):")
			return adminHint(c.Events(ctx, "/admin/errors/count/stream", func(data []byte) {
				fmt.Fprintf(stdout, "%s  %s\n", time.Now().Format("15:04:05"), safeText(countText(data)))
			}))
		}
		return adminShow(c, "/admin/errors/count")
	}
	return fmt.Errorf("unknown errors action %q (list | show | status | bulk | count)", action)
}

// countText reads {"count": n} or a bare number.
func countText(data []byte) string {
	v, err := jsonview.Decode(data)
	if err != nil {
		return string(data)
	}
	if d, ok := v.(*jsonview.Doc); ok {
		return d.Str("new") + " new"
	}
	return jsonview.Cell(v) + " new"
}

func adminSupport(c *api.Client, args []string) error {
	action := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action, args = args[0], args[1:]
	}
	base := "/admin/support/tickets"
	switch action {
	case "", "list":
		q := url.Values{}
		for _, f := range []string{"status", "category", "q"} {
			if v := flagValue(args, "--"+f); v != "" {
				q.Set(f, v)
			}
		}
		v, err := getDoc(c, base+"?"+q.Encode())
		if err != nil {
			return err
		}
		printPaged(v, []string{"number", "status", "category", "subject", "requesterEmail", "lastMessageAt", "id"})
		return nil
	case "count":
		return adminShow(c, base+"/count")
	case "show":
		id, err := oneID(args, "support show <id>")
		if err != nil {
			return err
		}
		return adminShow(c, base+"/"+url.PathEscape(id))
	case "reply":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship admin support reply <id> [MSG]   (no MSG: read from stdin)")
		}
		body, err := bodyOrStdin(strings.Join(ids[1:], " "))
		if err != nil {
			return err
		}
		return adminPost(c, base+"/"+url.PathEscape(ids[0])+"/messages", map[string]any{"body": body}, "Reply sent.")
	case "close", "reopen":
		id, err := oneID(args, "support "+action+" <id>")
		if err != nil {
			return err
		}
		return adminPost(c, base+"/"+url.PathEscape(id)+"/"+action, nil, "Done.")
	}
	return fmt.Errorf("unknown support action %q (list | show | reply | close | reopen | count)", action)
}

func adminLeads(c *api.Client, args []string) error {
	action := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action, args = args[0], args[1:]
	}
	switch action {
	case "", "list":
		return adminList(c, "/admin/leads", args, []string{"q", "stage", "newsletter"},
			nil)
	case "stage", "notes":
		ids := positional(args)
		if len(ids) < 1 || (action == "stage" && len(ids) < 2) {
			return fmt.Errorf("usage: ownship admin leads stage <id> new|contacted|qualified|won|lost | notes <id> [TEXT|off]")
		}
		body := map[string]any{}
		if action == "stage" {
			body["stage"] = ids[1]
		} else {
			text := strings.Join(ids[1:], " ")
			if text == "off" {
				body["notes"] = nil
			} else {
				t, err := bodyOrStdin(text)
				if err != nil {
					return err
				}
				body["notes"] = t
			}
		}
		if err := c.Patch("/admin/leads/"+url.PathEscape(ids[0]), body); err != nil {
			return adminHint(err)
		}
		fmt.Fprintln(stdout, "Lead updated.")
		return nil
	case "export":
		q := adminQuery(args, []string{"q", "stage", "newsletter"})
		csv, err := c.GetRaw("/admin/leads/export" + q)
		if err != nil {
			return adminHint(err)
		}
		out := flagValue(args, "--out")
		if out == "" {
			_, err := stdout.Write(csv)
			return err
		}
		if err := os.WriteFile(out, csv, 0o600); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Saved %s.\n", out)
		return nil
	}
	return fmt.Errorf("unknown leads action %q (list | stage | notes | export)", action)
}

func adminNewsletter(c *api.Client, args []string) error {
	if len(args) == 0 || args[0] == "list" {
		v, err := getDoc(c, "/admin/newsletter/broadcasts")
		if err != nil {
			return err
		}
		printPaged(v, nil)
		return nil
	}
	if args[0] != "send" {
		return fmt.Errorf("usage: ownship admin newsletter [list] | send --subject S [--body B] [--test]")
	}
	subject := flagValue(args, "--subject")
	if subject == "" {
		return fmt.Errorf("usage: ownship admin newsletter send --subject S [--body B] [--test]   (no --body: read from stdin)")
	}
	body, err := bodyOrStdin(flagValue(args, "--body"))
	if err != nil {
		return err
	}
	test := hasFlag(args, "--test")
	if !test && !confirm("Send this to every confirmed subscriber?", hasFlag(args, "--yes")) {
		return fmt.Errorf("aborted")
	}
	done := "Broadcast queued."
	if test {
		done = "Test sent to your own address."
	}
	return adminPost(c, "/admin/newsletter/broadcasts", map[string]any{"subject": subject, "body": body, "test": test}, done)
}

func adminEmails(c *api.Client, args []string) error {
	action := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action, args = args[0], args[1:]
	}
	switch action {
	case "", "list":
		q := adminQuery(args, nil)
		if u := flagValue(args, "--user"); u != "" {
			q += "&userId=" + url.QueryEscape(u)
		}
		v, err := getDoc(c, "/admin/emails"+q)
		if err != nil {
			return err
		}
		printPaged(v, nil)
		return nil
	case "senders":
		return adminShow(c, "/admin/emails/senders")
	case "send":
		sender, to, subject := flagValue(args, "--sender"), flagValue(args, "--to"), flagValue(args, "--subject")
		if sender == "" || to == "" || subject == "" {
			return fmt.Errorf("usage: ownship admin emails send --sender support|management --to E --subject S [--body B] [--signature S]")
		}
		body, err := bodyOrStdin(flagValue(args, "--body"))
		if err != nil {
			return err
		}
		payload := map[string]any{"sender": sender, "to": to, "subject": subject, "body": body}
		if s := flagValue(args, "--signature"); s != "" {
			payload["signature"] = s
		}
		return adminPost(c, "/admin/emails", payload, "Email queued.")
	}
	return fmt.Errorf("unknown emails action %q (list | senders | send)", action)
}

func adminVMImages(c *api.Client, args []string) error {
	action := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action, args = args[0], args[1:]
	}
	switch action {
	case "list":
		v, err := getDoc(c, "/admin/vm-images")
		if err != nil {
			return err
		}
		printPaged(v, nil)
		return nil
	case "add", "edit":
		body, err := vmImageBody(args)
		if err != nil {
			return err
		}
		if action == "add" {
			id := flagValue(args, "--id")
			if id == "" {
				return fmt.Errorf("usage: ownship admin vm-images add --id I --label L --family F --image-url U --checksum-url U …")
			}
			body["id"] = id
			return adminPost(c, "/admin/vm-images", body, "Image added to the catalogue.")
		}
		id, err := oneID(args, "vm-images edit <id> …")
		if err != nil {
			return err
		}
		if err := c.Put("/admin/vm-images/"+url.PathEscape(id), body, nil); err != nil {
			return adminHint(err)
		}
		fmt.Fprintln(stdout, "Image updated.")
		return nil
	case "rm":
		id, err := oneID(args, "vm-images rm <id>")
		if err != nil {
			return err
		}
		if err := c.Delete("/admin/vm-images/" + url.PathEscape(id)); err != nil {
			return adminHint(err)
		}
		fmt.Fprintln(stdout, "Removed from the catalogue.")
		return nil
	case "check":
		id, err := oneID(args, "vm-images check <id>")
		if err != nil {
			return err
		}
		var raw json.RawMessage
		if err := c.Post("/admin/vm-images/"+url.PathEscape(id)+"/check", nil, &raw); err != nil {
			return adminHint(err)
		}
		v, err := jsonview.Decode(raw)
		if err != nil {
			return err
		}
		fmt.Fprint(stdout, jsonview.Render(v, ""))
		return nil
	}
	return fmt.Errorf("unknown vm-images action %q (list | add | edit | rm | check)", action)
}

// vmImageBody reads the catalogue fields; edit sends them all, like the dashboard's form.
func vmImageBody(args []string) (map[string]any, error) {
	body := map[string]any{
		"label":        flagValue(args, "--label"),
		"family":       flagValue(args, "--family"),
		"imageUrl":     flagValue(args, "--image-url"),
		"checksumUrl":  flagValue(args, "--checksum-url"),
		"signatureUrl": nil,
		"signingKey":   nil,
		"enabled":      !hasFlag(args, "--disabled"),
	}
	if body["label"] == "" || body["family"] == "" || body["imageUrl"] == "" || body["checksumUrl"] == "" {
		return nil, fmt.Errorf("--label, --family, --image-url and --checksum-url are required")
	}
	if s := flagValue(args, "--signature-url"); s != "" {
		body["signatureUrl"] = s
	}
	if f := flagValue(args, "--signing-key"); f != "" {
		key, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		body["signingKey"] = string(key)
	}
	if o := flagValue(args, "--order"); o != "" {
		n, err := atoiFlag(o, "--order")
		if err != nil {
			return nil, err
		}
		body["sortOrder"] = n
	}
	return body, nil
}

func adminCommunityTemplates(c *api.Client, args []string) error {
	action := "list"
	if len(args) > 0 {
		action, args = args[0], args[1:]
	}
	base := "/admin/community-templates"
	switch action {
	case "list":
		v, err := getDoc(c, base)
		if err != nil {
			return err
		}
		printPaged(v, nil)
		return nil
	case "verify", "remove":
		ids := positional(args)
		if len(ids) < 2 || (ids[1] != "on" && ids[1] != "off") {
			return fmt.Errorf("usage: ownship admin community-templates %s <id> on|off", action)
		}
		field := map[string]string{"verify": "verified", "remove": "removed"}[action]
		if err := c.Patch(base+"/"+url.PathEscape(ids[0])+"/"+action, map[string]any{field: ids[1] == "on"}); err != nil {
			return adminHint(err)
		}
		fmt.Fprintln(stdout, "Done.")
		return nil
	case "rm-media":
		ids := positional(args)
		if len(ids) < 2 {
			return fmt.Errorf("usage: ownship admin community-templates rm-media <id> icon|banner")
		}
		if err := c.Delete(base + "/" + url.PathEscape(ids[0]) + "/media/" + url.PathEscape(ids[1])); err != nil {
			return adminHint(err)
		}
		fmt.Fprintln(stdout, "Removed.")
		return nil
	}
	return fmt.Errorf("unknown community-templates action %q (list | verify | remove | rm-media)", action)
}
