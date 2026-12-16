package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"strings"
	"time"

	"github.com/ownship/cli/internal/api"
)

const webParityUsage = `
  ownship template [show] | update [--yes] | credentials | setup done
                                             the linked project's template: updates, first login, manual setup
  ownship presence                           who in the org is online, away or offline
  ownship audit stats | facets               the last 14 days at a glance; the routes and actors to filter by
  ownship account referral | emails [on|off] | getting-started [dismiss]`

// templateCmd is the dashboard's template banner, credentials card and setup guide.
func templateCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	action := "show"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action, args = args[0], args[1:]
	}
	var p api.Project
	if err := client.Get("/projects/"+projectID, &p); err != nil {
		return err
	}
	if p.Template == nil {
		return fmt.Errorf("%s wasn't created from a template", safeText(p.Name))
	}
	switch action {
	case "show":
		printTemplate(p)
		return nil
	case "update":
		if p.TemplateUpdate == nil {
			fmt.Fprintln(stdout, "Already on the template's latest version.")
			return nil
		}
		printChanges(p.TemplateUpdate.Changes)
		if !confirm("Apply the update and redeploy?", hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		var res struct {
			Deployment *api.Deployment `json:"deployment"`
		}
		if err := client.Post("/projects/"+projectID+"/template/update", nil, &res); err != nil {
			return roleHint(err)
		}
		if res.Deployment == nil {
			fmt.Fprintln(stdout, "Updated. The new database is being created; deploy once it is ready.")
			return nil
		}
		fmt.Fprintf(stdout, "Updated - redeploying (#%d). Follow it with `ownship logs`.\n", res.Deployment.Number)
		return nil
	case "credentials":
		// Session-only on the api, since it reveals a decrypted env value.
		sc, _, err := sessionClient()
		if err != nil {
			return err
		}
		var c *api.ProjectCredentials
		if err := sc.Post("/projects/"+projectID+"/credentials", nil, &c); err != nil {
			return roleHint(err)
		}
		printCredentials(c)
		return nil
	case "setup":
		if len(args) == 0 || args[0] != "done" {
			return fmt.Errorf("usage: ownship template setup done")
		}
		if !p.SetupPending {
			fmt.Fprintln(stdout, "No manual setup step is open.")
			return nil
		}
		if err := client.Post("/projects/"+projectID+"/setup/complete", nil, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Setup confirmed; health checks are back on.")
		return nil
	}
	return fmt.Errorf("unknown template action %q (show | update | credentials | setup done)", action)
}

func printTemplate(p api.Project) {
	fmt.Fprintf(stdout, "Template  %s (%s)\n", safeText(p.Template.Name), p.Template.Source)
	if p.TemplateUpdate != nil {
		fmt.Fprintln(stdout, "\nUpdate available. Updating changes:")
		printChanges(p.TemplateUpdate.Changes)
		fmt.Fprintln(stdout, "Apply it with `ownship template update`.")
	} else {
		fmt.Fprintln(stdout, "Version   latest")
	}
	if p.CredentialsKind != nil {
		fmt.Fprintln(stdout, "\nFirst login: `ownship template credentials` shows it.")
	}
	if p.Setup != nil && p.SetupPending {
		s := p.Setup
		fmt.Fprintf(stdout, "\nSetup: %s\n", safeText(s.Title))
		for i, step := range s.Steps {
			fmt.Fprintf(stdout, "  %d. %s\n", i+1, safeText(step))
		}
		if s.Warning != "" {
			fmt.Fprintln(stdout, "  "+safeText(s.Warning))
		}
		fmt.Fprintln(stdout, "Health checks wait until you run `ownship template setup done`.")
	}
}

func printChanges(changes []api.TemplateChange) {
	for _, c := range changes {
		fmt.Fprintln(stdout, "  • "+safeText(c.Describe()))
	}
	fmt.Fprintln(stdout, "Settings and env values you changed yourself stay as they are, and nothing is removed.")
}

func printCredentials(c *api.ProjectCredentials) {
	if c == nil {
		fmt.Fprintln(stdout, "This template has no first login to show.")
		return
	}
	if c.Kind == "first-visit" {
		fmt.Fprintln(stdout, "The app asks you to create the first account on your first visit.")
	}
	if c.Username != nil {
		fmt.Fprintf(stdout, "Username  %s\n", safeText(*c.Username))
	}
	if c.Password != nil {
		fmt.Fprintf(stdout, "%-9s %s\n", safeText(c.Label), safeText(*c.Password))
	}
	if c.Note != nil {
		fmt.Fprintln(stdout, safeText(strings.ReplaceAll(*c.Note, "`", "")))
	}
}

type presenceRow struct {
	UserID       string  `json:"userId"`
	Name         string  `json:"name"`
	Role         string  `json:"role"`
	Status       string  `json:"status"`
	LastSeenAt   *string `json:"lastSeenAt"`
	LastActiveAt *string `json:"lastActiveAt"`
}

var presenceOrder = map[string]int{"online": 0, "away": 1, "offline": 2}

func presenceCmd() error {
	client, err := newClient()
	if err != nil {
		return err
	}
	var rows []presenceRow
	if err := client.Get("/presence", &rows); err != nil {
		return err
	}
	sort.SliceStable(rows, func(i, j int) bool { return presenceOrder[rows[i].Status] < presenceOrder[rows[j].Status] })
	out := make([][]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, []string{presenceDot(r.Status) + " " + r.Status, r.Name, orDash(r.Role), lastSeen(r)})
	}
	table([]string{"STATUS", "NAME", "ROLE", "LAST SEEN"}, out)
	return nil
}

