package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ownship/cli/internal/api"
)

const orgExtraUsage = `
organization
  ownship search "QUERY"                        everything in the org (deploy: x, #42, a sha prefix)
  ownship overview                              deploys, uptime, incidents and databases at a glance
  ownship support [list] | open --category C --subject S [--body B] | show <id> | reply <id> [MSG] | close <id>
  ownship buddy [offers] | add --machine H | offer --machine H | revoke <offer-id> | redeem <code>
  ownship templates community [list] | mine | install <id> [--name N] [--machine H] [--base-os ID]
                    | publish --file manifest.json | update <id> --file F | rm <id>
  ownship plan upgrade --plan pro|team [--cycle monthly|yearly] [--seats N] | portal   (opens the browser)
  ownship audit [--method POST|PATCH|PUT|DELETE|EVENT] [--route PREFIX] [--actor-type T] [--from D] [--to D] [--ip IP]
  ownship keychain tailscale [list] | add --name N --client-id ID --tags tag:a,tag:b [--secret S | --federated]
  ownship keychain redhat [show] | set --org-id ID [--key K] | rm      RHEL VMs register with it
                            | rm <id> | federation
  ownship keychain git [list] | add gitea|gitlab --name N --url https://… [--token T]
                      | add generic --name N [--known-hosts FILE] | test <id> | rm <id>
  ownship github app | claimable | claim <installation-id> | rm <id>` + webParityUsage + adminUsage

// orgExtraDispatch handles the top-level commands added for web parity.
func orgExtraDispatch(cmd string, args []string) (bool, error) {
	switch cmd {
	case "search":
		return true, searchCmd(args)
	case "overview":
		return true, overviewCmd()
	case "support":
		return true, supportCmd(args)
	case "buddy", "backup-buddy":
		return true, buddyCmd(args)
	case "template":
		return true, templateCmd(args)
	case "presence":
		return true, presenceCmd()
	case "admin":
		return true, adminCmd(args)
	}
	return false, nil
}

func searchCmd(args []string) error {
	q := strings.TrimSpace(strings.Join(args, " "))
	if q == "" {
		return fmt.Errorf(`usage: ownship search "QUERY"`)
	}
	client, err := newClient()
	if err != nil {
		return err
	}
	var res struct {
		Hits []struct {
			Kind     string  `json:"kind"`
			ID       string  `json:"id"`
			Title    string  `json:"title"`
			Subtitle *string `json:"subtitle"`
			Status   *string `json:"status"`
		} `json:"hits"`
	}
	if err := client.Get("/search?q="+url.QueryEscape(q), &res); err != nil {
		return err
	}
	if len(res.Hits) == 0 {
		fmt.Fprintln(stdout, "No matches.")
		return nil
	}
	rows := make([][]string, 0, len(res.Hits))
	for _, h := range res.Hits {
		rows = append(rows, []string{h.Kind, h.Title, orDash(strPtr(h.Subtitle)), orDash(strPtr(h.Status)), h.ID})
	}
	table([]string{"KIND", "TITLE", "DETAIL", "STATUS", "ID"}, rows)
	return nil
}

