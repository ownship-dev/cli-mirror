package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ownship/cli/internal/api"
)

// settingsCmd views and edits project config; `set` sends only the given flags.
func settingsCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	action := "show"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "show":
		var p api.Project
		if err := client.Get("/projects/"+projectID, &p); err != nil {
			return err
		}
		sleep := "off"
		if p.SleepAfterMinutes != nil {
			sleep = fmt.Sprintf("%d min", *p.SleepAfterMinutes)
		}
		rows := [][]string{
			{"name", p.Name},
			{"memory", fmt.Sprintf("%d MB", p.MemoryMB)},
			{"vcpu", strconv.Itoa(p.Vcpu)},
			{"ingress", p.Ingress},
			{"health check", onOffLabel(p.HealthEnabled)},
			{"health path", orDash(p.HealthPath)},
			{"health timeout", fmt.Sprintf("%d s", p.HealthTimeoutSeconds)},
			{"auto-rollback", onOffLabel(p.AutoRollback)},
			{"build cache", onOffLabel(p.BuildCache)},
			{"previews", onOffLabel(p.PreviewsEnabled)},
			{"max previews", strconv.Itoa(p.MaxPreviews)},
			{"auto-sleep", sleep},
			{"wake on request", onOffLabel(p.WakeOnRequest)},
			{"auto-update", onOffLabel(p.AutoUpdateEnabled)},
			{"status page", onOffLabel(p.StatusPageEnabled)},
			{"pre-deploy hook", orDash(strPtr(p.PreDeployCmd))},
			{"post-deploy hook", orDash(strPtr(p.PostDeployCmd))},
			{"deploy window", windowLabel(p)},
			{"port", strconv.Itoa(p.Port)},
			{"node", orDash(strPtr(p.Node))},
			{"runtime", runtimeLabel(p.GuestKind)},
			{"vm image", orDash(strPtr(p.VMImage))},
			{"preview runtime", previewRuntimeLabel(p.PreviewGuestKind)},
			{"container engine", engineLabel(p.ContainerEngine)},
			{"gpu", onOffLabel(p.GPU)},
			{"compose", composeLabel(p)},
			{"allow root", onOffLabel(p.AllowRoot)},
			{"registry credential", orDash(strPtr(p.RegistryCredentialID))},
		}
		table([]string{"SETTING", "VALUE"}, rows)
		return nil
	case "set":
		body := map[string]any{}
		if v := flagValue(args, "--name"); v != "" {
			body["name"] = v
		}
		if err := intFlag(args, "--memory", "memoryMb", body); err != nil {
			return err
		}
		if err := intFlag(args, "--vcpu", "vcpu", body); err != nil {
			return err
		}
		if err := intFlag(args, "--port", "port", body); err != nil {
			return err
		}
		if v := flagValue(args, "--health-path"); v != "" {
			body["healthPath"] = v
		}
		if err := intFlag(args, "--health-timeout", "healthTimeoutSeconds", body); err != nil {
			return err
		}
		if err := boolFlag(args, "--health", "healthEnabled", body); err != nil {
			return err
		}
		if err := boolFlag(args, "--auto-rollback", "autoRollback", body); err != nil {
			return err
		}
		if err := boolFlag(args, "--build-cache", "buildCache", body); err != nil {
			return err
		}
		if err := boolFlag(args, "--previews", "previewsEnabled", body); err != nil {
			return err
		}
		if err := intFlag(args, "--max-previews", "maxPreviews", body); err != nil {
			return err
		}
		if err := boolFlag(args, "--auto-update", "autoUpdateEnabled", body); err != nil {
			return err
		}
		if err := boolFlag(args, "--status-page", "statusPageEnabled", body); err != nil {
			return err
		}
		if err := boolFlag(args, "--wake-on-request", "wakeOnRequest", body); err != nil {
			return err
		}
		// Flags can't express empty, so 'off' or 'none' clears a hook.
		if v := flagValue(args, "--pre-deploy"); v != "" {
			if v == "off" || v == "none" {
				body["preDeployCmd"] = nil
			} else {
				body["preDeployCmd"] = v
			}
		}
		if v := flagValue(args, "--post-deploy"); v != "" {
			if v == "off" || v == "none" {
				body["postDeployCmd"] = nil
			} else {
				body["postDeployCmd"] = v
			}
		}
		// e.g. "1,2,3,4,5@03:00-05:00@Europe/Lisbon", or 'off'.
		if v := flagValue(args, "--deploy-window"); v != "" {
			if v == "off" || v == "none" {
				body["deployWindow"] = nil
			} else {
				w, err := parseDeployWindow(v)
				if err != nil {
					return err
				}
				body["deployWindow"] = w
			}
		}
		// `--auto-sleep off` clears it.
		if v := flagValue(args, "--auto-sleep"); v != "" {
			if v == "off" || v == "none" {
				body["sleepAfterMinutes"] = nil
			} else {
				n, err := strconv.Atoi(v)
				if err != nil {
					return fmt.Errorf("--auto-sleep must be minutes or 'off'")
				}
				body["sleepAfterMinutes"] = n
			}
		}
		if err := settingsExtraFlags(client, args, body); err != nil {
			return err
		}
		if len(body) == 0 {
			return fmt.Errorf("nothing to change — pass at least one flag (see `ownship settings` for the fields)")
		}
		if err := client.Patch("/projects/"+projectID, body); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Updated. Redeploy to apply build-time changes.")
		return nil
	default:
		return fmt.Errorf("unknown settings action %q (show | set)", action)
	}
}