func presenceDot(status string) string {
	switch status {
	case "online":
		return "●"
	case "away":
		return "◐"
	}
	return "○"
}

func lastSeen(r presenceRow) string {
	if r.Status == "online" {
		return "now"
	}
	if r.LastSeenAt == nil {
		return "never"
	}
	t, err := time.Parse(time.RFC3339, *r.LastSeenAt)
	if err != nil {
		return *r.LastSeenAt
	}
	return ago(time.Since(t))
}

func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	return fmt.Sprintf("%dd ago", int(d.Hours()/24))
}

// followNotifications prints the feed's live pushes until interrupted.
func followNotifications(client *api.Client) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	fmt.Fprintln(stdout, "Waiting for notifications (Ctrl-C to stop)…")
	return client.Events(ctx, "/notifications/feed/stream", func(data []byte) {
		var n api.Notification
		if json.Unmarshal(data, &n) != nil || n.Title == "" {
			return
		}
		line := time.Now().Format("15:04:05") + "  " + safeText(n.Title)
		if n.Body != "" {
			line += " - " + safeText(n.Body)
		}
		fmt.Fprintln(stdout, line)
	})
}

type machineUsage struct {
	Projects []struct {
		ProjectID     string  `json:"projectId"`
		CPUPct        float64 `json:"cpuPct"`
		MemBytes      int64   `json:"memBytes"`
		MemLimitBytes int64   `json:"memLimitBytes"`
	} `json:"projects"`
	History []struct {
		CPUPct   float64 `json:"cpuPct"`
		MemBytes int64   `json:"memBytes"`
	} `json:"history"`
}

// machineUsageCmd is the machine overview's live load: the latest sample of each project, summed.
func machineUsageCmd(client *api.Client, h *api.Machine, _ []string) error {
	var u machineUsage
	if err := client.Get("/machines/"+h.ID+"/usage", &u); err != nil {
		return err
	}
	if len(u.Projects) == 0 {
		fmt.Fprintln(stdout, "No live samples from this machine's projects in the last few minutes.")
		return nil
	}
	// Names are a nicety; staff viewing another org's machine can't list its projects.
	var projects []api.Project
	_ = client.Get("/projects", &projects)
	names := map[string]string{}
	for _, p := range projects {
		names[p.ID] = p.Name
	}
	var cpu float64
	var mem int64
	rows := make([][]string, 0, len(u.Projects))
	for _, p := range u.Projects {
		cpu += p.CPUPct
		mem += p.MemBytes
		name := names[p.ProjectID]
		if name == "" {
			name = p.ProjectID
		}
		rows = append(rows, []string{name, fmt.Sprintf("%.1f%%", p.CPUPct),
			fmtBytes(p.MemBytes) + " / " + fmtBytes(p.MemLimitBytes)})
	}
	table([]string{"PROJECT", "CPU", "MEMORY"}, rows)
	fmt.Fprintf(stdout, "\nNow   %.1f%% CPU, %s memory\n", cpu, fmtBytes(mem))
	var peakCPU float64
	var peakMem int64
	for _, s := range u.History {
		peakCPU = max(peakCPU, s.CPUPct)
		peakMem = max(peakMem, s.MemBytes)
	}
	if len(u.History) > 0 {
		fmt.Fprintf(stdout, "24h   peak %.1f%% CPU, %s memory\n", peakCPU, fmtBytes(peakMem))
	}
	return nil
}

