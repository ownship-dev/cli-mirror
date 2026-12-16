package cli

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ownship/cli/internal/api"
)

type tfPlanSummary struct {
	Add       int `json:"add"`
	Change    int `json:"change"`
	Destroy   int `json:"destroy"`
	Resources []struct {
		Address string `json:"address"`
		Type    string `json:"type"`
		Action  string `json:"action"`
	} `json:"resources"`
	Outputs []string `json:"outputs"`
}

type tfRun struct {
	ID          string         `json:"id"`
	Number      int            `json:"number"`
	Kind        string         `json:"kind"`
	Status      string         `json:"status"`
	Trigger     string         `json:"trigger"`
	DestroyPlan bool           `json:"destroyPlan"`
	CommitSha   *string        `json:"commitSha"`
	PlanSummary *tfPlanSummary `json:"planSummary"`
	Error       *string        `json:"error"`
	CreatedAt   string         `json:"createdAt"`
	StackID     string         `json:"stackId"`
}

type tfStack struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	Slug             string  `json:"slug"`
	MachineName      *string `json:"machineName"`
	MachineOnline    bool    `json:"machineOnline"`
	RepoFullName     string  `json:"repoFullName"`
	Branch           string  `json:"branch"`
	WorkingDir       string  `json:"workingDir"`
	TerraformVersion string  `json:"terraformVersion"`
	PlanOnPush       bool    `json:"planOnPush"`
	AutoApply        bool    `json:"autoApply"`
	Lock             *struct {
		Who       *string `json:"who"`
		Operation *string `json:"operation"`
	} `json:"lock"`
	LastRun               *tfRun  `json:"lastRun"`
	AwaitingApprovalRunID *string `json:"awaitingApprovalRunId"`
	State                 *struct {
		Serial    int `json:"serial"`
		Resources int `json:"resources"`
	} `json:"state"`
	Variables struct {
		Vars []string `json:"vars"`
		Env  []string `json:"env"`
	} `json:"variables"`
}

var tfStatusLabel = map[string]string{
	"queued": "queued", "running": "running", "planned": "awaiting approval", "no_changes": "no changes",
	"applying": "applying", "applied": "applied", "failed": "failed", "discarded": "discarded",
}

func tfActive(status string) bool {
	return status == "queued" || status == "running" || status == "applying"
}

func tfRunTitle(r tfRun) string {
	switch {
	case r.Kind == "apply" && r.DestroyPlan:
		return "destroy"
	case r.Kind == "apply":
		return "apply"
	case r.DestroyPlan:
		return "destroy plan"
	}
	return "plan"
}