// ingressCmd shows or sets how the linked project is exposed.
func ingressCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		var p api.Project
		if err := client.Get("/projects/"+projectID, &p); err != nil {
			return err
		}
		fmt.Fprintln(stdout, p.Ingress)
		return nil
	}
	mode := args[0]
	if mode != "none" && mode != "cloudflare" && mode != "lan" && mode != "tailscale" {
		return fmt.Errorf("usage: ownship ingress [none | cloudflare | lan | tailscale]")
	}
	if err := client.Patch("/projects/"+projectID+"/ingress", map[string]any{"ingress": mode}); err != nil {
		return roleHint(err)
	}
	fmt.Fprintf(stdout, "Ingress set to %s.\n", mode)
	return nil
}

// metricsCmd prints the linked project's recent CPU/memory samples.
func metricsCmd() error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	var samples []api.MetricSample
	if err := client.Get("/projects/"+projectID+"/metrics", &samples); err != nil {
		return err
	}
	if len(samples) == 0 {
		return fmt.Errorf("no metrics yet — the app must be running for samples to arrive")
	}
	latest := samples[len(samples)-1]
	memPct := 0.0
	if latest.MemLimitBytes > 0 {
		memPct = float64(latest.MemBytes) / float64(latest.MemLimitBytes) * 100
	}
	cpu := make([]float64, len(samples))
	for i, s := range samples {
		cpu[i] = s.CPUPct
	}
	fmt.Fprintf(stdout, "CPU     %.1f%%   %s\n", latest.CPUPct, sparkline(cpu))
	fmt.Fprintf(stdout, "Memory  %s / %s (%.0f%%)\n", fmtBytes(latest.MemBytes), fmtBytes(latest.MemLimitBytes), memPct)
	fmt.Fprintf(stdout, "Net     ↓ %s   ↑ %s\n", fmtBytes(latest.NetRxBytes), fmtBytes(latest.NetTxBytes))
	fmt.Fprintf(stdout, "\n%d sample(s) over the last hour.\n", len(samples))
	return nil
}

// sharedVariablesCmd manages org shared variables and their attachment to the linked project.
func sharedVariablesCmd(args []string) error {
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
		var groups []api.SharedVariable
		if err := client.Get("/shared-variables", &groups); err != nil {
			return err
		}
		rows := make([][]string, 0, len(groups))
		for _, g := range groups {
			rows = append(rows, []string{g.Name, strconv.Itoa(g.VarCount), strconv.Itoa(g.ProjectCount), g.ID})
		}
		table([]string{"NAME", "VARS", "PROJECTS", "ID"}, rows)
		return nil
	case "create":
		name := flagValue(args, "--name")
		if name == "" {
			return fmt.Errorf("usage: ownship shared-variables create --name NAME")
		}
		var created api.SharedVariable
		if err := client.Post("/shared-variables", map[string]any{"name": name}, &created); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Created shared variable %s (%s).\n", created.Name, created.ID)
		return nil
	case "rm":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship shared-variables rm <group-id> [--yes]")
		}
		if !confirm("Delete shared variable "+ids[0]+"?", hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		if err := client.Delete("/shared-variables/" + ids[0]); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Deleted.")
		return nil
	case "vars":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship shared-variables vars <group-id>")
		}
		var vars []api.EnvVar
		if err := client.Get("/shared-variables/"+ids[0]+"/vars", &vars); err != nil {
			return err
		}
		for _, v := range vars {
			marker := ""
			if v.IsSecret {
				marker = "  (secret)"
			}
			fmt.Fprintf(stdout, "%s%s\n", v.Key, marker)
		}
		return nil
	case "set":
		ids := positional(args)
		if len(ids) < 2 {
			return fmt.Errorf("usage: ownship shared-variables set <group-id> KEY=VALUE [--plain]")
		}
		key, value, ok := strings.Cut(ids[1], "=")
		if !ok {
			return fmt.Errorf("expected KEY=VALUE")
		}
		body := map[string]any{"key": key, "value": value, "isSecret": !hasFlag(args, "--plain")}
		if err := client.Put("/shared-variables/"+ids[0]+"/vars", body, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Set %s in the group. Attached projects pick it up on redeploy.\n", key)
		return nil
	case "unset":
		ids := positional(args)
		if len(ids) < 2 {
			return fmt.Errorf("usage: ownship shared-variables unset <group-id> KEY")
		}
		if err := client.Delete("/shared-variables/" + ids[0] + "/vars/" + ids[1]); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "Removed %s.\n", ids[1])
		return nil
	case "attached":
		_, projectID, err := linked()
		if err != nil {
			return err
		}
		var groups []api.AttachedGroup
		if err := client.Get("/projects/"+projectID+"/shared-variables", &groups); err != nil {
			return err
		}
		rows := make([][]string, 0, len(groups))
		for _, g := range groups {
			rows = append(rows, []string{g.Name, strconv.Itoa(g.Position), g.GroupID})
		}
		table([]string{"NAME", "ORDER", "ID"}, rows)
		return nil
	case "attach", "detach":
		_, projectID, err := linked()
		if err != nil {
			return err
		}
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship shared-variables %s <group-id> (on the linked project)", action)
		}
		path := "/projects/" + projectID + "/shared-variables/" + ids[0]
		if action == "attach" {
			body := map[string]any{}
			if p := flagValue(args, "--position"); p != "" {
				n, err := strconv.Atoi(p)
				if err != nil {
					return fmt.Errorf("--position must be a number")
				}
				body["position"] = n
			}
			if err := client.Post(path, body, nil); err != nil {
				return roleHint(err)
			}
			fmt.Fprintln(stdout, "Attached. The group's vars apply on the next deploy.")
			return nil
		}
		if err := client.Delete(path); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Detached.")
		return nil
	default:
		return fmt.Errorf("unknown shared-variables action %q (list | create | rm | vars | set | unset | attach | detach | attached)", action)
	}
}