func overviewCmd() error {
	client, err := newClient()
	if err != nil {
		return err
	}
	tz := os.Getenv("TZ")
	if tz == "" {
		tz = time.Local.String()
	}
	if tz == "Local" {
		tz = "UTC"
	}
	var o struct {
		Deploys struct {
			Days []struct {
				Date      string `json:"date"`
				Succeeded int    `json:"succeeded"`
				Failed    int    `json:"failed"`
				InFlight  int    `json:"inFlight"`
			} `json:"days"`
			Total7d         int      `json:"total7d"`
			PrevTotal7d     int      `json:"prevTotal7d"`
			SuccessRate7d   *float64 `json:"successRate7d"`
			MedianSeconds7d *float64 `json:"medianSeconds7d"`
		} `json:"deploys"`
		Uptime struct {
			Average24h *float64 `json:"average24h"`
		} `json:"uptime"`
		OpenIncidents []struct {
			ProjectName string  `json:"projectName"`
			OpenedAt    string  `json:"openedAt"`
			Cause       *string `json:"cause"`
			Kind        string  `json:"kind"`
		} `json:"openIncidents"`
		Databases struct {
			Total int `json:"total"`
			Live  int `json:"live"`
		} `json:"databases"`
	}
	if err := client.Get("/overview?tz="+url.QueryEscape(tz), &o); err != nil {
		return err
	}
	pct := func(v *float64) string {
		if v == nil {
			return "—"
		}
		return fmt.Sprintf("%.1f%%", *v)
	}
	median := "—"
	if o.Deploys.MedianSeconds7d != nil {
		median = (time.Duration(*o.Deploys.MedianSeconds7d) * time.Second).String()
	}
	daily := make([]float64, len(o.Deploys.Days))
	for i, d := range o.Deploys.Days {
		daily[i] = float64(d.Succeeded + d.Failed + d.InFlight)
	}
	fmt.Fprintf(stdout, "Deploys (7d)   %d (previous 7d: %d)   success %s   median %s\n", o.Deploys.Total7d, o.Deploys.PrevTotal7d, pct(o.Deploys.SuccessRate7d), median)
	fmt.Fprintf(stdout, "Per day        %s\n", sparkline(daily))
	fmt.Fprintf(stdout, "Uptime (24h)   %s\n", pct(o.Uptime.Average24h))
	fmt.Fprintf(stdout, "Databases      %d live of %d\n", o.Databases.Live, o.Databases.Total)
	if len(o.OpenIncidents) == 0 {
		fmt.Fprintln(stdout, "Incidents      none open")
		return nil
	}
	fmt.Fprintln(stdout)
	rows := make([][]string, 0, len(o.OpenIncidents))
	for _, i := range o.OpenIncidents {
		rows = append(rows, []string{i.ProjectName, api.IncidentKindLabel(i.Kind), i.OpenedAt, orDash(strPtr(i.Cause))})
	}
	table([]string{"OPEN INCIDENT", "TYPE", "SINCE", "CAUSE"}, rows)
	return nil
}

var supportCategories = []string{"sales", "billing", "technical", "account", "security", "suggestion", "other"}

func supportCmd(args []string) error {
	client, err := newClient()
	if err != nil {
		return err
	}
	action := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "list":
		var ts []struct {
			ID            string `json:"id"`
			Number        int    `json:"number"`
			Category      string `json:"category"`
			Subject       string `json:"subject"`
			Status        string `json:"status"`
			LastMessageAt string `json:"lastMessageAt"`
		}
		if err := client.Get("/support/tickets", &ts); err != nil {
			return err
		}
		rows := make([][]string, 0, len(ts))
		for _, t := range ts {
			rows = append(rows, []string{"#" + strconv.Itoa(t.Number), t.Subject, t.Category, t.Status, t.LastMessageAt, t.ID})
		}
		table([]string{"TICKET", "SUBJECT", "CATEGORY", "STATUS", "LAST MESSAGE", "ID"}, rows)
		return nil
	case "open":
		category := flagValue(args, "--category")
		subject := flagValue(args, "--subject")
		if subject == "" || !contains(supportCategories, category) {
			return fmt.Errorf("usage: ownship support open --category %s --subject S [--body B] (no --body reads stdin)", strings.Join(supportCategories, "|"))
		}
		body, err := bodyOrStdin(flagValue(args, "--body"))
		if err != nil {
			return err
		}
		var t struct {
			ID     string `json:"id"`
			Number int    `json:"number"`
		}
		if err := client.Post("/support/tickets", map[string]any{"category": category, "subject": subject, "body": body}, &t); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Opened ticket #%d (%s). We reply by email and here: ownship support show %s\n", t.Number, t.ID, t.ID)
		return nil
	case "show":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship support show <id>")
		}
		var t struct {
			Number   int    `json:"number"`
			Subject  string `json:"subject"`
			Category string `json:"category"`
			Status   string `json:"status"`
			Messages []struct {
				AuthorType string `json:"authorType"`
				Body       string `json:"body"`
				CreatedAt  string `json:"createdAt"`
			} `json:"messages"`
		}
		if err := client.Get("/support/tickets/"+ids[0], &t); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "#%d %s  [%s, %s]\n", t.Number, safeText(t.Subject), t.Category, t.Status)
		for _, m := range t.Messages {
			who := "you"
			if m.AuthorType != "user" && m.AuthorType != "guest" {
				who = "Ownship"
			}
			fmt.Fprintf(stdout, "\n— %s, %s\n%s\n", who, m.CreatedAt, safeText(m.Body))
		}
		return nil
	case "reply":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship support reply <id> [MESSAGE] (no message reads stdin)")
		}
		msg := ""
		if len(ids) > 1 {
			msg = strings.Join(ids[1:], " ")
		}
		body, err := bodyOrStdin(msg)
		if err != nil {
			return err
		}
		if err := client.Post("/support/tickets/"+ids[0]+"/messages", map[string]any{"body": body}, nil); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Reply sent.")
		return nil
	case "close":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship support close <id>")
		}
		if !confirm("Close this ticket? Only support can reopen it.", hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		if err := client.Post("/support/tickets/"+ids[0]+"/close", nil, nil); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Closed.")
		return nil
	default:
		return fmt.Errorf("unknown support action %q (list | open | show | reply | close)", action)
	}
}

