package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/ownship/cli/internal/api"
	"github.com/ownship/cli/internal/config"
	"github.com/ownship/cli/internal/termsession"
	"golang.org/x/term"
)

// One reader, so consecutive prompts over a pipe don't lose buffered lines.
var stdin = bufio.NewReader(os.Stdin)

// confirm asks before a destructive action; --yes (passed as skip) bypasses it.
func confirm(prompt string, skip bool) bool {
	// The TUI asks with its own modal before running a command.
	if skip || capturing {
		return true
	}
	fmt.Fprintf(stdout, "%s [y/N] ", prompt)
	line, _ := stdin.ReadString('\n')
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes"
}

// secretValue keeps the flag for scripts but prompts by default: argv lands in history and ps.
func secretValue(args []string, flag, prompt string) (string, error) {
	if v := flagValue(args, flag); v != "" {
		return v, nil
	}
	return readSecret(prompt)
}

// readSecret reads without echo on a terminal, or one line when stdin is a pipe.
func readSecret(prompt string) (string, error) {
	if capturing {
		return "", errNoPrompt
	}
	var v string
	if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) {
		fmt.Fprint(os.Stderr, prompt+": ")
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", err
		}
		v = string(b)
	} else {
		line, err := stdin.ReadString('\n')
		if err != nil && line == "" {
			return "", fmt.Errorf("%s: nothing on stdin", strings.ToLower(prompt))
		}
		v = strings.TrimRight(line, "\r\n")
	}
	if v == "" {
		return "", fmt.Errorf("%s is required", strings.ToLower(prompt))
	}
	return v, nil
}

func hasFlag(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

func flagValue(args []string, flag string) string {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
		if v, ok := strings.CutPrefix(a, flag+"="); ok {
			return v
		}
	}
	return ""
}

func positional(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(args[i], "--") {
			if !strings.Contains(args[i], "=") {
				i++ // skip the flag's value
			}
			continue
		}
		out = append(out, args[i])
	}
	return out
}

func table(header []string, rows [][]string) {
	w := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, strings.Join(header, "\t"))
	for _, r := range rows {
		cells := make([]string, len(r))
		for i, c := range r {
			cells[i] = strings.NewReplacer("\t", " ", "\n", " ").Replace(safeText(c))
		}
		fmt.Fprintln(w, strings.Join(cells, "\t"))
	}
	_ = w.Flush()
}

// safeText drops control characters (ESC included) so server-supplied text, some of it written
// by other orgs, can't drive the terminal.
func safeText(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			return r
		}
		return -1
	}, s)
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// resolveProject finds a project by id, slug or name.
func resolveProject(client *api.Client, needle string) (*api.Project, error) {
	var projects []api.Project
	if err := client.Get("/projects", &projects); err != nil {
		return nil, err
	}
	for i, p := range projects {
		if p.ID == needle || p.Slug == needle || p.Name == needle {
			return &projects[i], nil
		}
	}
	return nil, fmt.Errorf("no project matching %q", needle)
}

// resolveMachineArg resolves the first positional arg as a machine name/id.
func resolveMachineArg(client *api.Client, args []string) (*api.Machine, error) {
	names := positional(args)
	if len(names) == 0 {
		return resolveMachine(client, "")
	}
	return resolveMachine(client, names[0])
}

// With one machine, "" matches it.
func resolveMachine(client *api.Client, needle string) (*api.Machine, error) {
	var machines []api.Machine
	if err := client.Get("/machines", &machines); err != nil {
		return nil, err
	}
	if needle == "" {
		if len(machines) == 1 {
			return &machines[0], nil
		}
		return nil, fmt.Errorf("--machine is required (you have %d machines)", len(machines))
	}
	for i, h := range machines {
		if h.ID == needle || h.Name == needle {
			return &machines[i], nil
		}
	}
	return nil, fmt.Errorf("no machine matching %q", needle)
}

