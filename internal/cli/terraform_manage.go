package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/ownship/cli/internal/api"
)

// onOff reads a flag given as on|off, true|false or yes|no; absent leaves it unset.
func onOff(args []string, flag string) (*bool, error) {
	v := strings.ToLower(flagValue(args, flag))
	switch v {
	case "":
		return nil, nil
	case "on", "true", "yes":
		t := true
		return &t, nil
	case "off", "false", "no":
		f := false
		return &f, nil
	}
	return nil, fmt.Errorf("%s takes on or off", flag)
}

// githubInstallationFor picks the installation named by --installation, or the one owning the repo.
func githubInstallationFor(client *api.Client, repo, ref string) (string, error) {
	var installs []api.GithubInstallation
	if err := client.Get("/github/installations", &installs); err != nil {
		return "", err
	}
	owner, _, _ := strings.Cut(repo, "/")
	for _, in := range installs {
		if ref != "" && (in.ID == ref || strings.EqualFold(in.AccountLogin, ref)) {
			return in.ID, nil
		}
		if ref == "" && strings.EqualFold(in.AccountLogin, owner) {
			return in.ID, nil
		}
	}
	if ref != "" {
		return "", fmt.Errorf("no GitHub account %q (see `ownship github list`)", ref)
	}
	return "", nil
}

func terraformCreate(client *api.Client, args []string) error {
	name := flagValue(args, "--name")
	if name == "" {
		return fmt.Errorf("usage: ownship terraform create --name N --repo OWNER/REPO [--machine M] [--branch B] [--dir D] [--version V]\n" +
			"       [--connection C] [--clone-url URL] [--installation ACCOUNT] [--auto-apply on] [--plan-on-push off]")
	}
	machine, err := resolveMachine(client, flagValue(args, "--machine"))
	if err != nil {
		return err
	}
	body := map[string]any{"name": name, "machineId": machine.ID}
	repo, cloneURL := flagValue(args, "--repo"), flagValue(args, "--clone-url")
	provider := flagValue(args, "--provider")
	if conn := flagValue(args, "--connection"); conn != "" {
		c, err := resolveGitConnection(client, conn)
		if err != nil {
			return err
		}
		body["gitConnectionId"] = c.ID
		if provider == "" {
			provider = c.Provider
		}
	}
	if provider == "" {
		provider = "github"
	}
	body["gitProvider"] = provider
	if repo == "" && cloneURL == "" {
		return fmt.Errorf("give --repo OWNER/REPO, or --clone-url URL with --connection for any Git server")
	}
	if repo != "" {
		body["repoFullName"] = repo
	}
	if cloneURL != "" {
		body["repoCloneUrl"] = cloneURL
	}
	if provider == "github" {
		id, err := githubInstallationFor(client, repo, flagValue(args, "--installation"))
		if err != nil {
			return err
		}
		if id != "" {
			body["githubInstallationId"] = id
		}
	}
	for flag, field := range map[string]string{"--branch": "branch", "--dir": "workingDir", "--version": "terraformVersion"} {
		if v := flagValue(args, flag); v != "" {
			body[field] = v
		}
	}
	for flag, field := range map[string]string{"--auto-apply": "autoApply", "--plan-on-push": "planOnPush"} {
		b, err := onOff(args, flag)
		if err != nil {
			return err
		}
		if b != nil {
			body[field] = *b
		}
	}
	var s tfStack
	if err := client.Post("/terraform/stacks", body, &s); err != nil {
		return roleHint(err)
	}
	fmt.Fprintf(stdout, "Created %s (%s). The first plan is queued: ownship terraform runs %s\n", s.Name, s.ID[:8], s.Slug)
	return nil
}

func terraformSet(client *api.Client, s tfStack, args []string) error {
	body := map[string]any{}
	for flag, field := range map[string]string{"--name": "name", "--branch": "branch", "--version": "terraformVersion"} {
		if v := flagValue(args, flag); v != "" {
			body[field] = v
		}
	}
	// An empty --dir moves back to the repository root, so it is read even when blank.
	for i, a := range args {
		if a == "--dir" && i+1 < len(args) {
			body["workingDir"] = args[i+1]
		} else if d, ok := strings.CutPrefix(a, "--dir="); ok {
			body["workingDir"] = d
		}
	}
	for flag, field := range map[string]string{"--auto-apply": "autoApply", "--plan-on-push": "planOnPush"} {
		b, err := onOff(args, flag)
		if err != nil {
			return err
		}
		if b != nil {
			body[field] = *b
		}
	}
	if len(body) == 0 {
		return fmt.Errorf("usage: ownship terraform set <p> [--name N] [--branch B] [--dir D] [--version V] [--auto-apply on|off] [--plan-on-push on|off]")
	}
	if err := client.Patch("/terraform/stacks/"+s.ID, body); err != nil {
		return roleHint(err)
	}
	fmt.Fprintln(stdout, "Saved.")
	return nil
}