func bodyOrStdin(v string) (string, error) {
	if strings.TrimSpace(v) != "" {
		return v, nil
	}
	if capturing {
		return "", errNoPrompt
	}
	fmt.Fprintln(os.Stderr, "Type the message, then Ctrl-D:")
	b, err := io.ReadAll(os.Stdin)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(string(b)) == "" {
		return "", fmt.Errorf("empty message")
	}
	return string(b), nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func buddyCmd(args []string) error {
	client, err := newClient()
	if err != nil {
		return err
	}
	action := "offers"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "offers":
		var offers []struct {
			ID         string  `json:"id"`
			MachineID  string  `json:"machineId"`
			ExpiresAt  string  `json:"expiresAt"`
			RedeemedAt *string `json:"redeemedAt"`
		}
		if err := client.Get("/backup-buddy/offers", &offers); err != nil {
			return err
		}
		rows := make([][]string, 0, len(offers))
		for _, o := range offers {
			state := "open until " + o.ExpiresAt
			if o.RedeemedAt != nil {
				state = "redeemed " + *o.RedeemedAt
			}
			rows = append(rows, []string{machineName(client, o.MachineID), state, o.ID})
		}
		table([]string{"MACHINE", "STATE", "ID"}, rows)
		return nil
	case "add", "offer":
		h, err := resolveMachine(client, flagValue(args, "--machine"))
		if err != nil {
			return err
		}
		if action == "add" {
			if err := client.Post("/backup-buddy", map[string]any{"machineId": h.ID}, nil); err != nil {
				return roleHint(err)
			}
			fmt.Fprintf(stdout, "Provisioning a backup buddy on %s; its storage profile appears in `ownship keychain storage` once it is live.\n", h.Name)
			return nil
		}
		var o struct {
			Code      string `json:"code"`
			ExpiresAt string `json:"expiresAt"`
		}
		if err := client.Post("/backup-buddy/offers", map[string]any{"machineId": h.ID}, &o); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Give this single-use code to the other organization (expires %s):\n\n  %s\n\nThey run: ownship buddy redeem %s\n", o.ExpiresAt, o.Code, o.Code)
		return nil
	case "revoke":
		return simpleDelete(client, "/backup-buddy/offers/", args, "offer")
	case "redeem":
		codes := positional(args)
		if len(codes) == 0 {
			return fmt.Errorf("usage: ownship buddy redeem <code>")
		}
		if err := client.Post("/backup-buddy/redeem", map[string]any{"code": codes[0]}, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Redeemed: the buddy is being provisioned on their machine and becomes a storage profile here.")
		return nil
	default:
		return fmt.Errorf("unknown buddy action %q (offers | add | offer | revoke | redeem)", action)
	}
}

// communityTemplatesCmd is `ownship templates community …`.
func communityTemplatesCmd(client *api.Client, args []string) error {
	action := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	type tpl struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Category    string `json:"category"`
		Image       string `json:"image"`
		Description string `json:"description"`
		Verified    bool   `json:"verified"`
		Visibility  string `json:"visibility"`
	}
	switch action {
	case "list", "mine":
		path := "/community-templates"
		if action == "mine" {
			path += "/mine"
		}
		var ts []tpl
		if err := client.Get(path, &ts); err != nil {
			return err
		}
		rows := make([][]string, 0, len(ts))
		for _, t := range ts {
			badge := t.Visibility
			if t.Verified {
				badge = "verified"
			}
			rows = append(rows, []string{t.Name, t.Category, t.Image, orDash(badge), t.ID})
		}
		table([]string{"NAME", "CATEGORY", "IMAGE", "STATUS", "ID"}, rows)
		return nil
	case "install":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship templates community install <id> [--name N] [--machine H] [--base-os ID]")
		}
		h, err := resolveMachine(client, flagValue(args, "--machine"))
		if err != nil {
			return err
		}
		name := flagValue(args, "--name")
		if name == "" {
			return fmt.Errorf("--name is required")
		}
		body := map[string]any{"name": name, "machineId": h.ID}
		if v := flagValue(args, "--base-os"); v != "" {
			body["baseOs"] = v
		}
		parseNetworkFlags(args, body)
		if err := client.Post("/community-templates/"+ids[0]+"/instantiate", body, nil); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Installing %s on %s.\n", name, h.Name)
		return nil
	case "publish", "update":
		file := flagValue(args, "--file")
		if file == "" {
			return fmt.Errorf("usage: ownship templates community %s --file manifest.json (name, description, category, image, port, healthPath, memoryMb, vcpu, env, services, volumes)", action)
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		var manifest map[string]any
		if err := json.Unmarshal(raw, &manifest); err != nil {
			return fmt.Errorf("%s is not valid JSON: %w", file, err)
		}
		if action == "publish" {
			var t tpl
			if err := client.Post("/community-templates", manifest, &t); err != nil {
				return roleHint(err)
			}
			fmt.Fprintf(stdout, "Published %s (%s).\n", safeText(t.Name), t.ID)
			return nil
		}
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship templates community update <id> --file F")
		}
		if err := client.Patch("/community-templates/"+ids[0], manifest); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Updated.")
		return nil
	case "rm":
		return simpleDelete(client, "/community-templates/", args, "community template")
	default:
		return fmt.Errorf("unknown community action %q (list | mine | install | publish | update | rm)", action)
	}
}

