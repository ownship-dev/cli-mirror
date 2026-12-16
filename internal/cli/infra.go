package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ownship/cli/internal/api"
)

// logAlertsCmd manages the linked project's runtime-log pattern alerts.
func logAlertsCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	base := "/projects/" + projectID + "/log-alerts"
	action := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "list":
		var rules []struct {
			ID              string  `json:"id"`
			Name            string  `json:"name"`
			Pattern         string  `json:"pattern"`
			IsRegex         bool    `json:"isRegex"`
			CooldownMinutes int     `json:"cooldownMinutes"`
			Enabled         bool    `json:"enabled"`
			LastTriggeredAt *string `json:"lastTriggeredAt"`
		}
		if err := client.Get(base, &rules); err != nil {
			return err
		}
		rows := make([][]string, 0, len(rules))
		for _, r := range rules {
			kind := "substring"
			if r.IsRegex {
				kind = "regex"
			}
			rows = append(rows, []string{r.Name, r.Pattern, kind, fmt.Sprintf("%dm", r.CooldownMinutes), onOffLabel(r.Enabled), r.ID})
		}
		table([]string{"NAME", "PATTERN", "KIND", "COOLDOWN", "ENABLED", "ID"}, rows)
		return nil
	case "add":
		name := flagValue(args, "--name")
		pattern := flagValue(args, "--pattern")
		if name == "" || pattern == "" {
			return fmt.Errorf("usage: ownship log-alerts add --name N --pattern P [--regex] [--cooldown MIN]")
		}
		body := map[string]any{"name": name, "pattern": pattern, "isRegex": hasFlag(args, "--regex")}
		if err := intFlag(args, "--cooldown", "cooldownMinutes", body); err != nil {
			return err
		}
		if err := client.Post(base, body, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Log alert created (applies within a minute).")
		return nil
	case "toggle":
		if len(args) < 2 || (args[1] != "on" && args[1] != "off") {
			return fmt.Errorf("usage: ownship log-alerts toggle <id> on|off")
		}
		if err := client.Patch(base+"/"+args[0], map[string]any{"enabled": args[1] == "on"}); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Updated.")
		return nil
	case "rm":
		if len(args) < 1 {
			return fmt.Errorf("usage: ownship log-alerts rm <id>")
		}
		if err := client.Delete(base + "/" + args[0]); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Removed.")
		return nil
	case "events":
		var events []struct {
			RuleName string `json:"ruleName"`
			Ts       string `json:"ts"`
			Line     string `json:"line"`
		}
		if err := client.Get(base+"/events", &events); err != nil {
			return err
		}
		rows := make([][]string, 0, len(events))
		for _, e := range events {
			line := e.Line
			if len(line) > 100 {
				line = line[:100] + "…"
			}
			rows = append(rows, []string{e.Ts, e.RuleName, line})
		}
		table([]string{"WHEN", "RULE", "LINE"}, rows)
		return nil
	default:
		return fmt.Errorf("unknown log-alerts action %q (list | add | toggle | rm | events)", action)
	}
}

// keychainCmd manages Cloudflare profiles, registries and S3 storage; secrets are write-only.
func keychainCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: ownship keychain cloudflare|registry|storage|tailscale|git|redhat <list|add|rm> …")
	}
	client, err := newClient()
	if err != nil {
		return err
	}
	kind := args[0]
	rest := args[1:]
	action := "list"
	if len(rest) > 0 && !strings.HasPrefix(rest[0], "--") {
		action = rest[0]
		rest = rest[1:]
	}
	switch kind {
	case "cloudflare", "cf":
		return keychainCloudflare(client, action, rest)
	case "registry", "registries":
		return keychainRegistry(client, action, rest)
	case "storage", "s3":
		return keychainStorage(client, action, rest)
	case "tailscale", "ts":
		return keychainTailscale(client, action, rest)
	case "git":
		return keychainGit(client, action, rest)
	case "redhat", "rhel":
		return keychainRedhat(client, action, rest)
	default:
		return fmt.Errorf("unknown keychain kind %q (cloudflare | registry | storage | tailscale | git | redhat)", kind)
	}
}