func projectsCmd(args []string) error {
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
		var projects []api.Project
		if err := client.Get("/projects", &projects); err != nil {
			return err
		}
		rows := make([][]string, 0, len(projects))
		for _, p := range projects {
			tmpl := p.TemplateName()
			if p.TemplateUpdate != nil {
				tmpl += " (update)"
			}
			rows = append(rows, []string{p.Name, p.Slug, p.BadgeStatus(), p.Ingress,
				fmt.Sprintf("%dMB/%dvCPU", p.MemoryMB, p.Vcpu), orDash(p.RepoFullName), orDash(tmpl)})
		}
		table([]string{"NAME", "SLUG", "STATUS", "INGRESS", "SIZE", "REPO", "TEMPLATE"}, rows)
		return nil
	case "create":
		body, machineName, err := createProjectBody(client, args)
		if err != nil {
			return err
		}
		var created api.Project
		if err := client.Post("/projects", body, &created); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Created %s (%s) on %s. Deploy with: ownship link %s && ownship deploy\n",
			created.Name, created.ID, machineName, created.Slug)
		return nil
	case "delete":
		names := positional(args)
		if len(names) == 0 {
			return fmt.Errorf("usage: ownship projects delete <name-or-id> [--yes]")
		}
		p, err := resolveProject(client, names[0])
		if err != nil {
			return err
		}
		if !confirm(fmt.Sprintf("Delete %s and destroy its workload?", p.Name), hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		if err := client.Delete("/projects/" + p.ID); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Deleted %s.\n", p.Name)
		return nil
	default:
		return fmt.Errorf("unknown projects action %q (list | create | delete)", action)
	}
}

func deploymentsCmd(args []string) error {
	client, err := newClient()
	if err != nil {
		return err
	}
	if len(args) > 0 && args[0] == "diff" {
		if len(args) < 2 {
			return fmt.Errorf("usage: ownship deployments diff <deployment-id>")
		}
		return deploymentDiff(client, args[1])
	}
	path := "/deployments"
	if v := flagValue(args, "--project"); v != "" {
		p, err := resolveProject(client, v)
		if err != nil {
			return err
		}
		path += "?projectId=" + p.ID
	}
	var deployments []api.Deployment
	if err := client.Get(path, &deployments); err != nil {
		return err
	}
	rows := make([][]string, 0, len(deployments))
	for _, d := range deployments {
		sha := d.CommitSha
		if len(sha) > 7 {
			sha = sha[:7]
		}
		rows = append(rows, []string{"#" + strconv.Itoa(d.Number), d.Status, d.Trigger, orDash(sha), d.CreatedAt, d.ID})
	}
	table([]string{"N", "STATUS", "TRIGGER", "COMMIT", "CREATED", "ID"}, rows)
	return nil
}

func deploymentDiff(client *api.Client, id string) error {
	var diff struct {
		Available    bool    `json:"available"`
		Reason       *string `json:"reason"`
		TotalCommits int     `json:"totalCommits"`
		HTMLURL      *string `json:"htmlUrl"`
		Commits      []struct {
			Sha     string `json:"sha"`
			Message string `json:"message"`
			Author  string `json:"author"`
			Date    string `json:"date"`
		} `json:"commits"`
	}
	if err := client.Get("/deployments/"+id+"/diff", &diff); err != nil {
		return err
	}
	if !diff.Available {
		reason := "not available"
		if diff.Reason != nil {
			reason = *diff.Reason
		}
		fmt.Fprintln(stdout, "No diff: "+reason)
		return nil
	}
	if len(diff.Commits) == 0 {
		fmt.Fprintln(stdout, "No new commits — same source as the previous deploy.")
		return nil
	}
	rows := make([][]string, 0, len(diff.Commits))
	for _, c := range diff.Commits {
		sha := c.Sha
		if len(sha) > 7 {
			sha = sha[:7]
		}
		rows = append(rows, []string{sha, c.Message, c.Author, c.Date})
	}
	table([]string{"COMMIT", "MESSAGE", "AUTHOR", "DATE"}, rows)
	if diff.HTMLURL != nil {
		fmt.Fprintln(stdout, "\n"+*diff.HTMLURL)
	}
	return nil
}

