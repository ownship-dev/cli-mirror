package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/ownship/cli/internal/api"
)

// Default events when `--events` is omitted.
var defaultNotifyEvents = []string{"deploy_failed", "incident_opened", "incident_resolved", "machine_offline"}

// notifyCmd manages email, webhook and ntfy channels; the personal feed is `ownship notifications`.
func notifyCmd(args []string) error {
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
		var chans []api.NotificationChannel
		if err := client.Get("/notifications/channels", &chans); err != nil {
			return err
		}
		rows := make([][]string, 0, len(chans))
		for _, c := range chans {
			rows = append(rows, []string{c.Name, c.Type, c.ID})
		}
		table([]string{"NAME", "TYPE", "ID"}, rows)
		return nil
	case "add":
		if len(args) == 0 || (args[0] != "email" && args[0] != "webhook" && args[0] != "ntfy") {
			return fmt.Errorf("usage: ownship notify add email --name N --email X [--events e1,e2]\n" +
				"       ownship notify add webhook --name N --url X [--secret S] [--events e1,e2]\n" +
				"       ownship notify add ntfy --name N --topic T [--server URL] [--token X] [--events e1,e2]")
		}
		kind := args[0]
		events := defaultNotifyEvents
		if e := flagValue(args, "--events"); e != "" {
			events = strings.Split(e, ",")
		}
		body := map[string]any{"type": kind, "name": flagValue(args, "--name"), "events": events}
		switch kind {
		case "email":
			body["email"] = flagValue(args, "--email")
			if body["name"] == "" || body["email"] == "" {
				return fmt.Errorf("email channel needs --name and --email")
			}
		case "ntfy":
			body["topic"] = flagValue(args, "--topic")
			if s := flagValue(args, "--server"); s != "" {
				body["serverUrl"] = s
			}
			if t := flagValue(args, "--token"); t != "" {
				body["token"] = t
			}
			if body["name"] == "" || body["topic"] == "" {
				return fmt.Errorf("ntfy channel needs --name and --topic")
			}
		default:
			body["url"] = flagValue(args, "--url")
			if s := flagValue(args, "--secret"); s != "" {
				body["secret"] = s
			}
			if body["name"] == "" || body["url"] == "" {
				return fmt.Errorf("webhook channel needs --name and --url")
			}
		}
		if err := client.Post("/notifications/channels", body, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Added %s channel (events: %s).\n", kind, strings.Join(events, ", "))
		return nil
	case "test":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship notify test <id>")
		}
		if err := client.Post("/notifications/channels/"+ids[0]+"/test", nil, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Test notification sent.")
		return nil
	case "rm":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship notify rm <id> [--yes]")
		}
		if !confirm("Delete channel "+ids[0]+"?", hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		if err := client.Delete("/notifications/channels/" + ids[0]); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Deleted.")
		return nil
	default:
		return fmt.Errorf("unknown notify action %q (list | add | test | rm)", action)
	}
}

// uptimeCmd shows the linked project's 24h uptime and recent incidents.
func uptimeCmd() error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	var up api.UptimeResult
	if err := client.Get("/projects/"+projectID+"/uptime", &up); err != nil {
		return err
	}
	if label := api.StateLabel(up.State); label != "" {
		fmt.Fprintf(stdout, "Status:       %s\n", label)
	}
	if up.Uptime24h == nil {
		fmt.Fprintln(stdout, "Uptime (24h): no URL checks yet (needs a public Cloudflare route; the agent's health check is not counted here).")
	} else {
		fmt.Fprintf(stdout, "Uptime (24h): %.1f%%\n", *up.Uptime24h)
	}
	var incidents []api.Incident
	if err := client.Get("/projects/"+projectID+"/incidents", &incidents); err != nil {
		return err
	}
	if len(incidents) == 0 {
		fmt.Fprintln(stdout, "No incidents recorded.")
		return nil
	}
	rows := make([][]string, 0, len(incidents))
	for _, in := range incidents {
		state := "open"
		resolved := "—"
		if in.ResolvedAt != nil {
			state, resolved = "resolved", *in.ResolvedAt
		}
		cause := "—"
		if in.Cause != nil {
			cause = *in.Cause
		}
		rows = append(rows, []string{state, api.IncidentKindLabel(in.Kind), in.OpenedAt, resolved, cause})
	}
	fmt.Fprintln(stdout)
	table([]string{"STATE", "TYPE", "OPENED", "RESOLVED", "CAUSE"}, rows)
	return nil
}

// protectCmd manages HTTP Basic Auth on the linked project's public URL.
func protectCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	base := "/projects/" + projectID + "/basic-auth"
	if len(args) > 0 && args[0] == "off" {
		if err := client.Delete(base); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Password protection removed.")
		return nil
	}
	user := flagValue(args, "--user")
	if user == "" {
		return fmt.Errorf("usage: ownship protect --user U [--password P]  |  ownship protect off")
	}
	pass, err := secretValue(args, "--password", "Password")
	if err != nil {
		return err
	}
	if err := client.Put(base, map[string]any{"user": user, "password": pass}, nil); err != nil {
		return roleHint(err)
	}
	fmt.Fprintln(stdout, "Password protection enabled. Redeploy to apply.")
	return nil
}

