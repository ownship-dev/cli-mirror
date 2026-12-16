package cli

import (
	"fmt"
	"sort"
	"strings"
)

// The Deploy app's commands. `ownship deploy <command>` reaches each one; the bare name stays a
// shortcut, so scripts written before the suite keep working.
var deployAppCommands = map[string]bool{
	"alerts": true, "backups": true, "convert": true, "cron": true, "databases": true,
	"deploy-hook": true, "deployments": true, "domains": true, "env": true, "failover": true,
	"heartbeat": true, "ingress": true, "link": true, "links": true, "log-alerts": true, "logs": true,
	"lxc": true, "metrics": true, "migrate": true, "network": true, "open": true, "previews": true,
	"projects": true, "protect": true, "replicas": true, "rollback": true, "scheduled": true,
	"settings": true, "shared-variables": true, "sleep": true, "stages": true, "status-page": true,
	"templates": true, "terminal": true, "terraform": true, "uptime": true, "volumes": true, "wake": true,
}

// appCommand routes `ownship deploy <command>` to a Deploy app command, or reports false for
// the deploy command's own arguments (flags and cancel).
func appCommand(args []string) (bool, error) {
	if len(args) == 0 {
		return false, nil
	}
	if args[0] == "help" {
		deployAppUsage()
		return true, nil
	}
	if !deployAppCommands[args[0]] {
		return false, nil
	}
	return true, dispatch(args)
}

func deployAppUsage() {
	names := make([]string, 0, len(deployAppCommands))
	for n := range deployAppCommands {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Fprintf(stdout, `ownship deploy — the Deploy app

  ownship deploy [--at WHEN] [--ref REF]   deploy the linked project
  ownship deploy cancel <deployment-id>    cancel a deployment
  ownship deploy <command> ...             any of: %s

Each command also works without the prefix (ownship logs = ownship deploy logs). See ownship help.
`, strings.Join(names, ", "))
}