// terraformVars lists names, sets values or removes entries. Values are write-only: the API never returns them.
func terraformVars(client *api.Client, s tfStack, args []string) error {
	action := "ls"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action, args = args[0], args[1:]
	}
	env := hasFlag(args, "--env")
	kind, prefix := "vars", "TF_VAR_"
	if env {
		kind, prefix = "env", ""
	}
	var words []string
	for _, a := range args {
		if !strings.HasPrefix(a, "--") {
			words = append(words, a)
		}
	}
	entries := func(names []string) []map[string]any {
		out := make([]map[string]any, 0, len(names))
		for _, n := range names {
			out = append(out, map[string]any{"key": n})
		}
		return out
	}
	vars, envs := entries(s.Variables.Vars), entries(s.Variables.Env)
	target := &vars
	if env {
		target = &envs
	}
	switch action {
	case "ls", "list":
		for _, n := range s.Variables.Vars {
			fmt.Fprintf(stdout, "var  %s (TF_VAR_%s)\n", n, n)
		}
		for _, n := range s.Variables.Env {
			fmt.Fprintf(stdout, "env  %s\n", n)
		}
		if len(s.Variables.Vars)+len(s.Variables.Env) == 0 {
			fmt.Fprintln(stdout, "No variables. Add one: ownship terraform vars "+s.Slug+" set NAME")
		}
		return nil
	case "set":
		if len(words) == 0 {
			return fmt.Errorf("usage: ownship terraform vars <p> set NAME[=VALUE]... [--env]   (a bare NAME prompts for its value)")
		}
		for _, w := range words {
			key, value, given := strings.Cut(w, "=")
			if !given {
				v, err := readSecret(prefix + key)
				if err != nil {
					return err
				}
				value = v
			}
			replaced := false
			for _, e := range *target {
				if e["key"] == key {
					e["value"] = value
					replaced = true
				}
			}
			if !replaced {
				*target = append(*target, map[string]any{"key": key, "value": value})
			}
		}
	case "rm", "unset":
		if len(words) == 0 {
			return fmt.Errorf("usage: ownship terraform vars <p> rm NAME... [--env]")
		}
		drop := map[string]bool{}
		for _, w := range words {
			drop[w] = true
		}
		kept := (*target)[:0]
		for _, e := range *target {
			if !drop[e["key"].(string)] {
				kept = append(kept, e)
			}
		}
		if len(kept) == len(*target) {
			return fmt.Errorf("no %s named %s", kind, strings.Join(words, ", "))
		}
		*target = kept
	default:
		return fmt.Errorf("unknown vars action %q (ls | set | rm)", action)
	}
	if err := client.Put("/terraform/stacks/"+s.ID+"/variables", map[string]any{"vars": vars, "env": envs}, nil); err != nil {
		return roleHint(err)
	}
	fmt.Fprintln(stdout, "Variables saved. They apply from the next plan.")
	return nil
}

func terraformState(client *api.Client, s tfStack, args []string) error {
	var versions []struct {
		ID            string `json:"id"`
		Serial        int    `json:"serial"`
		SizeBytes     int    `json:"sizeBytes"`
		ResourceCount int    `json:"resourceCount"`
		CreatedAt     string `json:"createdAt"`
	}
	if err := client.Get("/terraform/stacks/"+s.ID+"/state", &versions); err != nil {
		return roleHint(err)
	}
	if len(args) == 0 || args[0] != "pull" {
		if len(versions) == 0 {
			fmt.Fprintln(stdout, "No state yet. The first apply writes it.")
			return nil
		}
		rows := make([][]string, 0, len(versions))
		for _, v := range versions {
			rows = append(rows, []string{v.ID[:8], fmt.Sprintf("%d", v.Serial), fmt.Sprintf("%d", v.ResourceCount), fmt.Sprintf("%d", v.SizeBytes), v.CreatedAt})
		}
		table([]string{"VERSION", "SERIAL", "RESOURCES", "BYTES", "WRITTEN"}, rows)
		return nil
	}
	if len(versions) == 0 {
		return fmt.Errorf("%s has no state yet", s.Name)
	}
	id := versions[0].ID
	if len(args) > 1 && !strings.HasPrefix(args[1], "-") {
		ref := args[1]
		id = ""
		for _, v := range versions {
			if strings.HasPrefix(v.ID, ref) || fmt.Sprintf("%d", v.Serial) == ref {
				id = v.ID
				break
			}
		}
		if id == "" {
			return fmt.Errorf("no state version %q (see `ownship terraform state %s`)", ref, s.Slug)
		}
	}
	body, err := client.GetRaw("/terraform/stacks/" + s.ID + "/state/" + id)
	if err != nil {
		return roleHint(err)
	}
	out := flagValue(args, "-o")
	if out == "" {
		out = flagValue(args, "--out")
	}
	if out == "" || out == "-" {
		_, err := stdout.Write(body)
		return err
	}
	// The state holds whatever secrets the resources have, so the file is private to its owner.
	if err := os.WriteFile(out, body, 0o600); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Wrote %s (%d bytes). It can hold secrets: keep it private.\n", out, len(body))
	return nil
}

func terraformRemove(client *api.Client, s tfStack, args []string) error {
	tracked := s.State != nil && s.State.Resources > 0
	prompt := "Delete " + s.Name + "? Its runs and state history go too."
	if tracked {
		if !hasFlag(args, "--force") {
			return fmt.Errorf("the state still tracks %d resources: destroy them first (ownship terraform plan %s --destroy), or pass --force to forget them", s.State.Resources, s.Slug)
		}
		prompt = fmt.Sprintf("Delete %s and forget %d resources without destroying them?", s.Name, s.State.Resources)
	}
	if !confirm(prompt, hasFlag(args, "--yes")) {
		return fmt.Errorf("cancelled")
	}
	path := "/terraform/stacks/" + s.ID
	if tracked {
		path += "?force=true"
	}
	if err := client.Delete(path); err != nil {
		return roleHint(err)
	}
	fmt.Fprintln(stdout, "Deleted.")
	return nil
}