// The token prints once on create or rotate; only its hash is stored.
func deployHookCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	action := "show"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
	}
	switch action {
	case "show":
		var p api.Project
		if err := client.Get("/projects/"+projectID, &p); err != nil {
			return err
		}
		if p.DeployHookEnabled {
			fmt.Fprintln(stdout, "A deploy hook is active. The URL is only shown when minted — `regenerate` for a new one.")
		} else {
			fmt.Fprintln(stdout, "No deploy hook. Create one with `ownship deploy-hook create`.")
		}
		return nil
	case "create", "regenerate", "rotate":
		var resp struct {
			Token string `json:"token"`
			URL   string `json:"url"`
		}
		if err := client.Post("/projects/"+projectID+"/deploy-hook", nil, &resp); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Deploy hook URL (shown once — the previous one, if any, is now dead):")
		fmt.Fprintln(stdout, "  "+resp.URL)
		fmt.Fprintln(stdout, "Trigger a deploy with:  curl -X POST "+resp.URL)
		return nil
	case "disable", "revoke":
		if err := client.Delete("/projects/" + projectID + "/deploy-hook"); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Deploy hook revoked.")
		return nil
	default:
		return fmt.Errorf("unknown deploy-hook action %q (show | create | regenerate | disable)", action)
	}
}

// statusPageCmd rotates the public link; `settings set --status-page` toggles the page.
func statusPageCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	if len(args) == 0 || args[0] != "rotate" {
		return fmt.Errorf("usage: ownship status-page rotate  (enable/disable via `ownship settings set --status-page on|off`)")
	}
	var resp struct {
		Slug string `json:"statusPageSlug"`
	}
	if err := client.Post("/projects/"+projectID+"/status-page/rotate", nil, &resp); err != nil {
		return roleHint(err)
	}
	fmt.Fprintf(stdout, "Rotated. New status-page slug: %s (the old link no longer works).\n", resp.Slug)
	return nil
}

type heartbeat struct {
	Enabled         bool    `json:"enabled"`
	IntervalSeconds int     `json:"intervalSeconds"`
	GraceSeconds    int     `json:"graceSeconds"`
	LastAt          *string `json:"lastAt"`
	URL             string  `json:"url"`
}

// heartbeatCmd swaps the default monitoring for pings to a secret URL; the URL prints once.
func heartbeatCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	base := "/projects/" + projectID + "/heartbeat"
	action := "show"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
	}
	var cur heartbeat
	if err := client.Get(base, &cur); err != nil {
		return err
	}
	switch action {
	case "show":
		if !cur.Enabled {
			fmt.Fprintln(stdout, "Default monitoring (health probe + public URL). Switch with `ownship heartbeat on`.")
			return nil
		}
		last := "no ping yet"
		if cur.LastAt != nil {
			last = "last ping " + *cur.LastAt
		}
		fmt.Fprintf(stdout, "Heartbeat: every %dm, grace %dm, %s.\n", cur.IntervalSeconds/60, cur.GraceSeconds/60, last)
		return nil
	case "on", "set":
		body := map[string]any{"enabled": true, "intervalSeconds": cur.IntervalSeconds, "graceSeconds": cur.GraceSeconds}
		for flagName, key := range map[string]string{"--every": "intervalSeconds", "--grace": "graceSeconds"} {
			if v := flagValue(args, flagName); v != "" {
				d, err := time.ParseDuration(v)
				if err != nil {
					return fmt.Errorf("%s takes a duration like 5m or 1h", flagName)
				}
				body[key] = int(d.Seconds())
			}
		}
		var resp heartbeat
		if err := client.Put(base, body, &resp); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Heartbeat on: every %dm, grace %dm. The probes no longer count.\n", resp.IntervalSeconds/60, resp.GraceSeconds/60)
		if resp.URL != "" {
			printHeartbeatURL(resp.URL)
		}
		return nil
	case "off":
		if err := client.Put(base, map[string]any{"enabled": false, "intervalSeconds": cur.IntervalSeconds, "graceSeconds": cur.GraceSeconds}, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Heartbeat off: the default monitoring is back and the URL is dead.")
		return nil
	case "rotate", "regenerate":
		var resp heartbeat
		if err := client.Post(base+"/rotate", nil, &resp); err != nil {
			return roleHint(err)
		}
		printHeartbeatURL(resp.URL)
		return nil
	default:
		return fmt.Errorf("unknown heartbeat action %q (show | on [--every 5m] [--grace 1m] | off | rotate)", action)
	}
}

func printHeartbeatURL(url string) {
	fmt.Fprintln(stdout, "Heartbeat URL (shown once — the previous one, if any, is now dead):")
	fmt.Fprintln(stdout, "  "+url)
	fmt.Fprintln(stdout, "Ping it from the app or a cron:  curl -fsS -m 10 "+url)
}