// planBilling opens Stripe checkout or the portal; both are session-only, so never a token.
func planBilling(action string, args []string) error {
	client, _, err := sessionClient()
	if err != nil {
		return err
	}
	var res struct {
		URL string `json:"url"`
	}
	if action == "portal" {
		if err := client.Post("/billing/portal", nil, &res); err != nil {
			return roleHint(err)
		}
	} else {
		var state api.BillingState
		if err := client.Get("/billing", &state); err != nil {
			return roleHint(err)
		}
		if !state.PricingPublic {
			fmt.Fprintln(stdout, "Plans are not sold self-serve yet. Tell us what you need and we will set yours up:")
			fmt.Fprintln(stdout, `  ownship support open --category sales --subject "Plan enquiry" --body "..."`)
			return nil
		}
		plan := flagValue(args, "--plan")
		if plan != "pro" && plan != "team" {
			return fmt.Errorf("usage: ownship plan upgrade --plan pro|team [--cycle monthly|yearly] [--seats N]")
		}
		cycle := flagValue(args, "--cycle")
		if cycle == "" {
			cycle = "monthly"
		}
		body := map[string]any{"plan": plan, "cycle": cycle}
		if err := intFlag(args, "--seats", "seats", body); err != nil {
			return err
		}
		if err := client.Post("/billing/checkout", body, &res); err != nil {
			return roleHint(err)
		}
	}
	fmt.Fprintln(stdout, res.URL)
	if err := browse(res.URL); err != nil {
		fmt.Fprintln(stdout, "Open the URL above in your browser.")
	}
	return nil
}

// auditQuery turns `ownship audit` flags into the route's filter params.
func auditQuery(args []string) string {
	q := url.Values{}
	for flag, key := range map[string]string{"--method": "method", "--route": "route", "--actor-type": "actorType",
		"--from": "from", "--to": "to", "--ip": "ip", "--actor": "actorUserId"} {
		if v := flagValue(args, flag); v != "" {
			q.Set(key, v)
		}
	}
	if len(q) == 0 {
		return ""
	}
	return "?" + q.Encode()
}