func auditExtra(client *api.Client, action string) (bool, error) {
	switch action {
	case "stats":
		var s struct {
			Days []struct {
				Date  string `json:"date"`
				Count int    `json:"count"`
			} `json:"days"`
			Actors []struct {
				Name      *string `json:"name"`
				ActorType string  `json:"actorType"`
				Count     int     `json:"count"`
			} `json:"actors"`
			Kinds map[string]int `json:"kinds"`
		}
		if err := client.Get("/audit-log/stats", &s); err != nil {
			return true, err
		}
		peak := 1
		for _, d := range s.Days {
			peak = max(peak, d.Count)
		}
		fmt.Fprintln(stdout, "Last 14 days")
		for _, d := range s.Days {
			fmt.Fprintf(stdout, "  %s  %-30s %d\n", d.Date, strings.Repeat("▇", max(1, d.Count*30/peak)), d.Count)
		}
		rows := make([][]string, 0, len(s.Actors))
		for _, a := range s.Actors {
			rows = append(rows, []string{orDash(strPtr(a.Name)), a.ActorType, fmt.Sprint(a.Count)})
		}
		fmt.Fprintln(stdout)
		table([]string{"TOP ACTOR", "TYPE", "ENTRIES"}, rows)
		kinds := make([]string, 0, len(s.Kinds))
		for k, n := range s.Kinds {
			kinds = append(kinds, fmt.Sprintf("%s %d", k, n))
		}
		sort.Strings(kinds)
		fmt.Fprintln(stdout, "\nKinds  "+strings.Join(kinds, " · "))
		return true, nil
	case "facets":
		var f struct {
			Routes []string `json:"routes"`
			Actors []struct {
				UserID    *string `json:"userId"`
				ActorType string  `json:"actorType"`
				Name      *string `json:"name"`
			} `json:"actors"`
		}
		if err := client.Get("/audit-log/facets", &f); err != nil {
			return true, err
		}
		fmt.Fprintln(stdout, "Routes (--route)")
		for _, r := range f.Routes {
			fmt.Fprintln(stdout, "  "+safeText(r))
		}
		rows := make([][]string, 0, len(f.Actors))
		for _, a := range f.Actors {
			rows = append(rows, []string{orDash(strPtr(a.Name)), a.ActorType, orDash(strPtr(a.UserID))})
		}
		fmt.Fprintln(stdout)
		table([]string{"ACTOR", "TYPE (--actor-type)", "USER ID"}, rows)
		return true, nil
	}
	return false, nil
}

// accountGrowth adds referrals, email preferences and the getting-started checklist.
func accountGrowth(client *api.Client, action string, args []string) (bool, error) {
	switch action {
	case "referral":
		var r struct {
			URL       string `json:"url"`
			SignedUp  int    `json:"signedUp"`
			Converted int    `json:"converted"`
			Rewarded  int    `json:"rewarded"`
		}
		if err := client.Get("/account/referral", &r); err != nil {
			return true, err
		}
		fmt.Fprintf(stdout, "Your link  %s\n\n", r.URL)
		fmt.Fprintln(stdout, "When someone signs up through it and their organization starts a paid plan, you both get a month of Skipper.")
		fmt.Fprintf(stdout, "Signed up %d · became customers %d · rewards earned %d\n", r.SignedUp, r.Converted, r.Rewarded)
		return true, nil
	case "emails":
		var p struct {
			ProductTips bool `json:"productTips"`
		}
		if len(args) > 0 {
			if args[0] != "on" && args[0] != "off" {
				return true, fmt.Errorf("usage: ownship account emails [on|off]")
			}
			if err := client.Put("/account/email-preferences", map[string]any{"productTips": args[0] == "on"}, &p); err != nil {
				return true, err
			}
		} else if err := client.Get("/account/email-preferences", &p); err != nil {
			return true, err
		}
		fmt.Fprintf(stdout, "Product tips and onboarding emails: %s\n", onOffWord(p.ProductTips))
		fmt.Fprintln(stdout, "Account and security emails are always sent.")
		return true, nil
	case "getting-started":
		if len(args) > 0 && args[0] == "dismiss" {
			if err := client.Post("/account/getting-started/dismiss", nil, nil); err != nil {
				return true, err
			}
			fmt.Fprintln(stdout, "Checklist hidden.")
			return true, nil
		}
		var g struct {
			Machine   bool `json:"machine"`
			Project   bool `json:"project"`
			Deploy    bool `json:"deploy"`
			Invite    bool `json:"invite"`
			Dismissed bool `json:"dismissed"`
		}
		if err := client.Get("/account/getting-started", &g); err != nil {
			return true, err
		}
		steps := []struct {
			done bool
			text string
		}{
			{g.Machine, "Pair a machine            ownship machine add"},
			{g.Project, "Create a project          ownship projects create"},
			{g.Deploy, "Ship your first deploy    ownship deploy"},
			{g.Invite, "Invite a teammate         ownship team invite --email E"},
		}
		for _, s := range steps {
			mark := "○"
			if s.done {
				mark = "●"
			}
			fmt.Fprintln(stdout, mark+" "+s.text)
		}
		if g.Dismissed {
			fmt.Fprintln(stdout, "\n(hidden on the dashboard)")
		}
		return true, nil
	}
	return false, nil
}

func onOffWord(b bool) string {
	if b {
		return "on"
	}
	return "off"
}
