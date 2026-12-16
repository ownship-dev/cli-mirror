package cli

import (
	"fmt"
	"strings"

	"github.com/ownship/cli/internal/api"
)

// convertRow is the part of a migration row a convert reads.
type convertRow struct {
	Kind           string  `json:"kind"`
	Phase          string  `json:"phase"`
	Error          *string `json:"error"`
	ConvertToKind  *string `json:"convertToKind"`
	RetiredGuestID *string `json:"retiredGuestId"`
	ConvertReport  map[string]struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	} `json:"convertReport"`
}

var convertPhases = map[string]string{
	"pending":    "starting",
	"backing_up": "copying data into the new guest",
	"deploying":  "deploying in the new guest",
	"done":       "converted",
	"failed":     "failed and rolled back",
}

// convertSummary is one line for `convert status`, naming what is still owed.
func convertSummary(r convertRow) string {
	if r.Kind != "convert" {
		return "no convert"
	}
	line := orDash(convertPhases[r.Phase])
	if r.ConvertToKind != nil {
		line = "to " + strings.ToUpper(*r.ConvertToKind) + ": " + line
	}
	if r.Phase == "failed" && r.Error != nil {
		line += " (" + *r.Error + ")"
	}
	if r.RetiredGuestID != nil {
		step, verb := "rollback", "retry with `ownship convert rollback`"
		if r.Phase == "done" {
			step, verb = "commit", "retry with `ownship convert cleanup`"
		}
		if res, ok := r.ConvertReport[step]; ok && !res.OK {
			line += "; the old guest is still there: " + res.Error + " — " + verb
		} else {
			line += "; waiting for the agent to settle the old guest"
		}
	}
	return line
}

// convertCmd moves the linked project, or a database with --database, between an LXC and a VM.
func convertCmd(args []string) error {
	client, err := newClient()
	if err != nil {
		return err
	}
	var name, statusPath, actions string
	if db := flagValue(args, "--database"); db != "" {
		svc, err := resolveService(client, db)
		if err != nil {
			return err
		}
		name, statusPath, actions = svc.Name, "/databases/"+svc.ID+"/convert", "/databases/"+svc.ID+"/convert"
	} else {
		var projectID string
		client, projectID, err = linked()
		if err != nil {
			return err
		}
		var p api.Project
		if err := client.Get("/projects/"+projectID, &p); err != nil {
			return err
		}
		name, statusPath, actions = p.Name, "/projects/"+projectID+"/migration", "/projects/"+projectID+"/migration/convert"
	}
	action := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
	}
	switch action {
	case "status":
		var r convertRow
		if err := client.Get(statusPath, &r); err != nil {
			return err
		}
		fmt.Fprintln(stdout, convertSummary(r))
		return nil
	case "rollback":
		if err := client.Post(actions+"/rollback", nil, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Rolling back: the old guest comes back with its app.")
		return nil
	case "cleanup":
		if err := client.Post(actions+"/cleanup", nil, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Removing the old guest.")
		return nil
	case "":
	default:
		return fmt.Errorf("unknown convert action %q (status | rollback | cleanup)", action)
	}
	to := strings.ToLower(flagValue(args, "--to"))
	if to != "vm" && to != "lxc" {
		return fmt.Errorf("usage: ownship convert --to vm|lxc [--vm-image ID] [--database DB] [--yes] | status | rollback | cleanup")
	}
	body := map[string]any{}
	if img := flagValue(args, "--vm-image"); img != "" && to == "vm" {
		body["vmImage"] = img
	}
	prompt := fmt.Sprintf("Convert %s to %s? It is down while its data is copied, and comes back as it was if anything fails.", name, strings.ToUpper(to))
	if !confirm(prompt, hasFlag(args, "--yes")) {
		return fmt.Errorf("cancelled")
	}
	if err := client.Post(actions+"/to/"+to, body, nil); err != nil {
		return roleHint(err)
	}
	fmt.Fprintln(stdout, "Convert started — watch it with `ownship convert status`.")
	return nil
}