func rollbackCmd(args []string) error {
	ids := positional(args)
	if len(ids) == 0 {
		return fmt.Errorf("usage: ownship rollback <deployment-id> [--yes]")
	}
	client, err := newClient()
	if err != nil {
		return err
	}
	if !confirm("Roll back to deployment "+ids[0]+"?", hasFlag(args, "--yes")) {
		return fmt.Errorf("aborted")
	}
	var d api.Deployment
	if err := client.Post("/deployments/"+ids[0]+"/rollback", nil, &d); err != nil {
		return roleHint(err)
	}
	fmt.Fprintf(stdout, "Rollback queued as deployment %s. Streaming logs…\n", d.ID)
	return client.Stream("/deployments/"+d.ID+"/logs/stream", printLine)
}

func databasesCmd(args []string) error {
	client, err := newClient()
	if err != nil {
		return err
	}
	action := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	if ok, err := databasesExtra(client, action, args); ok {
		return err
	}
	switch action {
	case "list":
		var services []api.ManagedService
		if err := client.Get("/databases", &services); err != nil {
			return err
		}
		rows := make([][]string, 0, len(services))
		for _, s := range services {
			rows = append(rows, []string{s.Name, s.Type, orDash(s.Version), s.Status, strconv.Itoa(s.Port), s.ID})
		}
		table([]string{"NAME", "ENGINE", "VERSION", "STATUS", "PORT", "ID"}, rows)
		return nil
	case "create":
		name := flagValue(args, "--name")
		engine := flagValue(args, "--type")
		if name == "" || engine == "" {
			return fmt.Errorf("usage: ownship databases create --name NAME --type postgres|redis|mysql|mongo [--machine NAME] [--size GB] [--net-bridge BRIDGE] [--net-mode MODE] [--net-ip IP] [--net-cidr CIDR] [--net-gateway GW] [--net-dns-primary IP] [--net-dns-secondary IP]")
		}
		machine, err := resolveMachine(client, flagValue(args, "--machine"))
		if err != nil {
			return err
		}
		body := map[string]any{"name": name, "type": engine, "machineId": machine.ID}
		if v := flagValue(args, "--size"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("--size must be a number (GB)")
			}
			body["sizeGb"] = n
		}
		if err := databaseCreateFlags(args, body); err != nil {
			return err
		}
		parseNetworkFlags(args, body)
		var created api.ManagedService
		if err := client.Post("/databases", body, &created); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Provisioning %s (%s) on %s…\n", created.Name, created.Type, machine.Name)
		return nil
	case "delete":
		names := positional(args)
		if len(names) == 0 {
			return fmt.Errorf("usage: ownship databases delete <id> [--yes]")
		}
		if !confirm("Delete database "+names[0]+" and its data?", hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		if err := client.Delete("/databases/" + names[0]); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Deleted.")
		return nil
	case "shell", "console":
		names := positional(args)
		if len(names) == 0 {
			return fmt.Errorf("usage: ownship databases shell <id>")
		}
		creds, err := config.LoadCredentials()
		if err != nil {
			return err
		}
		return termsession.RunService(client, creds.API, names[0])
	case "url":
		names := positional(args)
		if len(names) == 0 {
			return fmt.Errorf("usage: ownship databases url <id>")
		}
		var resp struct {
			URL *string `json:"url"`
		}
		if err := client.Post("/databases/"+names[0]+"/connection", nil, &resp); err != nil {
			return roleHint(err)
		}
		if resp.URL == nil {
			return fmt.Errorf("connection URL not ready yet")
		}
		fmt.Fprintln(stdout, *resp.URL)
		return nil
	case "links":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship databases links <db-id>")
		}
		var links []api.ServiceLink
		if err := client.Get("/databases/"+ids[0]+"/links", &links); err != nil {
			return err
		}
		rows := make([][]string, 0, len(links))
		for _, l := range links {
			rows = append(rows, []string{l.ProjectName, l.EnvKey, l.ProjectID})
		}
		table([]string{"PROJECT", "ENV KEY", "PROJECT ID"}, rows)
		return nil
	case "link":
		ids := positional(args)
		if len(ids) == 0 || flagValue(args, "--project") == "" {
			return fmt.Errorf("usage: ownship databases link <db-id> --project NAME [--key ENV_KEY]")
		}
		project, err := resolveProject(client, flagValue(args, "--project"))
		if err != nil {
			return err
		}
		body := map[string]any{"projectId": project.ID}
		if k := flagValue(args, "--key"); k != "" {
			body["envKey"] = k
		}
		if err := client.Post("/databases/"+ids[0]+"/links", body, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Linked to %s. The connection URL is injected on its next deploy.\n", project.Name)
		return nil
	case "unlink":
		ids := positional(args)
		if len(ids) == 0 || flagValue(args, "--project") == "" {
			return fmt.Errorf("usage: ownship databases unlink <db-id> --project NAME")
		}
		project, err := resolveProject(client, flagValue(args, "--project"))
		if err != nil {
			return err
		}
		if err := client.Delete("/databases/" + ids[0] + "/links/" + project.ID); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Unlinked from %s.\n", project.Name)
		return nil
	default:
		return fmt.Errorf("unknown databases action %q (list | create | delete | url | links | link | unlink)", action)
	}
}

func volumesCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	base := "/projects/" + projectID + "/volumes"
	action := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "list":
		var volumes []api.Volume
		if err := client.Get(base, &volumes); err != nil {
			return err
		}
		rows := make([][]string, 0, len(volumes))
		for _, v := range volumes {
			rows = append(rows, []string{v.Name, v.MountPath, strconv.Itoa(v.SizeGB) + "GB", v.ID})
		}
		table([]string{"NAME", "MOUNT", "SIZE", "ID"}, rows)
		return nil
	case "add":
		name := flagValue(args, "--name")
		mount := flagValue(args, "--mount")
		if name == "" || mount == "" {
			return fmt.Errorf("usage: ownship volumes add --name NAME --mount /path [--size GB]")
		}
		body := map[string]any{"name": name, "mountPath": mount}
		if v := flagValue(args, "--size"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("--size must be a number (GB)")
			}
			body["sizeGb"] = n
		}
		if err := client.Post(base, body, nil); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Volume added. Redeploy to attach it.")
		return nil
	case "rm":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship volumes rm <id> [--yes]")
		}
		if !confirm("Remove volume "+ids[0]+"? Its data is deleted on the next deploy.", hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		if err := client.Delete(base + "/" + ids[0]); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Removed.")
		return nil
	case "browse":
		return volumeBrowse(client, projectID, args)
	case "download":
		return volumeDownload(client, projectID, args)
	default:
		return fmt.Errorf("unknown volumes action %q (list | add | rm | browse | download)", action)
	}
}

func domainsCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	base := "/projects/" + projectID + "/domains"
	action := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "list":
		var domains []api.Domain
		if err := client.Get(base, &domains); err != nil {
			return err
		}
		rows := make([][]string, 0, len(domains))
		for _, d := range domains {
			rows = append(rows, []string{d.Hostname, d.Status, d.ID})
		}
		table([]string{"HOSTNAME", "STATUS", "ID"}, rows)
		return nil
	case "add":
		hosts := positional(args)
		if len(hosts) == 0 {
			return fmt.Errorf("usage: ownship domains add <hostname>")
		}
		if err := client.Post(base, map[string]any{"hostname": hosts[0]}, nil); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Added %s. Redeploy to route it.\n", hosts[0])
		return nil
	case "rm":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship domains rm <id> [--yes]")
		}
		if !confirm("Remove domain "+ids[0]+"?", hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		if err := client.Delete(base + "/" + ids[0]); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Removed.")
		return nil
	default:
		return fmt.Errorf("unknown domains action %q (list | add | rm)", action)
	}
}

func cronCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	base := "/projects/" + projectID
	action := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "list":
		var crons []api.Cron
		if err := client.Get(base+"/crons", &crons); err != nil {
			return err
		}
		rows := make([][]string, 0, len(crons))
		for _, c := range crons {
			enabled := "yes"
			if !c.Enabled {
				enabled = "no"
			}
			rows = append(rows, []string{c.Name, c.Schedule, c.Command, enabled, c.ID})
		}
		table([]string{"NAME", "SCHEDULE", "COMMAND", "ENABLED", "ID"}, rows)
		return nil
	case "add":
		name := flagValue(args, "--name")
		schedule := flagValue(args, "--schedule")
		command := flagValue(args, "--command")
		if name == "" || schedule == "" || command == "" {
			return fmt.Errorf(`usage: ownship cron add --name NAME --schedule "*/5 * * * *" --command "CMD"`)
		}
		body := map[string]any{"name": name, "schedule": schedule, "command": command}
		if err := client.Post(base+"/crons", body, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Cron added.")
		return nil
	case "toggle":
		ids := positional(args)
		if len(ids) < 2 || (ids[1] != "on" && ids[1] != "off") {
			return fmt.Errorf("usage: ownship cron toggle <id> on|off")
		}
		if err := client.Patch(base+"/crons/"+ids[0], map[string]any{"enabled": ids[1] == "on"}); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Cron %s.\n", ids[1])
		return nil
	case "rm":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship cron rm <id> [--yes]")
		}
		if !confirm("Remove cron "+ids[0]+"?", hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		if err := client.Delete(base + "/crons/" + ids[0]); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Removed.")
		return nil
	case "run":
		rest := positional(args)
		if len(rest) == 0 {
			return fmt.Errorf(`usage: ownship cron run <cron-id> | ownship cron run -- "CMD"`)
		}
		var runErr error
		if len(rest) == 1 && !strings.Contains(rest[0], " ") && len(rest[0]) == 36 {
			runErr = client.Post(base+"/crons/"+rest[0]+"/run", map[string]any{"command": ""}, nil)
		} else {
			runErr = client.Post(base+"/run", map[string]any{"command": strings.Join(rest, " ")}, nil)
		}
		if runErr != nil {
			return roleHint(runErr)
		}
		fmt.Fprintln(stdout, "Command queued — see results with: ownship cron runs")
		return nil
	case "runs":
		var runs []api.CommandRun
		if err := client.Get(base+"/command-runs", &runs); err != nil {
			return err
		}
		rows := make([][]string, 0, len(runs))
		for _, r := range runs {
			exit := "—"
			if r.ExitCode != nil {
				exit = strconv.Itoa(*r.ExitCode)
			}
			rows = append(rows, []string{r.Command, r.Status, exit, r.StartedAt})
		}
		table([]string{"COMMAND", "STATUS", "EXIT", "STARTED"}, rows)
		return nil
	default:
		return fmt.Errorf("unknown cron action %q (list | add | rm | run | runs)", action)
	}
}

func templatesCmd(args []string) error {
	client, err := newClient()
	if err != nil {
		return err
	}
	action := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	if action == "community" {
		return communityTemplatesCmd(client, args)
	}
	switch action {
	case "list":
		var templates []api.Template
		if err := client.Get("/templates", &templates); err != nil {
			return err
		}
		rows := make([][]string, 0, len(templates))
		for _, t := range templates {
			rows = append(rows, []string{t.ID, t.Category, t.Description})
		}
		table([]string{"ID", "CATEGORY", "DESCRIPTION"}, rows)
		return nil
	case "install":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship templates install <template-id> [--name NAME] [--machine NAME] [--net-bridge BRIDGE] [--net-mode MODE] [--net-ip IP] [--net-cidr CIDR] [--net-gateway GW] [--net-dns-primary IP] [--net-dns-secondary IP]")
		}
		machine, err := resolveMachine(client, flagValue(args, "--machine"))
		if err != nil {
			return err
		}
		name := flagValue(args, "--name")
		if name == "" {
			name = ids[0]
		}
		var resp struct {
			ProjectID string `json:"projectId"`
			Deploying bool   `json:"deploying"`
		}
		body := map[string]any{"templateId": ids[0], "name": name, "machineId": machine.ID}
		if v := flagValue(args, "--base-os"); v != "" {
			body["baseOs"] = v
		}
		parseNetworkFlags(args, body)
		if err := client.Post("/templates/instantiate", body, &resp); err != nil {
			return err
		}
		if resp.Deploying {
			fmt.Fprintf(stdout, "Deploying %s… follow with: ownship link %s && ownship logs\n", name, resp.ProjectID)
		} else {
			fmt.Fprintf(stdout, "Created %s — deploy once its database is ready.\n", name)
		}
		return nil
	default:
		return fmt.Errorf("unknown templates action %q (list | install)", action)
	}
}