// ── small helpers ────────────────────────────────────────────────────────────

// windowLabel also notes a parked push.
func windowLabel(p api.Project) string {
	if p.DeployWindow == nil {
		return "always open"
	}
	days := make([]string, 0, len(p.DeployWindow.Days))
	for _, d := range p.DeployWindow.Days {
		days = append(days, strconv.Itoa(d))
	}
	label := fmt.Sprintf("%s @ %02d:%02d-%02d:%02d %s",
		strings.Join(days, ","),
		p.DeployWindow.StartMinute/60, p.DeployWindow.StartMinute%60,
		p.DeployWindow.EndMinute/60, p.DeployWindow.EndMinute%60,
		p.DeployWindow.TZ)
	if p.PendingDeployRef != nil {
		label += "  (push to " + *p.PendingDeployRef + " parked)"
	}
	return label
}

// parseDeployWindow parses "days@start-end@tz" (days 0-6, 0 = Sunday).
func parseDeployWindow(s string) (map[string]any, error) {
	usage := fmt.Errorf("--deploy-window must be \"days@HH:MM-HH:MM@tz\" (e.g. \"1,2,3,4,5@03:00-05:00@Europe/Lisbon\") or 'off'")
	parts := strings.Split(s, "@")
	if len(parts) != 3 {
		return nil, usage
	}
	var days []int
	for _, d := range strings.Split(parts[0], ",") {
		n, err := strconv.Atoi(strings.TrimSpace(d))
		if err != nil || n < 0 || n > 6 {
			return nil, usage
		}
		days = append(days, n)
	}
	span := strings.Split(parts[1], "-")
	if len(span) != 2 {
		return nil, usage
	}
	toMin := func(v string) (int, error) {
		hm := strings.Split(strings.TrimSpace(v), ":")
		if len(hm) != 2 {
			return 0, usage
		}
		h, err1 := strconv.Atoi(hm[0])
		m, err2 := strconv.Atoi(hm[1])
		if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
			return 0, usage
		}
		return h*60 + m, nil
	}
	start, err := toMin(span[0])
	if err != nil {
		return nil, err
	}
	end, err := toMin(span[1])
	if err != nil {
		return nil, err
	}
	return map[string]any{"days": days, "startMinute": start, "endMinute": end, "tz": strings.TrimSpace(parts[2])}, nil
}

func strPtr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func previewRuntimeLabel(k *string) string {
	if k == nil {
		return "follows the project"
	}
	return *k
}

func onOffLabel(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// intFlag adds body[field] from an int-valued flag when present.
func intFlag(args []string, flag, field string, body map[string]any) error {
	v := flagValue(args, flag)
	if v == "" {
		return nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fmt.Errorf("%s must be a number", flag)
	}
	body[field] = n
	return nil
}

// boolFlag adds body[field] from an on/off-valued flag when present.
func boolFlag(args []string, flag, field string, body map[string]any) error {
	v := flagValue(args, flag)
	if v == "" {
		return nil
	}
	switch strings.ToLower(v) {
	case "on", "true", "yes":
		body[field] = true
	case "off", "false", "no":
		body[field] = false
	default:
		return fmt.Errorf("%s must be on or off", flag)
	}
	return nil
}

func fmtBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}

// sparkline renders a 0-100 series as unicode bars.
func sparkline(values []float64) string {
	if len(values) == 0 {
		return ""
	}
	bars := []rune("▁▂▃▄▅▆▇█")
	var max float64
	for _, v := range values {
		if v > max {
			max = v
		}
	}
	if max <= 0 {
		max = 1
	}
	var b strings.Builder
	for _, v := range values {
		idx := int(v / max * float64(len(bars)-1))
		if idx < 0 {
			idx = 0
		}
		if idx >= len(bars) {
			idx = len(bars) - 1
		}
		b.WriteRune(bars[idx])
	}
	return b.String()
}
