package api

import (
	"strconv"
	"time"
)

// PlanLimit is one printed limit; Used is "" for per-project caps.
type PlanLimit struct {
	Label, Used, Of string
}

var planLimitKeys = []struct{ key, usage, label string }{
	{"projects", "projects", "Projects"},
	{"machines", "machines", "Machines"},
	{"seats", "members", "Members"},
	{"managedDatabases", "managedDatabases", "Managed databases"},
	{"cronJobs", "cronJobs", "Cron jobs"},
	{"notificationChannels", "notificationChannels", "Notification channels"},
	{"domainsPerProject", "", "Custom domains / project"},
	{"retentionDays", "", "Log & metric history (days)"},
}

// LimitRows pairs limits with usage; Crew seats are the purchased quantity.
func (b BillingState) LimitRows() []PlanLimit {
	rows := make([]PlanLimit, 0, len(planLimitKeys))
	for _, k := range planLimitKeys {
		of := "unlimited"
		if v := b.Limits[k.key]; v != nil {
			of = strconv.Itoa(*v)
		}
		if k.key == "seats" && b.Plan == "team" {
			of = strconv.Itoa(b.Seats)
		}
		used := ""
		if n, ok := b.Usage[k.usage]; ok && k.usage != "" {
			used = strconv.Itoa(n)
		}
		rows = append(rows, PlanLimit{Label: k.label, Used: used, Of: of})
	}
	return rows
}

// StatusNote qualifies the plan name; an assigned plan overrides a failing payment.
func (b BillingState) StatusNote() string {
	if b.Grant != nil {
		if b.Grant.ExpiresAt == nil {
			return "assigned by Ownship, no end date"
		}
		if t, err := time.Parse(time.RFC3339, *b.Grant.ExpiresAt); err == nil {
			return "assigned by Ownship until " + t.Local().Format("2006-01-02")
		}
		return "assigned by Ownship until " + *b.Grant.ExpiresAt
	}
	if b.Status == "past_due" {
		return "past due, free limits apply until payment succeeds"
	}
	return ""
}
