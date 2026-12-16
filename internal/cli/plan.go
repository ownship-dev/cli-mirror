package cli

import (
	"fmt"
	"strings"

	"github.com/ownship/cli/internal/api"
	"github.com/ownship/cli/internal/config"
)

func planCmd() error {
	client, err := newClient()
	if err != nil {
		return err
	}
	var b api.BillingState
	if err := client.Get("/billing", &b); err != nil {
		return err
	}
	status := ""
	if note := b.StatusNote(); note != "" {
		status = " (" + note + ")"
	}
	fmt.Fprintf(stdout, "Plan: %s%s\n\n", b.PlanName, status)
	table([]string{"LIMIT", "USED", "OF"}, planLimitRows(b))

	var locked [][]string
	for _, f := range b.Catalog {
		if !f.Included {
			locked = append(locked, []string{f.Label, f.Group, orDash(f.UnlockedByName)})
		}
	}
	if len(locked) == 0 {
		fmt.Fprintln(stdout, "\nEvery feature is included in your plan.")
		return nil
	}
	fmt.Fprintln(stdout)
	table([]string{"NOT IN YOUR PLAN", "AREA", "UNLOCKED BY"}, locked)
	fmt.Fprintf(stdout, "\nCompare and upgrade: %s\n", billingURL())
	return nil
}

func planLimitRows(b api.BillingState) [][]string {
	rows := [][]string{}
	for _, l := range b.LimitRows() {
		rows = append(rows, []string{l.Label, orDash(l.Used), l.Of})
	}
	return rows
}

func billingURL() string {
	web := DefaultWebURL
	if creds, err := config.LoadCredentials(); err == nil && creds.Web != "" {
		web = creds.Web
	}
	return strings.TrimRight(web, "/") + "/billing"
}

// planHint says where a 402 leads; the api message stops at the refusal.
func planHint(err error) error {
	if _, ok := api.IsPlanLimit(err); !ok {
		return err
	}
	return fmt.Errorf("%w\n  run `ownship plan` to see what your plan includes, or upgrade at %s", err, billingURL())
}
