package cli

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/ownship/cli/internal/api"
)

// stagesCmd manages linked environments: create, list, rm and promote.
func stagesCmd(args []string) error {
	client, projectID, err := linked()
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
		var payload struct {
			Parent *struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"parent"`
			Environments []struct {
				ID               string  `json:"id"`
				Name             string  `json:"name"`
				Slug             string  `json:"slug"`
				Status           string  `json:"status"`
				DefaultBranch    string  `json:"defaultBranch"`
				EnvironmentLabel *string `json:"environmentLabel"`
			} `json:"environments"`
		}
		if err := client.Get("/projects/"+projectID+"/environments", &payload); err != nil {
			return err
		}
		if payload.Parent != nil {
			fmt.Fprintf(stdout, "This project is an environment of %q — promote with `ownship stages promote`.\n\n", payload.Parent.Name)
		}
		rows := make([][]string, 0, len(payload.Environments))
		for _, e := range payload.Environments {
			label := ""
			if e.EnvironmentLabel != nil {
				label = *e.EnvironmentLabel
			}
			rows = append(rows, []string{label, e.Name, e.Status, e.Slug, e.ID})
		}
		table([]string{"LABEL", "NAME", "STATUS", "SLUG", "ID"}, rows)
		return nil
	case "create":
		label := flagValue(args, "--label")
		if label == "" {
			return fmt.Errorf("usage: ownship stages create --label staging [--branch B]")
		}
		body := map[string]any{"label": label}
		if b := flagValue(args, "--branch"); b != "" {
			body["branch"] = b
		}
		var created struct {
			Name string `json:"name"`
			Slug string `json:"slug"`
		}
		if err := client.Post("/projects/"+projectID+"/environments", body, &created); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Environment %q created (%s). Link a directory with `ownship link %s` to work on it.\n", created.Name, created.Slug, created.Slug)
		return nil
	case "promote":
		var d api.Deployment
		if err := client.Post("/projects/"+projectID+"/promote", nil, &d); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Promote queued as deployment #%d on the parent project.\n", d.Number)
		return nil
	case "rm":
		if len(args) < 1 {
			return fmt.Errorf("usage: ownship stages rm <stage-project-id> [--yes]  (deletes the stage project)")
		}
		if !confirm("Delete this environment (its workload is destroyed)?", hasFlag(args, "--yes")) {
			return nil
		}
		if err := client.Delete("/projects/" + args[0]); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Environment deleted.")
		return nil
	default:
		return fmt.Errorf("unknown stages action %q (list | create | promote | rm)", action)
	}
}

// linksCmd injects another same-machine project's address as an env var.
func linksCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	base := "/projects/" + projectID + "/links"
	action := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "list":
		var links []api.ProjectLink
		if err := client.Get(base, &links); err != nil {
			return err
		}
		rows := make([][]string, 0, len(links))
		for _, l := range links {
			rows = append(rows, []string{l.TargetName, l.EnvKey, l.ID})
		}
		table([]string{"TARGET", "ENV KEY", "ID"}, rows)
		return nil
	case "add":
		names := positional(args)
		if len(names) == 0 {
			return fmt.Errorf("usage: ownship links add <target-project> [--key ENV_KEY]")
		}
		target, err := resolveProject(client, names[0])
		if err != nil {
			return err
		}
		body := map[string]any{"targetProjectId": target.ID}
		if k := flagValue(args, "--key"); k != "" {
			body["envKey"] = k
		}
		if err := client.Post(base, body, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Linked %s. Its internal address is injected on the next deploy.\n", target.Name)
		return nil
	case "rm":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship links rm <link-id>")
		}
		if err := client.Delete(base + "/" + ids[0]); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Removed.")
		return nil
	default:
		return fmt.Errorf("unknown links action %q (list | add | rm)", action)
	}
}

func migrateCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	base := "/projects/" + projectID + "/migration"
	if len(args) > 0 {
		switch args[0] {
		case "status":
			var m struct {
				Phase string `json:"phase"`
			}
			if err := client.Get(base, &m); err != nil {
				return err
			}
			fmt.Fprintln(stdout, orDash(m.Phase))
			return nil
		case "abort":
			if err := client.Post(base+"/abort", nil, nil); err != nil {
				return roleHint(err)
			}
			fmt.Fprintln(stdout, "Migration aborted.")
			return nil
		case "failback":
			body := map[string]any{}
			if v := flagValue(args, "--storage"); v != "" {
				id, err := resolveStorage(client, v)
				if err != nil {
					return err
				}
				body["storageProfileId"] = id
			}
			if err := client.Post(base+"/failback", body, nil); err != nil {
				return roleHint(err)
			}
			fmt.Fprintln(stdout, "Fail-back started: the project migrates back to the machine it failed over from.")
			return nil
		}
	}
	to := flagValue(args, "--to")
	if to == "" {
		return fmt.Errorf("usage: ownship migrate --to MACHINE | status | abort | failback [--storage S]")
	}
	machine, err := resolveMachine(client, to)
	if err != nil {
		return err
	}
	if err := client.Post(base, map[string]any{"targetMachineId": machine.ID}, nil); err != nil {
		return roleHint(err)
	}
	fmt.Fprintf(stdout, "Migration to %s started — watch it with `ownship migrate status`.\n", machine.Name)
	return nil
}

// Connecting an account happens in the dashboard via the GitHub App.
func githubCmd(args []string) error {
	client, err := newClient()
	if err != nil {
		return err
	}
	action := "list"
	if len(args) > 0 {
		action = args[0]
		args = args[1:]
	}
	if ok, err := githubExtra(client, action, args); ok {
		return err
	}
	switch action {
	case "list":
		var installs []api.GithubInstallation
		if err := client.Get("/github/installations", &installs); err != nil {
			return err
		}
		rows := make([][]string, 0, len(installs))
		for _, in := range installs {
			rows = append(rows, []string{in.AccountLogin, strconv.Itoa(in.InstallationID), in.ID})
		}
		table([]string{"ACCOUNT", "INSTALLATION", "ID"}, rows)
		return nil
	case "repos":
		if len(args) == 0 {
			return fmt.Errorf("usage: ownship github repos <installation-id>")
		}
		var repos []struct {
			FullName string `json:"fullName"`
		}
		if err := client.Get("/github/installations/"+args[0]+"/repos", &repos); err != nil {
			return err
		}
		for _, r := range repos {
			fmt.Fprintln(stdout, r.FullName)
		}
		return nil
	default:
		return fmt.Errorf("unknown github action %q (list | repos)", action)
	}
}

// volumeBrowse lists a directory; volumeDownload saves a file locally.
func volumeBrowse(client *api.Client, projectID string, args []string) error {
	ids := positional(args)
	if len(ids) == 0 {
		return fmt.Errorf("usage: ownship volumes browse <volume-id> [--path /dir]")
	}
	path := flagValue(args, "--path")
	if path == "" {
		path = "/"
	}
	var out api.VolumeFiles
	if err := client.Get("/projects/"+projectID+"/volumes/"+ids[0]+"/files?path="+urlEscape(path), &out); err != nil {
		return err
	}
	rows := make([][]string, 0, len(out.Entries))
	for _, e := range out.Entries {
		kind, size := "file", fmtBytes(e.SizeBytes)
		if e.IsDir {
			kind, size = "dir", "—"
		}
		rows = append(rows, []string{kind, e.Name, size})
	}
	fmt.Fprintln(stdout, stMutedPath(out.Path))
	table([]string{"TYPE", "NAME", "SIZE"}, rows)
	return nil
}

func volumeDownload(client *api.Client, projectID string, args []string) error {
	ids := positional(args)
	path := flagValue(args, "--path")
	if len(ids) == 0 || path == "" {
		return fmt.Errorf("usage: ownship volumes download <volume-id> --path /file [--out name]")
	}
	body, err := client.GetRaw("/projects/" + projectID + "/volumes/" + ids[0] + "/files/download?path=" + urlEscape(path))
	if err != nil {
		return err
	}
	out := flagValue(args, "--out")
	if out == "" {
		out = path[strings.LastIndex(path, "/")+1:]
		if out == "" {
			out = "download"
		}
	}
	if err := os.WriteFile(out, body, 0o600); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Saved %d bytes to %s.\n", len(body), out)
	return nil
}

func machineDisk(client *api.Client, args []string) error {
	h, err := resolveMachineArg(client, args)
	if err != nil {
		return err
	}
	if hasFlag(args, "--refresh") {
		if err := client.Post("/machines/"+h.ID+"/disk-usage/refresh", nil, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Refresh requested — re-run in a moment.")
		return nil
	}
	var du api.DiskUsage
	if err := client.Get("/machines/"+h.ID+"/disk-usage", &du); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Measured: %s\n", orDash(du.MeasuredAt))
	rows := make([][]string, 0, len(du.Volumes))
	for _, v := range du.Volumes {
		size := "—"
		if v.SizeBytesActual != nil {
			size = fmtBytes(*v.SizeBytesActual)
		}
		owner := v.ProjectName
		if owner == "" {
			owner = v.ServiceName
		}
		rows = append(rows, []string{v.Name, orDash(owner), size})
	}
	table([]string{"VOLUME", "OWNER", "SIZE"}, rows)
	return nil
}

func machineNodes(client *api.Client, args []string) error {
	h, err := resolveMachineArg(client, args)
	if err != nil {
		return err
	}
	var nodes []api.MachineNode
	if err := client.Get("/machines/"+h.ID+"/nodes", &nodes); err != nil {
		return err
	}
	rows := make([][]string, 0, len(nodes))
	for _, n := range nodes {
		rows = append(rows, []string{n.Name, fmtBytes(n.MemFree) + " free", fmtBytes(n.DiskFree) + " free",
			fmt.Sprintf("%.2f", n.Load)})
	}
	table([]string{"NODE", "MEMORY", "DISK", "LOAD"}, rows)
	return nil
}

// urlEscape escapes a query-string value.
func urlEscape(s string) string {
	return url.QueryEscape(s)
}

func stMutedPath(p string) string { return "path: " + p }