func keychainTailscale(client *api.Client, action string, args []string) error {
	switch action {
	case "list":
		var ps []struct {
			ID       string   `json:"id"`
			Name     string   `json:"name"`
			Kind     string   `json:"kind"`
			ClientID string   `json:"clientId"`
			Tags     []string `json:"tags"`
		}
		if err := client.Get("/tailscale/profiles", &ps); err != nil {
			return err
		}
		rows := make([][]string, 0, len(ps))
		for _, p := range ps {
			rows = append(rows, []string{p.Name, p.Kind, p.ClientID, strings.Join(p.Tags, ","), p.ID})
		}
		table([]string{"NAME", "KIND", "CLIENT ID", "TAGS", "ID"}, rows)
		return nil
	case "federation":
		var f struct {
			Issuer  string `json:"issuer"`
			Subject string `json:"subject"`
		}
		if err := client.Get("/tailscale/profiles/federation", &f); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "In the Tailscale admin console, add a federated identity (Settings → Trust credentials) with:\n\n  Issuer   %s\n  Subject  %s\n\nthen: ownship keychain tailscale add --federated --name N --client-id ID --tags tag:ownship\n", f.Issuer, f.Subject)
		return nil
	case "add":
		name, clientID, tags := flagValue(args, "--name"), flagValue(args, "--client-id"), flagValue(args, "--tags")
		if name == "" || clientID == "" || tags == "" {
			return fmt.Errorf("usage: ownship keychain tailscale add --name N --client-id ID --tags tag:a,tag:b [--secret S | --federated]")
		}
		body := map[string]any{"name": name, "clientId": clientID, "tags": strings.Split(tags, ","), "kind": "federated"}
		if !hasFlag(args, "--federated") {
			secret, err := secretValue(args, "--secret", "OAuth client secret (tskey-client-…): ")
			if err != nil {
				return err
			}
			body["kind"] = "oauth"
			body["clientSecret"] = secret
		}
		if err := client.Post("/tailscale/profiles", body, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Tailscale profile saved (verified against your tailnet).")
		return nil
	case "rm":
		return simpleDelete(client, "/tailscale/profiles/", args, "Tailscale profile")
	default:
		return fmt.Errorf("unknown tailscale action %q (list | add | rm | federation)", action)
	}
}

func keychainGit(client *api.Client, action string, args []string) error {
	switch action {
	case "list":
		var conns []gitConnection
		if err := client.Get("/git-connections", &conns); err != nil {
			return err
		}
		rows := make([][]string, 0, len(conns))
		for _, c := range conns {
			where := orDash(strPtr(c.BaseURL))
			if c.Provider == "generic" {
				where = "ssh deploy key"
			}
			rows = append(rows, []string{c.Name, c.Provider, where, c.ID})
		}
		table([]string{"NAME", "PROVIDER", "WHERE", "ID"}, rows)
		return nil
	case "add":
		kinds := positional(args)
		if len(kinds) == 0 || !contains([]string{"gitea", "gitlab", "generic"}, kinds[0]) {
			return fmt.Errorf("usage: ownship keychain git add gitea|gitlab --name N --url https://… [--token T] | add generic --name N [--known-hosts FILE]")
		}
		name := flagValue(args, "--name")
		if name == "" {
			return fmt.Errorf("--name is required")
		}
		body := map[string]any{"provider": kinds[0], "name": name}
		if kinds[0] == "generic" {
			if f := flagValue(args, "--known-hosts"); f != "" {
				b, err := os.ReadFile(f)
				if err != nil {
					return err
				}
				body["knownHosts"] = string(b)
			}
		} else {
			base := flagValue(args, "--url")
			if base == "" {
				return fmt.Errorf("--url is required (https://git.example.com)")
			}
			token, err := secretValue(args, "--token", "Access token: ")
			if err != nil {
				return err
			}
			body["baseUrl"] = base
			body["token"] = token
		}
		var res struct {
			ID            string  `json:"id"`
			SSHPublicKey  *string `json:"sshPublicKey"`
			WebhookURL    *string `json:"webhookUrl"`
			WebhookSecret *string `json:"webhookSecret"`
		}
		if err := client.Post("/git-connections", body, &res); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Saved %s (%s).\n", name, res.ID)
		if res.SSHPublicKey != nil {
			fmt.Fprintf(stdout, "\nAdd this public key as a read-only deploy key on the repository:\n\n  %s\n", *res.SSHPublicKey)
		}
		if res.WebhookURL != nil && res.WebhookSecret != nil {
			fmt.Fprintf(stdout, "\nFor push and PR deploys, add a webhook (shown once):\n\n  URL     %s\n  Secret  %s\n", *res.WebhookURL, *res.WebhookSecret)
		}
		return nil
	case "test":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship keychain git test <id>")
		}
		var r struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}
		if err := client.Post("/git-connections/"+ids[0]+"/test", nil, &r); err != nil {
			return err
		}
		if !r.OK {
			return fmt.Errorf("%s", safeText(r.Message))
		}
		fmt.Fprintln(stdout, safeText(r.Message))
		return nil
	case "rm":
		return simpleDelete(client, "/git-connections/", args, "git connection")
	default:
		return fmt.Errorf("unknown git action %q (list | add | test | rm)", action)
	}
}