// tfStackRef resolves a name, slug or id prefix to one stack.
func tfStackRef(client *api.Client, ref string) (tfStack, error) {
	var stacks []tfStack
	if err := client.Get("/terraform/stacks", &stacks); err != nil {
		return tfStack{}, err
	}
	var hits []tfStack
	for _, s := range stacks {
		if s.ID == ref || strings.EqualFold(s.Name, ref) || s.Slug == ref {
			return s, nil
		}
		if strings.HasPrefix(s.ID, ref) {
			hits = append(hits, s)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return tfStack{}, fmt.Errorf("no Terraform project %q (see `ownship terraform ls`)", ref)
	}
	return tfStack{}, fmt.Errorf("%q matches more than one Terraform project", ref)
}

func printPlan(p *tfPlanSummary) {
	if p == nil {
		return
	}
	order := map[string]int{"delete": 0, "replace": 1, "update": 2, "create": 3, "read": 4}
	sign := map[string]string{"create": "+", "update": "~", "delete": "-", "replace": "-/+", "read": "<="}
	res := append(p.Resources[:0:0], p.Resources...)
	sort.SliceStable(res, func(i, j int) bool {
		if order[res[i].Action] != order[res[j].Action] {
			return order[res[i].Action] < order[res[j].Action]
		}
		return res[i].Address < res[j].Address
	})
	for _, r := range res {
		fmt.Fprintf(stdout, "  %3s %s\n", sign[r.Action], r.Address)
	}
	fmt.Fprintf(stdout, "Plan: %d to add, %d to change, %d to destroy.\n", p.Add, p.Change, p.Destroy)
}

func printRun(r tfRun) {
	line := fmt.Sprintf("#%-4d %-13s %-18s %s", r.Number, tfRunTitle(r), tfStatusLabel[r.Status], r.Trigger)
	if r.PlanSummary != nil {
		line += fmt.Sprintf("  +%d ~%d -%d", r.PlanSummary.Add, r.PlanSummary.Change, r.PlanSummary.Destroy)
	}
	if r.CommitSha != nil && len(*r.CommitSha) >= 7 {
		line += "  " + (*r.CommitSha)[:7]
	}
	fmt.Fprintln(stdout, line)
}

// followRun streams a run's output, then waits for its final status.
func followRun(client *api.Client, runID string) (tfRun, error) {
	err := client.Stream("/terraform/runs/"+runID+"/logs/stream", func(_ int, text string) {
		if text != "__END__" {
			fmt.Fprintln(stdout, text)
		}
	})
	if err != nil {
		return tfRun{}, err
	}
	var r tfRun
	for i := 0; i < 30; i++ {
		if err := client.Get("/terraform/runs/"+runID, &r); err != nil {
			return r, err
		}
		if !tfActive(r.Status) {
			break
		}
		time.Sleep(time.Second)
	}
	return r, nil
}

func reportRun(r tfRun) error {
	fmt.Fprintln(stdout)
	switch r.Status {
	case "failed":
		if r.Error != nil {
			return fmt.Errorf("%s #%d failed: %s", tfRunTitle(r), r.Number, *r.Error)
		}
		return fmt.Errorf("%s #%d failed", tfRunTitle(r), r.Number)
	case "planned":
		printPlan(r.PlanSummary)
		fmt.Fprintf(stdout, "Awaiting approval: ownship terraform apply %s\n", r.ID[:8])
	case "no_changes":
		fmt.Fprintln(stdout, "No changes. Your infrastructure matches the configuration.")
	default:
		fmt.Fprintf(stdout, "%s #%d %s.\n", tfRunTitle(r), r.Number, tfStatusLabel[r.Status])
	}
	return nil
}

// tfRunRef takes a run id (or its start) on the given stack, or the stack itself for its plan awaiting approval.
func tfRunRef(client *api.Client, ref string) (tfRun, error) {
	if s, err := tfStackRef(client, ref); err == nil {
		if s.AwaitingApprovalRunID == nil {
			return tfRun{}, fmt.Errorf("%s has no plan awaiting approval", s.Name)
		}
		var r tfRun
		return r, client.Get("/terraform/runs/"+*s.AwaitingApprovalRunID, &r)
	}
	var r tfRun
	if err := client.Get("/terraform/runs/"+ref, &r); err != nil {
		return r, fmt.Errorf("no Terraform project or run %q", ref)
	}
	return r, nil
}

func terraformCmd(args []string) error {
	usage := "ownship terraform ls | create --name N --repo R | show <p> | set <p> [flags] | vars <p> [set|rm] | plan <p> [--destroy] | runs <p> | logs <run> | apply <p|run> [--yes] | discard <p|run> | state <p> [pull [version] -o FILE] | unlock <p> | rm <p> [--force]"
	if len(args) == 0 {
		args = []string{"ls"}
	}
	client, err := newClient()
	if err != nil {
		return err
	}
	action, rest := args[0], args[1:]
	need := func() (string, error) {
		if len(rest) == 0 || strings.HasPrefix(rest[0], "--") {
			return "", fmt.Errorf("usage: %s", usage)
		}
		return rest[0], nil
	}
	switch action {
	case "ls", "list":
		var stacks []tfStack
		if err := client.Get("/terraform/stacks", &stacks); err != nil {
			return roleHint(err)
		}
		if len(stacks) == 0 {
			fmt.Fprintln(stdout, "No Terraform projects. Create one in the dashboard under Terraform.")
			return nil
		}
		for _, s := range stacks {
			status := "never run"
			if s.LastRun != nil {
				status = tfStatusLabel[s.LastRun.Status]
			}
			resources := "-"
			if s.State != nil {
				resources = fmt.Sprintf("%d", s.State.Resources)
			}
			fmt.Fprintf(stdout, "%-8s %-24s %-32s %-18s %s resources\n", s.ID[:8], s.Name, s.RepoFullName, status, resources)
		}
		return nil
	case "show":
		ref, err := need()
		if err != nil {
			return err
		}
		s, err := tfStackRef(client, ref)
		if err != nil {
			return err
		}
		dir := s.WorkingDir
		if dir == "" {
			dir = "."
		}
		machine := "?"
		if s.MachineName != nil {
			machine = *s.MachineName
		}
		fmt.Fprintf(stdout, "%s (%s)\n  repo      %s @ %s, folder %s\n  machine   %s (online: %v)\n  terraform %s\n", s.Name, s.ID, s.RepoFullName, s.Branch, dir, machine, s.MachineOnline, s.TerraformVersion)
		fmt.Fprintf(stdout, "  plan on push %v, auto-apply %v\n", s.PlanOnPush, s.AutoApply)
		if s.State != nil {
			fmt.Fprintf(stdout, "  state     serial %d, %d resources\n", s.State.Serial, s.State.Resources)
		}
		if len(s.Variables.Vars)+len(s.Variables.Env) > 0 {
			fmt.Fprintf(stdout, "  variables %s\n", strings.Join(append(append([]string{}, s.Variables.Vars...), s.Variables.Env...), ", "))
		}
		if s.Lock != nil {
			who := "a run"
			if s.Lock.Who != nil {
				who = *s.Lock.Who
			}
			fmt.Fprintf(stdout, "  locked by %s\n", who)
		}
		if s.LastRun != nil {
			fmt.Fprint(stdout, "  last run  ")
			printRun(*s.LastRun)
		}
		return nil
	case "plan":
		ref, err := need()
		if err != nil {
			return err
		}
		s, err := tfStackRef(client, ref)
		if err != nil {
			return err
		}
		var r tfRun
		if err := client.Post("/terraform/stacks/"+s.ID+"/plan", map[string]any{"destroy": hasFlag(rest, "--destroy")}, &r); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Run #%d queued.\n", r.Number)
		if hasFlag(rest, "--no-follow") {
			return nil
		}
		final, err := followRun(client, r.ID)
		if err != nil {
			return err
		}
		return reportRun(final)
	case "runs":
		ref, err := need()
		if err != nil {
			return err
		}
		s, err := tfStackRef(client, ref)
		if err != nil {
			return err
		}
		var runs []tfRun
		if err := client.Get("/terraform/stacks/"+s.ID+"/runs", &runs); err != nil {
			return roleHint(err)
		}
		for _, r := range runs {
			fmt.Fprintf(stdout, "%s ", r.ID[:8])
			printRun(r)
		}
		return nil
	case "logs":
		ref, err := need()
		if err != nil {
			return err
		}
		r, err := tfRunRef(client, ref)
		if err != nil {
			return err
		}
		final, err := followRun(client, r.ID)
		if err != nil {
			return err
		}
		return reportRun(final)
	case "apply":
		ref, err := need()
		if err != nil {
			return err
		}
		r, err := tfRunRef(client, ref)
		if err != nil {
			return err
		}
		if r.Status != "planned" {
			return fmt.Errorf("run #%d is %s; only a plan awaiting approval can be applied", r.Number, tfStatusLabel[r.Status])
		}
		printPlan(r.PlanSummary)
		prompt := "Apply this plan?"
		if r.DestroyPlan {
			prompt = "Destroy every resource above?"
		}
		if !confirm(prompt, hasFlag(rest, "--yes")) {
			return fmt.Errorf("cancelled")
		}
		var apply tfRun
		if err := client.Post("/terraform/runs/"+r.ID+"/apply", nil, &apply); err != nil {
			return roleHint(err)
		}
		final, err := followRun(client, apply.ID)
		if err != nil {
			return err
		}
		return reportRun(final)
	case "discard":
		ref, err := need()
		if err != nil {
			return err
		}
		r, err := tfRunRef(client, ref)
		if err != nil {
			return err
		}
		if err := client.Post("/terraform/runs/"+r.ID+"/discard", nil, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Plan #%d discarded.\n", r.Number)
		return nil
	case "create":
		return terraformCreate(client, rest)
	case "set", "vars", "variables", "state", "rm", "delete":
		ref, err := need()
		if err != nil {
			return err
		}
		s, err := tfStackRef(client, ref)
		if err != nil {
			return err
		}
		switch action {
		case "set":
			return terraformSet(client, s, rest[1:])
		case "state":
			return terraformState(client, s, rest[1:])
		case "rm", "delete":
			return terraformRemove(client, s, rest[1:])
		}
		return terraformVars(client, s, rest[1:])
	case "unlock":
		ref, err := need()
		if err != nil {
			return err
		}
		s, err := tfStackRef(client, ref)
		if err != nil {
			return err
		}
		if !confirm("Release the state lock? Only do this if the run that held it is gone.", hasFlag(rest, "--yes")) {
			return fmt.Errorf("cancelled")
		}
		if err := client.Post("/terraform/stacks/"+s.ID+"/unlock", nil, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Lock released.")
		return nil
	}
	return fmt.Errorf("unknown terraform action %q\nusage: %s", action, usage)
}