func keychainCloudflare(client *api.Client, action string, args []string) error {
	switch action {
	case "list":
		var ps []api.CloudflareProfile
		if err := client.Get("/cloudflare/profiles", &ps); err != nil {
			return err
		}
		rows := make([][]string, 0, len(ps))
		for _, p := range ps {
			rows = append(rows, []string{p.Name, p.DefaultDomain, p.AccountID, p.ID})
		}
		table([]string{"NAME", "DEFAULT DOMAIN", "ACCOUNT", "ID"}, rows)
		return nil
	case "add":
		body := map[string]any{
			"name":          flagValue(args, "--name"),
			"defaultDomain": flagValue(args, "--default-domain"),
			"apiToken":      flagValue(args, "--token"),
			"accountId":     flagValue(args, "--account"),
			"zoneId":        flagValue(args, "--zone"),
			"tunnelId":      flagValue(args, "--tunnel"),
		}
		for _, k := range []string{"name", "defaultDomain", "apiToken", "accountId", "zoneId", "tunnelId"} {
			if body[k] == "" {
				return fmt.Errorf("usage: ownship keychain cloudflare add --name N --default-domain D --token T --account A --zone Z --tunnel T")
			}
		}
		if err := client.Post("/cloudflare/profiles", body, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Added Cloudflare profile.")
		return nil
	case "rm":
		return simpleDelete(client, "/cloudflare/profiles/", args, "Cloudflare profile")
	default:
		return fmt.Errorf("unknown action %q (list | add | rm)", action)
	}
}

func keychainRegistry(client *api.Client, action string, args []string) error {
	switch action {
	case "list":
		var rs []api.Registry
		if err := client.Get("/registries", &rs); err != nil {
			return err
		}
		rows := make([][]string, 0, len(rs))
		for _, r := range rs {
			rows = append(rows, []string{r.Name, r.Host, r.Username, r.ID})
		}
		table([]string{"NAME", "HOST", "USERNAME", "ID"}, rows)
		return nil
	case "add":
		body := map[string]any{
			"name":     flagValue(args, "--name"),
			"host":     flagValue(args, "--host"),
			"username": flagValue(args, "--username"),
		}
		for _, k := range []string{"name", "host", "username"} {
			if body[k] == "" {
				return fmt.Errorf("usage: ownship keychain registry add --name N --host ghcr.io --username U [--password P]")
			}
		}
		pw, err := secretValue(args, "--password", "Registry password or token")
		if err != nil {
			return err
		}
		body["password"] = pw
		if err := client.Post("/registries", body, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Added registry credential.")
		return nil
	case "rm":
		return simpleDelete(client, "/registries/", args, "registry credential")
	default:
		return fmt.Errorf("unknown action %q (list | add | rm)", action)
	}
}

func keychainStorage(client *api.Client, action string, args []string) error {
	switch action {
	case "list":
		var ps []api.StorageProfile
		if err := client.Get("/storage", &ps); err != nil {
			return err
		}
		rows := make([][]string, 0, len(ps))
		for _, p := range ps {
			rows = append(rows, []string{p.Name, p.Endpoint, p.Bucket, p.ID})
		}
		table([]string{"NAME", "ENDPOINT", "BUCKET", "ID"}, rows)
		return nil
	case "add":
		body := map[string]any{
			"name":            flagValue(args, "--name"),
			"endpoint":        flagValue(args, "--endpoint"),
			"bucket":          flagValue(args, "--bucket"),
			"accessKeyId":     flagValue(args, "--access-key"),
			"secretAccessKey": flagValue(args, "--secret-key"),
		}
		for _, k := range []string{"name", "endpoint", "bucket", "accessKeyId", "secretAccessKey"} {
			if body[k] == "" {
				return fmt.Errorf("usage: ownship keychain storage add --name N --endpoint URL --bucket B --access-key K --secret-key S [--region R] [--no-path-style]")
			}
		}
		if r := flagValue(args, "--region"); r != "" {
			body["region"] = r
		}
		if hasFlag(args, "--no-path-style") {
			body["forcePathStyle"] = false
		}
		if err := client.Post("/storage", body, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Added storage profile.")
		return nil
	case "rm":
		return simpleDelete(client, "/storage/", args, "storage profile")
	default:
		return fmt.Errorf("unknown action %q (list | add | rm)", action)
	}
}

// alertsCmd manages uptime/resource alert rules on the linked project.
func alertsCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	base := "/projects/" + projectID + "/alerts"
	action := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "list":
		var rules []api.AlertRule
		if err := client.Get(base, &rules); err != nil {
			return err
		}
		rows := make([][]string, 0, len(rules))
		for _, r := range rules {
			rows = append(rows, []string{r.Metric, fmt.Sprintf("%g", r.Threshold),
				fmt.Sprintf("%d min", r.WindowMinutes), onOffLabel(r.Enabled), r.ID})
		}
		table([]string{"METRIC", "THRESHOLD", "WINDOW", "ENABLED", "ID"}, rows)
		return nil
	case "add":
		metric := flagValue(args, "--metric")
		thr := flagValue(args, "--threshold")
		if metric == "" || thr == "" {
			return fmt.Errorf("usage: ownship alerts add --metric cpu|memory|restarts --threshold N [--window MIN]")
		}
		threshold, err := strconv.ParseFloat(thr, 64)
		if err != nil {
			return fmt.Errorf("--threshold must be a number")
		}
		body := map[string]any{"metric": metric, "threshold": threshold}
		if w := flagValue(args, "--window"); w != "" {
			n, err := strconv.Atoi(w)
			if err != nil {
				return fmt.Errorf("--window must be minutes")
			}
			body["windowMinutes"] = n
		}
		if err := client.Post(base, body, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Alert rule created.")
		return nil
	case "toggle":
		ids := positional(args)
		if len(ids) < 2 || (ids[1] != "on" && ids[1] != "off") {
			return fmt.Errorf("usage: ownship alerts toggle <id> on|off")
		}
		if err := client.Patch(base+"/"+ids[0], map[string]any{"enabled": ids[1] == "on"}); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Alert %s.\n", ids[1])
		return nil
	case "rm":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship alerts rm <id> [--yes]")
		}
		if !confirm("Delete alert rule "+ids[0]+"?", hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		if err := client.Delete(base + "/" + ids[0]); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Deleted.")
		return nil
	default:
		return fmt.Errorf("unknown alerts action %q (list | add | toggle | rm)", action)
	}
}

// backupsCmd targets the linked project, or a database with `--db <id>`. Needs an S3 profile.
func backupsCmd(args []string) error {
	client, err := newClient()
	if err != nil {
		return err
	}
	base := ""
	if dbID := flagValue(args, "--db"); dbID != "" {
		base = "/databases/" + dbID
	} else {
		_, projectID, err := linked()
		if err != nil {
			return err
		}
		base = "/projects/" + projectID
	}
	action := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "list":
		var backups []api.Backup
		if err := client.Get(base+"/backups", &backups); err != nil {
			return err
		}
		rows := make([][]string, 0, len(backups))
		for _, b := range backups {
			size := "—"
			if b.SizeBytes != nil {
				size = fmtBytes(*b.SizeBytes)
			}
			rows = append(rows, []string{b.Kind, b.Status, size, b.CreatedAt, b.ID})
		}
		table([]string{"KIND", "STATUS", "SIZE", "CREATED", "ID"}, rows)
		return nil
	case "run":
		profileID, err := resolveStorage(client, flagValue(args, "--storage"))
		if err != nil {
			return err
		}
		if err := client.Post(base+"/backups", map[string]any{"storageProfileId": profileID}, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Backup started.")
		return nil
	case "restore":
		ids := positional(stripFlag(args, "--db"))
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship backups restore <backup-id> [--yes]")
		}
		if !confirm("Restore backup "+ids[0]+"? This overwrites current data.", hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		if err := client.Post("/backups/"+ids[0]+"/restore", nil, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Restore started.")
		return nil
	case "rm":
		ids := positional(stripFlag(args, "--db"))
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship backups rm <backup-id> [--yes]")
		}
		if !confirm("Delete backup "+ids[0]+"?", hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		if err := client.Delete("/backups/" + ids[0]); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Deleted.")
		return nil
	case "policy":
		return backupPolicy(client, base, args)
	default:
		return fmt.Errorf("unknown backups action %q (list | run | restore | rm | policy)", action)
	}
}

func backupPolicy(client *api.Client, base string, args []string) error {
	sub := "show"
	rest := positional(stripFlag(args, "--db"))
	if len(rest) > 0 {
		sub = rest[0]
	}
	switch sub {
	case "show":
		var p api.BackupPolicy
		if err := client.Get(base+"/backup-policy", &p); err != nil {
			return err
		}
		if p.Cron == "" {
			fmt.Fprintln(stdout, "No backup schedule set.")
			return nil
		}
		fmt.Fprintf(stdout, "cron:      %s\nretention: %d\nenabled:   %s\nstorage:   %s\n",
			p.Cron, p.RetentionCount, onOffLabel(p.Enabled), p.StorageProfileID)
		return nil
	case "set":
		profileID, err := resolveStorage(client, flagValue(args, "--storage"))
		if err != nil {
			return err
		}
		cron := flagValue(args, "--cron")
		if cron == "" {
			return fmt.Errorf(`usage: ownship backups policy set --storage S --cron "0 3 * * *" [--retain N] [--off]`)
		}
		body := map[string]any{"storageProfileId": profileID, "cron": cron, "enabled": !hasFlag(args, "--off")}
		if r := flagValue(args, "--retain"); r != "" {
			n, err := strconv.Atoi(r)
			if err != nil {
				return fmt.Errorf("--retain must be a number")
			}
			body["retentionCount"] = n
		}
		if err := client.Put(base+"/backup-policy", body, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Schedule saved.")
		return nil
	case "rm":
		if err := client.Delete(base + "/backup-policy"); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Schedule removed.")
		return nil
	default:
		return fmt.Errorf("unknown policy action %q (show | set | rm)", sub)
	}
}

// resolveCloudflareProfile turns a Cloudflare-profile name or id into its id.
func resolveCloudflareProfile(client *api.Client, needle string) (string, error) {
	var ps []api.CloudflareProfile
	if err := client.Get("/cloudflare/profiles", &ps); err != nil {
		return "", err
	}
	for _, p := range ps {
		if p.ID == needle || strings.EqualFold(p.Name, needle) {
			return p.ID, nil
		}
	}
	return "", fmt.Errorf("no Cloudflare profile matches %q — see `ownship keychain cloudflare`", needle)
}

// resolveStorage turns a storage-profile name or id into its id.
func resolveStorage(client *api.Client, needle string) (string, error) {
	if needle == "" {
		return "", fmt.Errorf("--storage is required (a storage profile name or id from `ownship keychain storage`)")
	}
	var ps []api.StorageProfile
	if err := client.Get("/storage", &ps); err != nil {
		return "", err
	}
	for _, p := range ps {
		if p.ID == needle || strings.EqualFold(p.Name, needle) {
			return p.ID, nil
		}
	}
	return "", fmt.Errorf("no storage profile matches %q — see `ownship keychain storage`", needle)
}

// simpleDelete removes a keychain entry by id positional, with confirmation.
func simpleDelete(client *api.Client, prefix string, args []string, label string) error {
	ids := positional(args)
	if len(ids) == 0 {
		return fmt.Errorf("usage: … rm <id> [--yes]")
	}
	if !confirm("Delete "+label+" "+ids[0]+"?", hasFlag(args, "--yes")) {
		return fmt.Errorf("aborted")
	}
	if err := client.Delete(prefix + ids[0]); err != nil {
		return roleHint(err)
	}
	fmt.Fprintln(stdout, "Deleted.")
	return nil
}

// stripFlag drops a `--flag value` pair so positional() doesn't take the value as an argument.
func stripFlag(args []string, flag string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == flag {
			i++ // skip the value too
			continue
		}
		out = append(out, args[i])
	}
	return out
}