// githubExtra adds the GitHub App actions beyond listing.
func githubExtra(client *api.Client, action string, args []string) (bool, error) {
	switch action {
	case "app":
		var a struct {
			Slug *string `json:"slug"`
		}
		if err := client.Get("/github/app", &a); err != nil {
			return true, err
		}
		if a.Slug == nil {
			return true, fmt.Errorf("the GitHub App isn't configured on this control plane")
		}
		u := "https://github.com/apps/" + *a.Slug + "/installations/new"
		fmt.Fprintln(stdout, u)
		_ = browse(u)
		return true, nil
	case "claimable":
		var cs []struct {
			InstallationID int    `json:"installationId"`
			AccountLogin   string `json:"accountLogin"`
		}
		if err := client.Get("/github/installations/claimable", &cs); err != nil {
			return true, err
		}
		rows := make([][]string, 0, len(cs))
		for _, c := range cs {
			rows = append(rows, []string{c.AccountLogin, strconv.Itoa(c.InstallationID)})
		}
		table([]string{"ACCOUNT", "INSTALLATION (ownship github claim <id>)"}, rows)
		return true, nil
	case "claim":
		ids := positional(args)
		if len(ids) == 0 {
			return true, fmt.Errorf("usage: ownship github claim <installation-id>")
		}
		n, err := strconv.Atoi(ids[0])
		if err != nil {
			return true, fmt.Errorf("the installation id is a number (see `ownship github claimable`)")
		}
		if err := client.Post("/github/installations", map[string]any{"installationId": n}, nil); err != nil {
			return true, roleHint(err)
		}
		fmt.Fprintln(stdout, "Installation added to this organization.")
		return true, nil
	case "rm":
		return true, simpleDelete(client, "/github/installations/", args, "GitHub installation")
	}
	return false, nil
}

// accountExtra adds the display name and passkeys to `ownship account`.
func accountExtra(client *api.Client, action string, args []string) (bool, error) {
	if ok, err := accountGrowth(client, action, args); ok {
		return true, err
	}
	switch action {
	case "name":
		name := strings.TrimSpace(strings.Join(positional(args), " "))
		if name == "" {
			return true, fmt.Errorf("usage: ownship account name NEW NAME")
		}
		if err := client.Post(authBase+"/update-user", map[string]any{"name": name}, nil); err != nil {
			return true, err
		}
		fmt.Fprintln(stdout, "Name updated.")
		return true, nil
	case "passkeys":
		if len(args) > 0 && args[0] == "rm" {
			return true, simpleDelete(client, "/account/passkeys/", args[1:], "passkey")
		}
		var ps []struct {
			ID         string  `json:"id"`
			Name       *string `json:"name"`
			DeviceType string  `json:"deviceType"`
			CreatedAt  string  `json:"createdAt"`
		}
		if err := client.Get(authBase+"/passkey/list-user-passkeys", &ps); err != nil {
			return true, err
		}
		rows := make([][]string, 0, len(ps))
		for _, p := range ps {
			rows = append(rows, []string{orDash(strPtr(p.Name)), p.DeviceType, p.CreatedAt, p.ID})
		}
		table([]string{"NAME", "DEVICE", "ADDED", "ID"}, rows)
		fmt.Fprintln(stdout, "\nAdd a passkey from the dashboard (Settings → Security); it needs the browser's WebAuthn.")
		return true, nil
	}
	return false, nil
}