func notificationsCmd(args []string) error {
	client, err := newClient()
	if err != nil {
		return err
	}
	if hasFlag(args, "--follow") {
		return followNotifications(client)
	}
	if hasFlag(args, "--read") {
		if err := client.Post("/notifications/feed/read", nil, nil); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "All notifications marked read.")
		return nil
	}
	if hasFlag(args, "--clear") {
		// --clear <id> clears one; bare --clear clears the whole feed.
		if id := flagValue(args, "--clear"); id != "" {
			if err := client.Delete("/notifications/feed/" + id); err != nil {
				return err
			}
			fmt.Fprintln(stdout, "Notification cleared.")
			return nil
		}
		if err := client.Delete("/notifications/feed"); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "All notifications cleared.")
		return nil
	}
	var feed struct {
		Items []api.Notification `json:"items"`
	}
	if err := client.Get("/notifications/feed", &feed); err != nil {
		return err
	}
	rows := make([][]string, 0, len(feed.Items))
	for _, n := range feed.Items {
		read := ""
		if n.ReadAt == "" {
			read = "●"
		}
		rows = append(rows, []string{read, n.Title, orDash(n.Body), n.CreatedAt})
	}
	table([]string{"", "TITLE", "BODY", "AT"}, rows)
	return nil
}

func auditCmd(args []string) error {
	client, err := newClient()
	if err != nil {
		return err
	}
	if len(args) > 0 {
		if ok, err := auditExtra(client, args[0]); ok {
			return err
		}
	}
	var entries []api.AuditEntry
	if err := client.Get("/audit-log"+auditQuery(args), &entries); err != nil {
		return err
	}
	rows := make([][]string, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, []string{e.CreatedAt, orDash(e.ActorName), e.ActorType, e.Action, orDash(e.IP)})
	}
	table([]string{"AT", "ACTOR", "VIA", "ACTION", "IP"}, rows)
	return nil
}

func previewsCmd() error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	var previews []api.Preview
	if err := client.Get("/projects/"+projectID+"/previews", &previews); err != nil {
		return err
	}
	rows := make([][]string, 0, len(previews))
	for _, p := range previews {
		rows = append(rows, []string{"#" + strconv.Itoa(p.PrNumber), p.Branch, p.Status, orDash(p.URL)})
	}
	table([]string{"PR", "BRANCH", "STATUS", "URL"}, rows)
	return nil
}

func sleepWakeCmd(action string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	if err := client.Post("/projects/"+projectID+"/"+action, nil, nil); err != nil {
		return err
	}
	if action == "sleep" {
		fmt.Fprintln(stdout, "Sleeping…")
	} else {
		fmt.Fprintln(stdout, "Waking…")
	}
	return nil
}

// roleHint points 403s at the missing permission rather than a fixed role.
func roleHint(err error) error {
	var apiErr *api.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == 403 {
		return fmt.Errorf("%w\n(your roles lack the permission named above — see `ownship permissions --mine`; log in again if you were just given it)", err)
	}
	return err
}

func parseNetworkFlags(args []string, body map[string]any) {
	if nc := api.BuildNetworkBody(
		flagValue(args, "--net-bridge"),
		flagValue(args, "--net-mode"),
		flagValue(args, "--net-ip"),
		flagValue(args, "--net-cidr"),
		flagValue(args, "--net-gateway"),
		flagValue(args, "--net-dns-primary"),
		flagValue(args, "--net-dns-secondary"),
	); nc != nil {
		body["network"] = nc
	}
}
